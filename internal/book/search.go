package book

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Terms are ANDed across fields. Compatibility normalization makes full-width
// input and decomposed characters match without changing the stored note.
type Terms []string

func normalize(text string) string { return strings.ToLower(norm.NFKC.String(text)) }
func Query(raw string) Terms       { return strings.Fields(normalize(raw)) }
func (q Terms) Matches(n Note) bool {
	if len(q) == 0 {
		return true
	}
	text := normalize(n.Title + " " + n.Folder + " " + n.Text)
	for _, term := range q {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}
