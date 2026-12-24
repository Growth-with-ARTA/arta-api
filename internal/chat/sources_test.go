package chat

import (
	"strings"
	"testing"

	"arta-api/internal/rag"
)

func TestCite(t *testing.T) {
	var s sources
	if _, err := s.add([]rag.Source{{Kind: "knowledge", ID: "a", Title: "A"}, {Kind: "note", ID: "b", Title: "B"}}); err != nil {
		t.Fatal(err)
	}
	// Found again, a piece keeps its number.
	out, err := s.add([]rag.Source{{Kind: "note", ID: "b", Title: "B"}, {Kind: "note", ID: "c", Title: "C"}})
	if err != nil || len(s) != 3 || !strings.Contains(out, `"n":2,"title":"B"`) || !strings.Contains(out, `"n":3,"title":"C"`) {
		t.Fatalf("%v %s", s, out)
	}
	for in, want := range map[string]string{
		"Kopi [2].":                  "Kopi [2].",
		"Kopi [1, 3] dan [ 2 ].":     "Kopi [1][3] dan [2].",
		"Kopi [4].":                  "Kopi.",
		"Kopi [0][9, 2].":            "Kopi [2].",
		"Tahun [2026] dan [a] tetap": "Tahun dan [a] tetap",
	} {
		if got, _ := s.cite(in); got != want {
			t.Errorf("cite(%q) = %q, want %q", in, got, want)
		}
	}
	if _, used := s.cite("Kopi [3][3] lalu [1]."); len(used) != 2 || used[0].Number != 1 || used[1].Number != 3 {
		t.Errorf("used = %v", used)
	}
}
