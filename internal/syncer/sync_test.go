package syncer

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"allnotes/internal/book"
	"github.com/nsgo-dev/nsgo/core"
)

func TestFolderExchange(t *testing.T) {
	dir := t.TempDir()
	store := Folder{Dir: core.Directory{Path: dir, Writable: true}}
	ctx := context.Background()
	x, y := book.ID(), book.ID()
	local := book.Empty()
	local.Put(x, book.Note{ID: "n", Text: "相册", Folder: "生活"})
	if _, err := Exchange(ctx, store, x, local); err != nil {
		t.Fatal(err)
	}
	second, err := Exchange(ctx, store, y, book.Empty())
	if err != nil || len(second.Notes) != 1 {
		t.Fatalf("second device: %v", err)
	}
	second.Put(y, book.Note{ID: "n", Text: "旅途", Folder: "生活"})
	if _, err = Exchange(ctx, store, y, second); err != nil {
		t.Fatal(err)
	}
	local, err = Exchange(ctx, store, x, local)
	if err != nil || len(local.Notes) != 1 || local.Notes[0].Text != "旅途" {
		t.Fatalf("round trip: %+v %v", local, err)
	}
	if err = os.WriteFile(filepath.Join(dir, "allnotes-"+y+".json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Exchange(ctx, store, x, local); err == nil {
		t.Fatal("corrupt peer accepted")
	}
}
func TestWebDAVAndS3(t *testing.T) {
	for _, region := range []string{"", "us-east-1"} {
		t.Run("region-"+region, func(t *testing.T) {
			x, y := book.ID(), book.ID()
			peer := "allnotes-" + x + ".json"
			uploaded := make(chan string, 1)
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if region == "" {
					if u, p, ok := r.BasicAuth(); !ok || u != "name" || p != "token" {
						t.Error("invalid DAV authentication")
					}
				} else if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") || r.Header.Get("X-Amz-Content-Sha256") == "" {
					t.Error("missing S3 signature")
				}
				switch {
				case r.Method == "PROPFIND" && region == "" && r.Header.Get("Depth") == "1":
					w.WriteHeader(207)
					fmt.Fprintf(w, `<d:multistatus xmlns:d="DAV:"><d:response><d:href>/notes/%s</d:href></d:response><d:response><d:href>other.txt</d:href></d:response></d:multistatus>`, peer)
				case r.Method == "GET" && r.URL.Query().Get("list-type") == "2" && region != "":
					if r.URL.Query().Get("continuation-token") == "" {
						fmt.Fprint(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>more</NextContinuationToken></ListBucketResult>`)
					} else {
						fmt.Fprintf(w, `<ListBucketResult><Contents><Key>%s</Key></Contents></ListBucketResult>`, peer)
					}
				case r.Method == "GET" && r.URL.Path == "/notes/"+peer:
					fmt.Fprint(w, `{"Version":1,"Seen":{},"Folders":["远端"]}`)
				case r.Method == "PUT" && r.URL.Path == "/notes/allnotes-"+y+".json":
					b, _ := io.ReadAll(r.Body)
					uploaded <- string(b)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL)
					w.WriteHeader(400)
				}
			}))
			defer srv.Close()
			h := HTTP{Endpoint: srv.URL + "/notes/", User: "name", Secret: "token", Region: region, transport: srv.Client().Transport}
			_, err := Exchange(context.Background(), h, y, book.Empty())
			if err != nil {
				t.Fatal(err)
			}
			select {
			case s := <-uploaded:
				if !strings.Contains(s, "远端") || strings.Contains(s, "token") {
					t.Fatal("unexpected payload")
				}
			default:
				t.Fatal("no upload")
			}
		})
	}
}
func TestRejectInsecureURL(t *testing.T) {
	h := HTTP{Endpoint: "http://example.invalid/notes"}
	if _, err := h.List(context.Background()); err == nil {
		t.Fatal("plain HTTP allowed")
	}
}
