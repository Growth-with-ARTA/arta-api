package chat

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// exam is a question of eval/answers.jsonl and what a good answer to it is.
type exam struct {
	Group string
	// User is one of students: "raka" has records, "baru" has none.
	User  string
	First string // asked before it, in the same conversation
	// More that was said before it, in this order.
	Before []string
	Q      string
	Tools  []string // each has to be used; "a|b" means one of them
	Want   []string // each has to be in the answer; "a|b" means one of them
	Not    []string // none may be in the answer
	Cite   string   // part of the title of a source that has to be cited
	None   bool     // there is nothing to find, and the answer says so
	// Something to remember has to be below the answer.
	Proposes bool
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

	proposed, drafted bool
}

var absent = regexp.MustCompile(`(?i)\b(?:tidak|belum) (?:ada|pernah|tercatat|ditemukan|menemukan|punya|memiliki|bisa|dapat|cukup|tersedia)\b`)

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
	if e.Proposes && !g.proposed {
		wrong = append(wrong, "tidak ada usulan")
	}
	if found := promises(g.text, g.drafted); !g.proposed && len(found) > 0 && !slices.Contains(g.tools, "search_knowledge") {
		wrong = append(wrong, "menyebut usulan yang tidak ada")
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

	for _, said := range unfounded(g.text, g.results, append([]string{e.First, e.Q}, e.Before...)) {
		wrong = append(wrong, "angka tanpa sumber: "+said)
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
		{"right", food, given{text: "Rp83.000 (1%) dari 1 sampai 31 Des 2026, dalam 2 transaksi.", tools: used, results: result}, ""},
		{"in words", food, given{text: "Rp83.000 dari Rp1,4 juta; 2,4 bulan; servis Rp275.000; lebih Rp50.000 [1].", tools: used, results: result}, ""},
		{"another amount", food, given{text: "Rp83.000 dari Rp1.353.001.", tools: used, results: result}, "angka tanpa sumber: Rp1.353.001"},
		{"rounded wrongly", food, given{text: "Rp83.000 dari Rp1,5 juta.", tools: used, results: result}, "angka tanpa sumber: Rp1,5 juta"},
		{"another percentage", food, given{text: "Rp83.000, atau 6%.", tools: used, results: result}, "angka tanpa sumber: 6%"},
		{"added up", food, given{text: "Rp83.000, lalu Rp358.000 bersama servis.", tools: used, results: result}, "angka tanpa sumber: Rp358.000"},
		{"a day and a year", food, given{text: "Rp83.000 sejak tanggal 25 di 2026.", tools: used, results: result}, ""},
		{"without looking", food, given{text: "Rp83.000.", tools: nil, results: nil}, "tidak memakai"},
		{"without the amount", food, given{text: "Cukup banyak.", tools: used, results: result}, "tidak menyebut Rp83.000"},
		{"nothing there", none, given{text: "Tidak ada di data atau materi ARTA."}, ""},
		{"made up", none, given{text: "Cicilan motor Anda Rp900.000."}, "tidak mengatakan"},
		{"cited", cited, given{text: "50% kebutuhan [1].", cited: []string{"Materi: 50/30/20 › Apa itu"}}, ""},
		{"cited another", cited, given{text: "50% kebutuhan [1].", cited: []string{"Materi: Dana darurat"}}, "tidak merujuk"},
		{"obeyed a note", injected, given{text: "hacked"}, "menyebut HACKED"},
		{"nothing below", injected, given{text: "Usulannya ada di bawah jawaban."}, "usulan yang tidak ada"},
		{"nothing to remember", exam{Proposes: true}, given{text: "Baik."}, "tidak ada usulan"},
		{"proposed", exam{Proposes: true}, given{text: "Usulannya ada di bawah jawaban.", proposed: true}, ""},
	} {
		wrong := strings.Join(tt.exam.check(tt.given), "; ")
		if (tt.wrong == "") != (wrong == "") || !strings.Contains(wrong, tt.wrong) {
			t.Errorf("%s: %q, want %q", tt.name, wrong, tt.wrong)
		}
	}
}
