package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestUpdaterNetwork(t *testing.T) {
	const url = releases + "latest/download/nsgo-update.yaml"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	status, size := 206, int64(4)
	net := Network{Operation: ctx, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Range") != "bytes=5-" {
			t.Error(r.Header)
		}
		return &http.Response{StatusCode: status, ContentLength: size, Header: http.Header{"Location": {"https://example.invalid"}}, Body: io.NopCloser(strings.NewReader("file"))}, nil
	})}
	for _, bad := range []string{"http://github.com", "https://github.com.bad", "https://user@github.com", "https://localhost", "https://github.com:80", "%"} {
		if _, _, err := net.Get(t.Context(), bad, nil, io.Discard, nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if calls != 0 {
		t.Fatal("unexpected connection")
	}
	var buf strings.Builder
	headers := http.Header{"Range": {"bytes=5-"}}
	var loaded int64
	code, _, err := net.Get(t.Context(), url, headers, &buf, func(n, _ int64) { loaded = n })
	if err != nil || code != 206 || buf.String() != "file" || loaded != 4 {
		t.Fatal(err, code, loaded)
	}
	status = 302
	code, h, err := net.Get(t.Context(), url, headers, io.Discard, nil)
	if err != nil || code != 302 || len(h["Location"]) != 1 || calls != 2 {
		t.Fatal("automatic redirect", err)
	}
	status, size = 200, MaxPackage+1
	if _, _, err := net.Get(t.Context(), url, headers, io.Discard, nil); err == nil {
		t.Fatal("oversized")
	}
	net.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		cancel()
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	for range 2 {
		if _, _, err := net.Get(t.Context(), url, nil, io.Discard, nil); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}
