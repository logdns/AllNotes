package syncer

import "testing"

func TestRejectCredentialsInEndpoint(t *testing.T) {
	for _, u := range []string{"https://user:secret@example.org/notes", "https://example.org/?token=example", "https://example.org/#key", "http://example.org", "https:///notes"} {
		if ValidEndpoint(u) {
			t.Error("unsafe endpoint accepted")
		}
	}
	if !ValidEndpoint("https://dav.example.org:8443/笔记/") {
		t.Error("valid collection rejected")
	}
}
