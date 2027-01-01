package ledger

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"arta-api/internal/period"
)

func date(text string) time.Time {
	day, _ := time.Parse(time.DateOnly, text)
	return day
}

// january is a salary that just arrived, a paylater that is due, a data plan
// that is due today, and nothing known about what living costs.
func january() situation {
	p := period.Containing(date("2027-01-01"), 1)
	return situation{current: p, target: p, today: date("2027-01-01"), daily: 4000000,
		debts: []leftLine{{Name: "Bayar Paylater", Amount: 900000, From: fromRecords, known: "Paylater"}},
		rules: []rule{{name: "Kuota", known: "Kuota", amount: 60000, need: true, due: []time.Time{date("2027-01-01")}}}}
}

func TestRemain(t *testing.T) {
	needs := func(amount int64) *int64 { return &amount }
	month := func(name string, amount float64) said {
		return said{Name: name, Amount: amount, Per: "month", Living: true}
	}
	daily := []said{month("bensin", 150000), month("makan", 750000)}
	december := period.Containing(date("2026-12-30"), 1)
	for _, tt := range []struct {
		name   string
		change func(*situation)
		in     remainderInput
		left   int64
		minus  string // the lines
	}{
		{"what the records say", nil, remainderInput{}, 3040000, "Bayar Paylater 900000; Kuota 60000"},
		{"with what the user says", nil, remainderInput{Costs: append(daily, said{Name: "kuota", Amount: 60000}, said{Name: "servis", Amount: 95000})}, 2045000,
			"Bayar Paylater 900000; Kuota 60000; Kebutuhan harian, yaitu bensin, makan 900000; servis 95000"},
		{"the bill by its name, for another amount", nil, remainderInput{Costs: []said{{Name: "paylater", Amount: 500000}}}, 3440000, "Bayar Paylater 500000; Kuota 60000"},
		{"a bill that waits", nil, remainderInput{LeaveOut: []string{"paylater"}}, 3940000, "Kuota 60000"},
		{"per day and per week", nil, remainderInput{Costs: []said{{Name: "makan", Amount: 20000, Per: "day", Living: true}, {Name: "kopi", Amount: 10000, Times: 2, Per: "week"}}},
			2331429, "Bayar Paylater 900000; Kuota 60000; Kebutuhan harian, yaitu makan 620000; kopi 88571"},
		{"the living cost that was filled in", func(s *situation) { s.needs = needs(1560000) }, remainderInput{}, 1540000,
			"Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup lainnya 1500000"},
		{"a part of that living cost", func(s *situation) { s.needs = needs(1560000) }, remainderInput{Costs: daily}, 1540000,
			"Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup lainnya 1500000"},
		{"all there is instead of it", func(s *situation) { s.needs = needs(1560000) }, remainderInput{Costs: daily, All: true}, 2140000,
			"Bayar Paylater 900000; Kuota 60000; Kebutuhan harian, yaitu bensin, makan 900000"},
		{"halfway, with half of it recorded", func(s *situation) {
			s.today, s.recorded, s.confirmed = date("2027-01-16"), 510000, 60000
			s.rules[0].due = nil
			s.rules[0].doneInPeriod = true
		},
			remainderInput{Costs: append(daily, said{Name: "kuota", Amount: 60000})}, 2650000, "Bayar Paylater 900000; Kebutuhan harian, yaitu bensin, makan 450000"},
		{"a bill that was paid", func(s *situation) {
			s.settled, s.debts = []leftLine{{Name: "Paylater", Amount: 900000, known: "Paylater"}}, nil
		}, remainderInput{Costs: []said{{Name: "paylater", Amount: 900000}}}, 3940000, "Kuota 60000"},
		{"money for the next period", func(s *situation) { s.ahead = 3000000 }, remainderInput{}, 40000,
			"Bayar Paylater 900000; Pemasukan yang sudah masuk untuk periode berikutnya 3000000; Kuota 60000"},
		{"the next period, before it began", func(s *situation) {
			s.current, s.today, s.ahead, s.needs, s.recorded = december, date("2026-12-30"), 3000000, needs(1560000), 1500000
		}, remainderInput{}, 1480000, "Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup sampai akhir periode ini 60000; Kebutuhan hidup lainnya 1500000"},
		{"the next period with the user's own costs", func(s *situation) {
			s.current, s.today, s.ahead = december, date("2026-12-30"), 3000000
		}, remainderInput{Costs: daily}, 2081935, "Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup sampai akhir periode ini 58065; Kebutuhan harian, yaitu bensin, makan 900000"},
		{"more money", func(s *situation) { s.savings = 500000 }, remainderInput{Savings: true, Extra: []said{{Name: "jual sepeda", Amount: 200000}}}, 3740000,
			"Bayar Paylater 900000; Kuota 60000"},
		{"too little", nil, remainderInput{Costs: []said{{Name: "HP", Amount: 5000000}}}, -1960000, "Bayar Paylater 900000; Kuota 60000; HP 5000000"},
	} {
		s := january()
		if tt.change != nil {
			tt.change(&s)
		}
		out := remain(s, tt.in)
		var lines []string
		for _, l := range out.Minus {
			lines = append(lines, l.Name+" "+json.Number(jsonOf(l.Amount)).String())
		}
		if got := strings.Join(lines, "; "); out.Left-out.Short != tt.left || got != tt.minus || out.Left > 0 && out.Short > 0 {
			t.Errorf("%s: %d from %s\nwant %d from %s", tt.name, out.Left-out.Short, got, tt.left, tt.minus)
		}
	}

	// The sum that the user can check, and what is missing.
	out := remain(january(), remainderInput{Costs: daily})
	if out.Mentioned.Total != 900000 || out.Mentioned.Living != 900000 || out.Missing != "" {
		t.Errorf("%+v", out.Mentioned)
	}
	if out := remain(january(), remainderInput{}); out.Missing == "" || *out.PerDay != 3040000/31 || out.Minus[1].Day != "Jumat" {
		t.Errorf("%+v", out)
	}
}

func jsonOf(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestRemainderTakesNoInventedAmounts(t *testing.T) {
	known := func(amount int64) bool { return amount == 150000 }
	for _, tt := range []struct {
		name string
		in   remainderInput
		want string
	}{
		{"written", remainderInput{Costs: []said{{Name: "bensin", Amount: 150000}}}, ""},
		{"made up", remainderInput{Costs: []said{{Name: "bensin", Amount: 150000}, {Name: "makan", Amount: 900000}}}, "tidak ditulis pengguna: makan."},
		{"made up income", remainderInput{Extra: []said{{Name: "bonus", Amount: 1000000}}}, "bonus"},
		{"an amount in a name", remainderInput{Costs: []said{{Name: "makan 900.000", Amount: 150000}}}, "tanpa nominal"},
		{"half a rupiah", remainderInput{Costs: []said{{Name: "bensin", Amount: 0.5}}}, "rupiah bulat"},
		{"without a name", remainderInput{Costs: []said{{Name: " ", Amount: 150000}}}, "name"},
		{"per year", remainderInput{Costs: []said{{Name: "pajak", Amount: 150000, Per: "year"}}}, "per"},
	} {
		if got := tt.in.check(known); (got == "") != (tt.want == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}
