package book

import "testing"

func TestNormalizedQuery(t *testing.T) {
	n := Note{Title: "ＴＯＤＯ", Folder: "旅行", Text: "Cafe\u0301   清水寺 #京都"}
	for _, q := range []string{"", "京都 ToDo", "CAFÉ   旅行", "todo #京都 清水"} {
		if !Query(q).Matches(n) {
			t.Errorf("miss %q", q)
		}
	}
	if Query("京都 票").Matches(n) {
		t.Error("expected AND")
	}
}
