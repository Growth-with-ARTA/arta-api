package insight

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"arta-api/internal/ai"
	"arta-api/internal/ledger"
	"arta-api/internal/period"
)

var facts = ledger.Facts{Items: []ledger.Fact{
	{Key: "f1", Name: "Pemasukan", Text: "Rp7.000.000, sama dengan periode sebelumnya"},
	{Key: "f2", Name: "Makan dan Minum", Text: "kebutuhan, Rp1.500.000, 21% dari pemasukan, naik Rp300.000 dari Rp1.200.000 di periode sebelumnya"},
	{Key: "f3", Name: "Kos 2", Text: "kebutuhan, Rp900.000, 13% dari pemasukan, turun Rp100.000 dari Rp1.000.000 di periode sebelumnya"},
}}

func TestCheck(t *testing.T) {
	const meaning, step = "Makan naik selagi pemasukan tetap.", "Coba tetapkan anggaran makan."
	for _, tt := range []struct {
		name, fact, text, meaning, step string
		wrong                           string // part of the reason; empty when it is right
	}{
		{"copied", "f2", "Makan dan Minum Rp1.500.000 atau 21% dari pemasukan, naik Rp300.000.", meaning, step, ""},
		{"other spacing", "f2", "Naik Rp 300.000, menjadi 21 %.", meaning, step, ""},
		{"no figure", "f1", "Pemasukan Anda tetap.", meaning, step, ""},
		{"meningkat is naik", "f2", "Belanja makan meningkat.", meaning, step, ""},
		{"a name with a number", "f3", "Kos 2 turun Rp100.000.", "Kos 2 lebih murah.", "Cek lagi Kos 2.", ""},
		{"dituruni is not turun", "f2", "Makan naik.", meaning, "Turunkan bila perlu, agar tidak naik lagi.", ""},

		{"made up", "f2", "Makan Rp1.600.000.", meaning, step, "rp1.600.000"},
		{"of another fact", "f2", "Makan Rp900.000.", meaning, step, "rp900.000"},
		{"percent of another fact", "f2", "Makan 13%.", meaning, step, "13%"},
		{"rounded", "f2", "Makan Rp1,5 juta.", meaning, step, "rp1,5"},
		{"in words", "f2", "Makan satu setengah juta.", meaning, step, "setengah"},
		{"persen", "f2", "Makan 21 persen.", meaning, step, "21"},
		{"worked out", "f2", "Makan naik 25%.", meaning, step, "25%"},
		{"twice", "f2", "Makan naik dua kali lipat.", meaning, step, "kali"},
		{"no Rp", "f2", "Makan 1.500.000.", meaning, step, "1.500.000"},
		{"wrong way", "f2", "Makan turun Rp300.000.", meaning, step, "turun"},
		{"wrong way in other words", "f3", "Biaya kos bertambah.", meaning, step, "naik"},
		{"no way", "f1", "Pemasukan naik.", meaning, step, "naik"},
		{"no such fact", "f9", "Makan naik.", meaning, step, "f9"},
		{"figure in the meaning", "f2", "Makan naik.", "Ada Rp1.500.000 untuk makan.", step, "rp1.500.000"},
		{"figure in a suggestion", "f2", "Makan naik.", meaning, "Kurangi 10%.", "10%"},
		{"empty", "f2", " \n", meaning, step, "kosong"},
		{"long", "f2", strings.Repeat("a", 401), meaning, step, "400"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]any{"findings": []any{map[string]string{"fact": tt.fact, "text": tt.text}},
				"interpretation": tt.meaning, "suggestions": []string{tt.step}})
			call := ai.ToolCall{}
			call.Function.Name, call.Function.Arguments = "write_insight", string(raw)
			_, problem := read(ai.Reply{ToolCalls: []ai.ToolCall{call}}, facts)
			if (tt.wrong == "") != (problem == "") || !strings.Contains(problem, tt.wrong) {
				t.Fatalf("problem = %q, want %q", problem, tt.wrong)
			}
			if _, problem := read(ai.Reply{Cut: true, ToolCalls: []ai.ToolCall{call}}, facts); problem == "" {
				t.Fatal("a text that was cut off passes")
			}
		})
	}
	if _, problem := read(ai.Reply{Text: "Makan naik."}, facts); problem == "" {
		t.Fatal("a text outside the tool passes")
	}
}

func TestDue(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	for _, tt := range []struct {
		p    period.Period
		want map[string]bool
	}{
		{period.Containing(day("2026-12-24"), 25), map[string]bool{ // 25 Nov to 24 Dec
			"2026-12-24": false, "2026-12-25": true, "2026-12-31": true, "2027-01-01": false}},
		{period.Week.Around(day("2026-12-20"), 25), map[string]bool{ // 14 to 20 December
			"2026-12-20": false, "2026-12-21": true, "2026-12-27": true, "2026-12-28": false}},
		{period.Year.Around(day("2026-12-20"), 25), map[string]bool{
			"2026-12-31": false, "2027-01-01": true, "2027-01-07": true, "2027-01-08": false, "2027-12-31": false}},
	} {
		for today, want := range tt.want {
			if due(tt.p, day(today)) != want {
				t.Errorf("%v due on %s = %v", tt.p, today, !want)
			}
		}
	}
}
