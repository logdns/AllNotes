package book

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConcurrentEdits(t *testing.T) {
	a := Empty()
	n := Note{ID: "n", Folder: "收件箱", Text: "共同原文"}
	a.Put("first", n)
	b := a.Clone()
	n.Text = "离线 A"
	a.Put("a", n)
	n.Text = "离线 B"
	b.Put("b", n)
	left, right := a.Clone(), b.Clone()
	left.Merge(b)
	right.Merge(a)
	left.Merge(right)
	right.Merge(left)
	if len(left.Notes) != 2 || len(right.Notes) != 2 {
		t.Fatal("lost or duplicated a concurrent revision")
	}
	for _, v := range left.Notes {
		if w, ok := right.Get(v.ID); !ok || w != v {
			t.Fatal("replicas disagree about the conflict")
		}
	}
	// A new change during a sync must not be rolled back by the response.
	n.Text = "在途编辑"
	left.Put("a", n)
	left.Merge(right)
	if v, _ := left.Get("n"); v.Text != n.Text {
		t.Fatal("stale write replaced in-flight edit")
	}
}
func TestTrashAndRestore(t *testing.T) {
	a := Empty()
	n := Note{ID: "n", Folder: "f"}
	a.Put("a", n)
	b := a.Clone()
	n.Deleted = true
	a.Put("a", n)
	b.Merge(a)
	if !b.Notes[0].Deleted {
		t.Fatal("trash not propagated")
	}
	n.Deleted = false
	b.Put("b", n)
	a.Merge(b)
	if len(a.Notes) != 1 || a.Notes[0].Deleted {
		t.Fatal("restore failed")
	}
	a.Notes = nil
	b.Merge(a)
	if len(b.Notes) != 0 {
		t.Fatal("permanent removal not propagated")
	}
}
func TestCorruptionNeverSeedsOverUserData(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Open(dir, Empty); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "library.json")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(dir, Empty); err == nil {
		t.Fatal("malformed library accepted")
	}
	if b, _ := os.ReadFile(path); string(b) != "broken" {
		t.Fatal("original was modified")
	}
}
