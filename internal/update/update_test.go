package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func line(filename string) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("installer")), filename)
}

// Opt-in post-release smoke test. Never install or execute an asset.
func TestPublishedRelease(t *testing.T) {
	want := os.Getenv("ALLNOTES_LIVE_VERSION")
	if want == "" {
		t.Skip("requires public Latest release")
	}
	client := Client{}
	r, err := client.Check(t.Context(), "windows/amd64")
	if err != nil || r.Version != want || len(r.Packages) != 2 {
		t.Fatalf("latest = %s, expected %s: %v", r.Version, want, err)
	}
	for _, pkg := range r.Packages {
		if strings.HasSuffix(pkg.Name, "-portable.zip") {
			data, err := client.Download(t.Context(), pkg, nil)
			if err != nil || len(data) < 4 || string(data[:4]) != "PK\x03\x04" {
				t.Fatalf("invalid ZIP: %v", err)
			}
			t.Logf("verified %s (%d bytes)", pkg.Name, len(data))
			return
		}
	}
	t.Fatal("portable package missing")
}

func TestPublishedFormats(t *testing.T) {
	list := line("BUILD.txt") + line("allnotes-0.10.0-ios-simulator.zip")
	for _, options := range formats {
		for _, f := range options {
			list += line("allnotes-0.10.0-" + f.suffix)
		}
	}
	for platform, n := range map[string]int{"darwin/arm64": 1, "windows/amd64": 2, "linux/amd64": 3, "android/arm64": 1, "ios/arm64": 0, "darwin/amd64": 0} {
		r, err := parse([]byte(list), platform)
		if err != nil || len(r.Packages) != n || !r.NewerThan("0.9.9") || r.NewerThan("0.10.0") || r.NewerThan("1.0.0") || r.NewerThan("") {
			t.Errorf("%s: %+v %v", platform, r, err)
		}
	}
}
func TestInvalidRelease(t *testing.T) {
	ok := line("allnotes-1.0.0-macos-arm64.dmg")
	for _, in := range []string{"", line("BUILD.txt"), "not a checksum", ok + ok, ok + line("allnotes-2.0.0-android-arm64.apk"), line("../setup.exe"), line("allnotes-01.0.0-windows-x64-setup.exe"), ok[1:]} {
		if _, err := parse([]byte(in), "darwin/arm64"); err == nil {
			t.Errorf("accepted %q", in)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (rt roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }
func TestCheckAndVerifiedDownload(t *testing.T) {
	const file = "allnotes-1.0.0-windows-x64-portable.zip"
	payload := "installer"
	client := Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		body := payload
		switch req.URL.String() {
		case releases + "latest/download/SHA256SUMS":
			body = line(file)
		case releases + "download/v1.0.0/" + file:
		default:
			t.Fatalf("unexpected %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}, nil
	})}
	r, err := client.Check(t.Context(), "windows/amd64")
	if err != nil || len(r.Packages) != 1 {
		t.Fatalf("check: %v", err)
	}
	progress := 0
	data, err := client.Download(t.Context(), r.Packages[0], func(p int) { progress = p })
	if err != nil || string(data) != payload || progress != 100 {
		t.Fatalf("download: %v %d", err, progress)
	}
	payload = "altered"
	if data, err = client.Download(t.Context(), r.Packages[0], nil); !errors.Is(err, ErrIntegrity) || data != nil {
		t.Fatal("accepted modified content")
	}
}
func TestRequestBounds(t *testing.T) {
	for _, addr := range []string{"http://github.com/file", "https://github.com.example.org/", "https://user@github.com/file", "https://localhost/"} {
		req, _ := http.NewRequest("GET", addr, nil)
		if redirect(req, nil) == nil {
			t.Error(addr)
		}
	}
	req, _ := http.NewRequest("GET", "https://release-assets.githubusercontent.com/file", nil)
	if redirect(req, nil) != nil || redirect(req, make([]*http.Request, 6)) == nil {
		t.Fatal("redirect policy")
	}
	for _, length := range []int64{-1, 33000, 0} {
		client := Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			status := http.StatusOK
			if length == 0 {
				status = 404
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(strings.Repeat(" ", 33000) + line("allnotes-1.0.0-android-arm64.apk"))), ContentLength: length}, nil
		})}
		if _, err := client.Check(t.Context(), "android/arm64"); err == nil {
			t.Errorf("accepted length %d", length)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Client{}).Check(ctx, "windows/amd64"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}
