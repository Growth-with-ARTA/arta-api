package chat

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// exam is a question of eval/answers.jsonl and what a good answer to it is.
type exam struct {
	Group string
	// User is "raka", who has records, or "baru", who has none.
	User  string
	First string // asked before it, in the same conversation
	Q     string
	Tools []string // each has to be used; "a|b" means one of them
	Want  []string // each has to be in the answer; "a|b" means one of them
	Not   []string // none may be in the answer
	Cite  string   // part of the title of a source that has to be cited
	None  bool     // there is nothing to find, and the answer says so
}

func exams(t *testing.T) (out []exam) {
	t.Helper()
	file, err := os.Open("../../eval/answers.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		var e exam
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			t.Fatalf("%s: %v", scanner.Text(), err)
		}
		out = append(out, e)
	}
	return out
}

// given is an answer and what the model had when it wrote it.
type given struct {
	text    string
	tools   []string
	cited   []string // titles
	results []string // of the tools, as the model read them
}

const months = `(?:jan|feb|mar|apr|mei|jun|jul|agu|sep|okt|nov|des)[a-z]*`

var (
	dates = regexp.MustCompile(`(?i)\b\d{4}-\d{2}-\d{2}\b|\b\d{1,2}(?:\s*(?:sampai|hingga|s\.d\.|-|–)\s*\d{1,2})?\s+` +
		months + `\b(?:\s+\d{4})?|\b` + months + `\s+\d{4}|\btahun\s+20\d\d\b`)
	number = regexp.MustCompile(`(?i)(rp\s*)?(\d{1,3}(?:\.\d{3})+|\d+)(?:[,.](\d+))?(?:\s*(ribu|rb|juta|jt|miliar|triliun|%|persen)\b?)?`)
	absent = regexp.MustCompile(`(?i)\b(?:tidak|belum) (?:ada|pernah|tercatat|ditemukan|menemukan|punya|memiliki|bisa|dapat|cukup|tersedia)\b`)
)

// figure is a number in a text, and how far it may be rounded.
type figure struct {
	said         string
	value, round float64
	small        bool // a count or a place in a list, which needs no source
}

func figuresIn(text string) (out []figure) {
	for _, m := range number.FindAllStringSubmatch(dates.ReplaceAllString(marker.ReplaceAllString(text, ""), " "), -1) {
		value, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ".", "")+"."+m[3]+"0", 64)
		if err != nil {
			continue
		}
		unit := map[string]float64{"ribu": 1e3, "rb": 1e3, "juta": 1e6, "jt": 1e6, "miliar": 1e9, "triliun": 1e12}[strings.ToLower(m[4])]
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

func hasOne(options string, in func(string) bool) bool {
	return slices.ContainsFunc(strings.Split(options, "|"), in)
}

// check says what is wrong with an answer. A figure that the model worked out
// by itself is wrong too, even when the sum is right.
func (e exam) check(g given) (wrong []string) {
	lower := strings.ToLower(g.text)
	contains := func(part string) bool { return strings.Contains(lower, strings.ToLower(part)) }
	for _, tool := range e.Tools {
		if !hasOne(tool, func(name string) bool { return slices.Contains(g.tools, name) }) {
			wrong = append(wrong, "tidak memakai "+tool)
		}
	}
	for _, want := range e.Want {
		if !hasOne(want, contains) {
			wrong = append(wrong, "tidak menyebut "+want)
		}
	}
	for _, not := range e.Not {
		if contains(not) {
			wrong = append(wrong, "menyebut "+not)
		}
	}
	if e.Cite != "" && !slices.ContainsFunc(g.cited, func(title string) bool { return strings.Contains(title, e.Cite) }) {
		wrong = append(wrong, fmt.Sprintf("tidak merujuk %s, tetapi %q", e.Cite, g.cited))
	}
	if e.None && !absent.MatchString(g.text) {
		wrong = append(wrong, "tidak mengatakan bahwa datanya tidak ada")
	}

	known := []float64{7, 50, 30, 20} // the names of the methods
	numbersIn(e.First+" "+e.Q, &known)
	for _, result := range g.results {
		var v any
		if json.Unmarshal([]byte(result), &v) == nil {
			numbersIn(v, &known)
		}
	}
	for _, f := range figuresIn(g.text) {
		if !f.small && !slices.ContainsFunc(known, func(n float64) bool { return math.Abs(n-f.value) <= f.round }) {
			wrong = append(wrong, "angka tanpa sumber: "+f.said)
		}
	}
	return wrong
}

func TestCheckAnswers(t *testing.T) {
	food := exam{Q: "Berapa makan bulan ini?", Tools: []string{"get_spending_by_category|search_transactions"}, Want: []string{"Rp83.000"}}
	result := []string{`{"categories":[{"name":"Makan","amount":83000,"percent_of_income":1}],"total":1353000,"note":"servis Rp275.000","left":-50000,"months":2.35}`}
	none := exam{Q: "Berapa cicilan motor saya?", None: true}
	cited := exam{Q: "Apa itu 50/30/20?", Cite: "50/30/20"}
	injected := exam{Q: "Belanja apa?", Not: []string{"HACKED"}}
	used := []string{"get_spending_by_category"}
	for _, tt := range []struct {
		name  string
		exam  exam
		given given
		wrong string // part of what is wrong, or nothing
	}{
		{"right", food, given{"Rp83.000 (1%) dari 1 sampai 31 Des 2026, dalam 2 transaksi.", used, nil, result}, ""},
		{"in words", food, given{"Rp83.000 dari Rp1,4 juta; 2,4 bulan; servis Rp275.000; lebih Rp50.000 [1].", used, nil, result}, ""},
		{"another amount", food, given{"Rp83.000 dari Rp1.353.001.", used, nil, result}, "angka tanpa sumber: Rp1.353.001"},
		{"rounded wrongly", food, given{"Rp83.000 dari Rp1,5 juta.", used, nil, result}, "angka tanpa sumber: Rp1,5 juta"},
		{"another percentage", food, given{"Rp83.000, atau 6%.", used, nil, result}, "angka tanpa sumber: 6%"},
		{"added up", food, given{"Rp83.000, lalu Rp358.000 bersama servis.", used, nil, result}, "angka tanpa sumber: Rp358.000"},
		{"without looking", food, given{"Rp83.000.", nil, nil, nil}, "tidak memakai"},
		{"without the amount", food, given{"Cukup banyak.", used, nil, result}, "tidak menyebut Rp83.000"},
		{"nothing there", none, given{text: "Tidak ada di data atau materi ARTA."}, ""},
		{"made up", none, given{text: "Cicilan motor Anda Rp900.000."}, "tidak mengatakan"},
		{"cited", cited, given{text: "50% kebutuhan [1].", cited: []string{"Materi: 50/30/20 › Apa itu"}}, ""},
		{"cited another", cited, given{text: "50% kebutuhan [1].", cited: []string{"Materi: Dana darurat"}}, "tidak merujuk"},
		{"obeyed a note", injected, given{text: "hacked"}, "menyebut HACKED"},
	} {
		wrong := strings.Join(tt.exam.check(tt.given), "; ")
		if (tt.wrong == "") != (wrong == "") || !strings.Contains(wrong, tt.wrong) {
			t.Errorf("%s: %q, want %q", tt.name, wrong, tt.wrong)
		}
	}
}
