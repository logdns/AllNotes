package book

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestApplyBatchRevisions(t *testing.T) {
	s := Empty()
	for _, id := range []string{"one", "two", "other"} {
		s.Put("desktop", Note{ID: id, Title: "同名笔记", Folder: "inbox"})
	}
	s.AddFolder("work")
	before := s.Clone()
	selected := func() map[string]Revision {
		ids := map[string]Revision{}
		for _, n := range s.Notes {
			if n.ID != "other" {
				ids[n.ID] = n.Rev
			}
		}
		return ids
	}
	now := time.Now()
	for _, action := range []Action{Restore, Purge, Move, Action(250)} {
		s.Apply("desktop", selected(), action, "missing", now)
		if !reflect.DeepEqual(s, before) {
			t.Fatalf("invalid action changed notes: %d", action)
		}
	}
	for i, action := range []Action{Pin, Move, Unpin, Trash, Restore, Trash} {
		stale := selected()
		s.Apply("desktop", stale, action, "work", now)
		if s.Seen["desktop"] != uint64(3+(i+1)*2) || s.Notes[2] != before.Notes[2] {
			t.Fatalf("wrong revision or touched unselected note at %d", i)
		}
		for _, n := range s.Notes[:2] {
			if n.Rev == stale[n.ID] || n.Edited != now || n.Deleted != (action == Trash) || n.Pinned != (i < 2) || i >= 1 && n.Folder != "work" {
				t.Fatalf("step %d: %+v", i, n)
			}
		}
		current := s.Clone()
		s.Apply("desktop", stale, Move, "inbox", now)
		s.Apply("desktop", selected(), action, "work", now)
		if !reflect.DeepEqual(s, current) {
			t.Fatal("stale or redundant edits should not advance revisions")
		}
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(data); err != nil {
			t.Fatal(err)
		}
	}
	peer := s.Clone()
	s.Apply("desktop", selected(), Purge, "", now)
	peer.Merge(s)
	if len(peer.Notes) != 1 || peer.Notes[0].ID != "other" {
		t.Fatal("batch purge didn't propagate")
	}
}
