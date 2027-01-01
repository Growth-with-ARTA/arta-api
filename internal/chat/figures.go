package chat

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"arta-api/internal/ledger"
)

const months = `(?:jan|feb|mar|apr|mei|jun|jul|agu|sep|okt|nov|des)[a-z]*`

var (
	dates = regexp.MustCompile(`(?i)\b\d{4}-\d{2}-\d{2}\b|\b\d{1,2}(?:\s*(?:sampai|hingga|s\.d\.|-|–)\s*\d{1,2})?\s+` +
		months + `\b(?:\s+\d{4})?|\b` + months + `\s+\d{4}|\b(?:19|20)\d\d\b|\btanggal\s+\d{1,2}\b`)
	number = regexp.MustCompile(`(?i)(rp\s*)?(\d{1,3}(?:\.\d{3})+|\d+)(?:[,.](\d+))?(?:\s*(ribu|rb|k\b|juta|jt|miliar|triliun|%|persen)\b?)?`)
)

// figure is a number in a text, and how far it may be rounded.
type figure struct {
	said         string
	value, round float64
	small        bool // a count or a place in a list, which needs no source
}

func figuresIn(text string) []figure {
	return amountsIn(dates.ReplaceAllString(marker.ReplaceAllString(text, ""), " "))
}

// amountsIn also takes what may be a year: parking can cost 2000.
func amountsIn(text string) (out []figure) {
	for _, m := range number.FindAllStringSubmatch(text, -1) {
		value, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ".", "")+"."+m[3]+"0", 64)
		if err != nil {
			continue
		}
		unit := map[string]float64{"ribu": 1e3, "rb": 1e3, "k": 1e3, "juta": 1e6, "jt": 1e6, "miliar": 1e9, "triliun": 1e12}[strings.ToLower(m[4])]
		f := figure{said: strings.TrimSpace(m[0]), value: value, small: m[1] == "" && m[4] == "" && m[3] == "" && value <= 12}
		if unit > 0 {
			f.value, f.round = value*unit, unit*math.Pow10(-len(m[3]))/2
		} else if m[3] != "" || m[4] != "" {
			f.round = math.Pow10(-len(m[3])) / 2
		}
		out = append(out, f)
	}
	return out
}

var spelled = regexp.MustCompile(`(?i)\b(?:se)?(?:puluh|belas|ratus|ribu|juta)\b|\b(?:gopek|seceng|goceng|ceban|noban|goban|gocap|cepek)\b`)

// wrote tells whether the user wrote amount. Words are up to the model, unless
// there are digits in the same message.
func wrote(amount int64, text string) bool {
	digits := false
	for _, f := range amountsIn(text) {
		if f.value == float64(amount) {
			return true
		}
		digits = digits || !f.small
	}
	return !digits && spelled.MatchString(text)
}

// numbersIn collects every number of a tool result, also those in its texts.
func numbersIn(v any, into *[]float64) {
	switch v := v.(type) {
	case float64:
		*into = append(*into, math.Abs(v))
	case string:
		for _, f := range figuresIn(v) {
			*into = append(*into, f.value)
		}
	case []any:
		for _, item := range v {
			numbersIn(item, into)
		}
	case map[string]any:
		for _, item := range v {
			numbersIn(item, into)
		}
	}
}

// inResults tells whether a tool of this answer gave exactly this amount.
func inResults(amount int64, results []string) bool {
	return slices.ContainsFunc(results, func(result string) bool {
		var numbers []float64
		var v any
		if json.Unmarshal([]byte(result), &v) == nil {
			numbersIn(v, &numbers)
		}
		return slices.Contains(numbers, float64(amount))
	})
}

// unfounded returns the figures of an answer that are in no result of a tool
// and that the user did not write. One that the model worked out by itself is
// among them, even when the sum is right.
func unfounded(answer string, results, asked []string) (out []string) {
	known := []float64{7, 50, 30, 20} // the names of the methods
	for _, text := range asked {
		numbersIn(text, &known)
	}
	for _, result := range results {
		var v any
		if json.Unmarshal([]byte(result), &v) == nil {
			numbersIn(v, &known)
		}
	}
	for _, f := range figuresIn(answer) {
		if !f.small && !slices.Contains(out, f.said) &&
			!slices.ContainsFunc(known, func(n float64) bool { return math.Abs(n-f.value) <= f.round }) {
			out = append(out, f.said)
		}
	}
	return out
}

// checking begins what ARTA tells the model about figures without a source.
const checking = "[Pemeriksaan ARTA] "

func rewrite(figures []string) string {
	return checking + "Angka ini tidak ada di hasil tool: " + strings.Join(figures, "; ") +
		". Tulis ulang seluruh jawaban untuk pertanyaan terakhir. Bila angkanya hasil menjumlahkan atau mengurangkan biaya yang disebut pengguna, panggil " + ledger.RemainderTool +
		" dan pakai hasilnya. Selain itu salin angkanya persis dari hasil tool, panggil tool bila datanya belum dibaca, atau hilangkan angka itu. Jangan menyebut pemeriksaan ini."
}

// reword asks for an answer without the names that only ARTA itself uses.
func reword(names []string) string {
	return checking + "Jawaban menyebut nama kolom atau tool: " + strings.Join(names, ", ") +
		". Tulis ulang seluruh jawaban dengan kata biasa, dengan angka yang sama. Jangan menyebut pemeriksaan ini."
}

// warned finds what warning added, which the model must not read again: it would
// take the word of ARTA over that of the user and refuse their figure.
var warned = regexp.MustCompile(`\n\nPeriksa lagi [^\n]*, karena angka itu tidak ada di data yang dibaca ARTA\.$`)

// warning goes below an answer that kept such figures.
func warning(figures []string) string {
	return "\n\nPeriksa lagi " + strings.Join(figures, ", ") + ", karena angka itu tidak ada di data yang dibaca ARTA."
}
