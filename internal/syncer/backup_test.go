package syncer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
)

func exerciseArchive(t *testing.T, s Archive) {
	t.Helper()
	ctx := context.Background()
	if err := Probe(ctx, s); err != nil {
		t.Fatal(err)
	}
	device := book.ID()
	snap := book.Empty()
	snap.Put(device, book.Note{ID: "item", Title: "sample", Folder: "Inbox"})
	if _, err := Exchange(ctx, s, device, snap); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 31, 23, 15, 0, 0, time.UTC)
	key, err := Backup(ctx, s, snap, at)
	if err != nil {
		t.Fatal(err)
	}
	if got, size, ok := BackupInfo(key); !ok || size <= 0 || !got.Equal(at) {
		t.Fatal(key)
	}
	names, err := Backups(ctx, s)
	if err != nil || len(names) != 1 || names[0] != key {
		t.Fatal(names, err)
	}
	copy, data, err := LoadBackup(ctx, s, key)
	if err != nil || len(copy.Notes) != 1 || !json.Valid(data) {
		t.Fatal(err)
	}
	for _, bad := range []string{"../" + key, "allnotes-" + device + ".json", strings.Replace(key, "1231T", "1331T", 1), key + "/", "library.json"} {
		if DeleteBackup(ctx, s, bad) == nil {
			t.Fatal("unsafe deletion")
		}
		if _, _, err := LoadBackup(ctx, s, bad); err == nil {
			t.Fatal("unsafe read")
		}
	}
	if err := s.Write(ctx, key, []byte("broken")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadBackup(ctx, s, key); err == nil {
		t.Fatal("broken archive")
	}
	if _, err := Exchange(ctx, s, device, snap); err != nil {
		t.Fatal("backup mixed with sync", err)
	}
	if err := DeleteBackup(ctx, s, key); err != nil {
		t.Fatal(err)
	}
	if names, err = Backups(ctx, s); err != nil || len(names) != 0 {
		t.Fatal(names, err)
	}
	if _, err := s.Read(ctx, "allnotes-"+device+".json"); err != nil {
		t.Fatal("sync file removed")
	}
}
func TestArchiveFolder(t *testing.T) {
	exerciseArchive(t, Folder{Dir: c.Directory{Path: t.TempDir(), Writable: true}})
}
func TestArchiveHTTP(t *testing.T) {
	for _, region := range []string{"", "us-east-1"} {
		files := map[string]string{}
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := strings.TrimPrefix(r.URL.Path, "/private/")
			if r.Header.Get("Authorization") == "" {
				t.Error("no authorization")
			}
			if key == "" {
				if region == "" {
					if r.Method != "PROPFIND" {
						t.Error("not PROPFIND")
					}
					w.WriteHeader(207)
					fmt.Fprint(w, "<multistatus>")
					for k := range files {
						fmt.Fprintf(w, "<response><href>/private/%s</href></response>", k)
					}
					fmt.Fprint(w, "</multistatus>")
				} else {
					if r.URL.Query().Get("prefix") != "allnotes-" {
						t.Error("bad S3 prefix")
					}
					fmt.Fprint(w, "<ListBucketResult>")
					for k := range files {
						fmt.Fprintf(w, "<Contents><Key>%s</Key></Contents>", k)
					}
					fmt.Fprint(w, "</ListBucketResult>")
				}
				return
			}
			switch r.Method {
			case "PUT":
				b, _ := io.ReadAll(r.Body)
				files[key] = string(b)
			case "GET":
				if v, ok := files[key]; ok {
					fmt.Fprint(w, v)
				} else {
					w.WriteHeader(404)
				}
			case "DELETE":
				delete(files, key)
				w.WriteHeader(204)
			default:
				w.WriteHeader(400)
			}
		}))
		exerciseArchive(t, HTTP{Endpoint: srv.URL + "/private/", User: "demo", Secret: "test", Region: region, transport: srv.Client().Transport})
		srv.Close()
	}
}
func TestRclonePractice(t *testing.T) {
	if os.Getenv("ALLNOTES_TEST_RCLONE") != "1" {
		t.Skip("requires rclone executable")
	}
	dir := t.TempDir()
	t.Setenv("RCLONE_CONFIG", filepath.Join(t.TempDir(), "rclone.conf"))
	t.Setenv("RCLONE_CONFIG_PRACTICE_TYPE", "alias")
	t.Setenv("RCLONE_CONFIG_PRACTICE_REMOTE", dir)
	exerciseArchive(t, Rclone{Name: "practice"})
	if names, err := os.ReadDir(filepath.Join(dir, "AllNotes")); err != nil || len(names) != 1 {
		t.Fatal(err, names)
	}
}
func TestSessionValidation(t *testing.T) {
	for _, bad := range []string{"", "{}", "denied", `{"access_token":"demo"}`, `{"refresh_token":"demo"}`} {
		if _, err := parseSession([]byte(bad)); err == nil {
			t.Fatal("invalid session accepted")
		}
	}
	if _, err := (Rclone{Provider: "Google Drive", Name: "fallback"}).command(context.Background(), "lsf", ""); err == nil {
		t.Fatal("empty session fell back to local remote")
	}
	if _, err := Authorize(context.Background(), "MEGA"); err != ErrAuth {
		t.Fatal("unsupported login")
	}
	for _, remote := range []string{"", ":", "--help", "foo:", "/x", "a b"} {
		if ValidRemote(remote) {
			t.Fatal(remote)
		}
	}
	t.Setenv("RCLONE_CONFIG_ANLOGIN_TYPE", "alias")
	t.Setenv("RCLONE_CONFIG_ANLOGIN_REMOTE", "private")
	if env := strings.Join(oauthEnv("Dropbox", "demo"), " "); strings.Contains(env, "RCLONE_CONFIG_ANLOGIN_REMOTE=private") || strings.Contains(env, "RCLONE_CONFIG_ANLOGIN_TYPE=alias") || !strings.Contains(env, "RCLONE_CONFIG_ANLOGIN_TYPE=dropbox") {
		t.Fatal("untrusted remote override")
	}
}
