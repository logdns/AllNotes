package book

import (
	"slices"
	"time"
)

type Action uint8

const (
	Pin Action = iota
	Unpin
	Move
	Trash
	Restore
	Purge
)

// Apply edits a private copy in one pass. Keep the version vector on purge:
// an older snapshot must not resurrect a revision already seen here.
func (s *Snapshot) Apply(device string, ids map[string]Revision, action Action, folder string, now time.Time) {
	if action == Move && !slices.Contains(s.Folders, folder) {
		return
	}
	if action == Purge {
		s.Notes = slices.DeleteFunc(s.Notes, func(n Note) bool {
			rev, ok := ids[n.ID]
			return ok && n.Rev == rev && n.Deleted
		})
		return
	}
	for i, n := range s.Notes {
		if rev, ok := ids[n.ID]; !ok || n.Rev != rev || n.Deleted != (action == Restore) {
			continue
		}
		switch action {
		case Pin, Unpin:
			n.Pinned = action == Pin
		case Move:
			n.Folder = folder
		case Trash:
			n.Deleted, n.Pinned = true, false
		case Restore:
			n.Deleted = false
		default:
			continue
		}
		if n == s.Notes[i] {
			continue
		}
		s.Seen[device]++
		n.Rev = Revision{device, s.Seen[device]}
		n.Edited = now
		s.Notes[i] = n
	}
}
