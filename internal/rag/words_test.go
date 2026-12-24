package rag

import (
	"strings"
	"testing"
)

// Short numbers name things, as in 50/30/20; odd input must not break the query.
func TestWords(t *testing.T) {
	for question, want := range map[string]string{
		"Apa itu 50/30/20?":      "50 | 30 | 20",
		"kopi di Kedai & ke | !": "kopi | kedai",
		"':* ( a )":              "",
	} {
		if got := strings.Join(words(question), " | "); got != want {
			t.Errorf("%q: %q, want %q", question, got, want)
		}
	}
}
