package ledger

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"arta-api/internal/analysis"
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
	needs := func(amount int64) *analysis.NeedsEstimate {
		return &analysis.NeedsEstimate{Part: analysis.Part{Amount: amount}, Source: "average"}
	}
	// What the user filled in, next to the data plan that comes back.
	living := func(amount int64) *analysis.NeedsEstimate {
		return &analysis.NeedsEstimate{Part: analysis.Part{Amount: amount + 60000}, Source: "living_cost", Recurring: 60000, Living: &amount}
	}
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
			"Bayar Paylater 900000; Kuota 60000; bensin 150000; makan 750000; servis 95000"},
		{"the bill by its name, for another amount", nil, remainderInput{Costs: []said{{Name: "paylater", Amount: 500000}}}, 3440000, "Bayar Paylater 500000; Kuota 60000"},
		{"a bill that waits", nil, remainderInput{LeaveOut: []string{"paylater"}}, 3940000, "Kuota 60000"},
		{"per day and per week", nil, remainderInput{Costs: []said{{Name: "makan", Amount: 20000, Per: "day", Living: true}, {Name: "kopi", Amount: 10000, Times: 2, Per: "week"}}},
			2331429, "Bayar Paylater 900000; Kuota 60000; makan 620000; kopi 88571"},
		{"the living cost that was filled in", func(s *situation) { s.needs = needs(1560000) }, remainderInput{}, 1540000,
			"Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup lainnya 1500000"},
		{"a part of that living cost", func(s *situation) { s.needs = needs(1560000) }, remainderInput{Costs: daily}, 1540000,
			"Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup lainnya 1500000"},
		{"all there is instead of it", func(s *situation) { s.needs = needs(1560000) }, remainderInput{Costs: daily, All: true}, 2140000,
			"Bayar Paylater 900000; Kuota 60000; bensin 150000; makan 750000"},
		{"halfway, with half of it recorded", func(s *situation) {
			s.today, s.now = date("2027-01-16"), analysis.Summary{Needs: analysis.Part{Amount: 510000}, Daily: 450000, Recurring: 60000}
			s.rules[0].due = nil
			s.rules[0].doneInPeriod = true
		},
			remainderInput{Costs: append(daily, said{Name: "kuota", Amount: 60000})}, 2650000, "Bayar Paylater 900000; Sisa kebutuhan harian, yaitu bensin, makan 450000"},
		{"a bill that was paid", func(s *situation) {
			s.settled, s.debts = []leftLine{{Name: "Paylater", Amount: 900000, known: "Paylater"}}, nil
		}, remainderInput{Costs: []said{{Name: "paylater", Amount: 900000}}}, 3940000, "Kuota 60000"},
		{"money for the next period", func(s *situation) { s.ahead = 3000000 }, remainderInput{}, 40000,
			"Bayar Paylater 900000; Pemasukan yang sudah masuk untuk periode berikutnya 3000000; Kuota 60000"},
		{"the next period, before it began", func(s *situation) {
			s.current, s.today, s.ahead, s.needs, s.now.Needs.Amount = december, date("2026-12-30"), 3000000, needs(1560000), 1500000
		}, remainderInput{}, 1480000, "Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup sampai akhir periode ini 60000; Kebutuhan hidup lainnya 1500000"},
		{"the next period with the user's own costs", func(s *situation) {
			s.current, s.today, s.ahead = december, date("2026-12-30"), 3000000
		}, remainderInput{Costs: daily}, 2081935, "Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup sampai akhir periode ini 58065; bensin 150000; makan 750000"},
		{"more money", func(s *situation) { s.savings = 500000 }, remainderInput{Savings: true, Extra: []said{{Name: "jual sepeda", Amount: 200000}}}, 3740000,
			"Bayar Paylater 900000; Kuota 60000"},
		{"too little", nil, remainderInput{Costs: []said{{Name: "HP", Amount: 5000000}}}, -1960000, "Bayar Paylater 900000; Kuota 60000; HP 5000000"},
		{"a subscription and a gift leave the living cost alone", func(s *situation) {
			s.needs, s.now.Needs.Amount = living(900000), 85000
		}, remainderInput{}, 2140000, "Bayar Paylater 900000; Kuota 60000; Makan, bensin, dan kebutuhan harian lain 900000"},
		{"food does not", func(s *situation) {
			s.needs, s.now = living(900000), analysis.Summary{Needs: analysis.Part{Amount: 285000}, Daily: 200000}
		}, remainderInput{}, 2340000, "Bayar Paylater 900000; Kuota 60000; Makan, bensin, dan kebutuhan harian lain 700000"},
		{"nor to the daily needs that the user names", func(s *situation) { s.now.Needs.Amount = 85000 }, remainderInput{Costs: daily}, 2140000,
			"Bayar Paylater 900000; Kuota 60000; bensin 150000; makan 750000"},
		{"a bill of every three months is not paid from the food", func(s *situation) {
			s.needs, s.rules[0].amount = living(900000), 180000
		}, remainderInput{}, 2020000, "Bayar Paylater 900000; Kuota 180000; Makan, bensin, dan kebutuhan harian lain 900000"},
		{"the living cost of the next period", func(s *situation) {
			s.current, s.today, s.ahead, s.needs = december, date("2026-12-30"), 3000000, living(900000)
			s.now = analysis.Summary{Needs: analysis.Part{Amount: 975000}, Daily: 850000, Recurring: 60000}
		}, remainderInput{}, 2090000, "Bayar Paylater 900000; Kuota 60000; Kebutuhan hidup sampai akhir periode ini 50000; Makan, bensin, dan kebutuhan harian lain 900000"},
		{"the bill by another name", nil, remainderInput{Costs: []said{{Name: "paket data", Amount: 60000, Bill: true}}}, 3040000, "Bayar Paylater 900000; Kuota 60000"},
		{"its own name goes first", nil, remainderInput{Costs: []said{{Name: "listrik", Amount: 60000, Bill: true}, {Name: "kuota", Amount: 60000, Bill: true}}}, 2980000,
			"Bayar Paylater 900000; Kuota 60000; listrik 60000"},
		{"another thing for the same amount", nil, remainderInput{Costs: []said{{Name: "sandal", Amount: 60000}}}, 2980000,
			"Bayar Paylater 900000; Kuota 60000; sandal 60000"},
		{"food for the same amount", nil, remainderInput{Costs: []said{{Name: "makan", Amount: 60000, Living: true, Bill: true}}}, 2980000,
			"Bayar Paylater 900000; Kuota 60000; makan 60000"},
		{"a debt for the same amount", nil, remainderInput{Costs: []said{{Name: "HP", Amount: 900000, Bill: true}}}, 2140000, "Bayar Paylater 900000; Kuota 60000; HP 900000"},
		{"two bills for the same amount", func(s *situation) {
			s.rules = append(s.rules, rule{name: "Musik", known: "Musik", amount: 60000, need: true, due: s.rules[0].due})
		}, remainderInput{Costs: []said{{Name: "paket data", Amount: 60000, Bill: true}}}, 2920000, "Bayar Paylater 900000; Kuota 60000; Musik 60000; paket data 60000"},
		{"a bill that was paid by another name", func(s *situation) {
			s.rules[0].due, s.rules[0].doneInPeriod = nil, true
		}, remainderInput{Costs: []said{{Name: "paket data", Amount: 60000, Bill: true}}}, 3100000, "Bayar Paylater 900000"},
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
	if out := remain(january(), remainderInput{}); out.Missing == "" || out.PerDay != nil || *out.Before != 3040000/31 || out.Minus[1].Day != "Jumat" {
		t.Errorf("%+v", out)
	}
	filled := january()
	filled.needs = living(900000)
	if out := remain(filled, remainderInput{}); out.Minus[2].From != fromLiving || out.Missing != "" {
		t.Errorf("%+v", out)
	}
	out = remain(january(), remainderInput{Costs: append(daily, said{Name: "paket data", Amount: 60000, Bill: true})})
	if len(out.Same) != 1 || out.Same[0] != (sameAmount{"paket data", "Kuota"}) || *out.PerDay != 2140000/31 || out.Before != nil {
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
