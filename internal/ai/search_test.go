package ai

import (
	"strings"
	"testing"
)

func TestCheckQuery(t *testing.T) {
	for query, fine := range map[string]bool{
		"harga Tablet Contoh 8/128 Indonesia": true,
		"tablet untuk belajar 4 jutaan 2026":  true,
		"":                                    false,
		strings.Repeat("a", 121):              false,
		"tablet untuk Raka":                   false,
		"tablet untuk gaji 3 juta":            false,
		"tablet yang cocok buat saya":         false,
		"tablet sisa Rp3.879.000":             false,
		"tablet raka.p@example.com":           false,
		"harga sepatu Rakabuming":             true, // only a whole word is the name
	} {
		if problem := checkQuery(query, "Raka Pratama"); (problem == "") != fine {
			t.Errorf("%q = %q", query, problem)
		}
	}
}
