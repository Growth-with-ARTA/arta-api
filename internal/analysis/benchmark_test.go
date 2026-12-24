package analysis

import (
	"math/rand/v2"
	"testing"
)

func TestSplitAddsUp(t *testing.T) {
	for _, income := range []int64{0, 1, 2, 3, 5, 7, 99, 5200000, 1e15 + 1} {
		s := NewSplit(income)
		if s.Needs.Amount+s.Wants.Amount+s.Savings.Amount != income || s.Savings.Amount < 0 {
			t.Errorf("%d: %+v", income, s)
		}
	}
	if s := NewSplit(5200000); s.Needs.Amount != 2600000 || s.Wants.Amount != 1560000 || *s.Savings.Percent != 20 {
		t.Errorf("split = %+v", s)
	}
}

func TestBreakdown(t *testing.T) {
	now := []Transaction{
		{Type: "income", Amount: 1000, From: daily},
		{Type: "expense", Amount: 100, Fee: 5, Bucket: "wants", CategoryID: "fun", From: daily},
		{Type: "expense", Amount: 200, Bucket: "needs", CategoryID: "food", From: daily},
		{Type: "transfer", Amount: 400, Fee: 50, From: daily, To: mortgage},
		{Type: "transfer", Amount: 60, From: daily, To: card},
		{Type: "adjustment", Amount: -9, From: daily},
	}
	before := []Transaction{{Type: "expense", Amount: 70, Bucket: "needs", CategoryID: "health", From: daily}}
	got := Breakdown(now, before)
	want := []struct {
		kind, category, bucket string
		amount, previous       int64
		percent                int
	}{
		{"debt", "", "needs", 400, 0, 40},
		{"category", "food", "needs", 200, 0, 20},
		{"category", "fun", "wants", 100, 0, 10},
		{"fee", "", "needs", 55, 0, 6},
		{"category", "health", "needs", 0, 70, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		p := got[i]
		if p.Kind != w.kind || p.Bucket != w.bucket || p.Amount != w.amount || *p.Previous != w.previous || *p.Percent != w.percent ||
			(p.CategoryID != nil) != (w.kind == "category") || p.CategoryID != nil && *p.CategoryID != w.category {
			t.Errorf("place %d: got %+v, want %+v", i, p, w)
		}
	}
	// At the start of a period nothing is spent yet, and what was largest leads.
	if fresh := Breakdown(nil, now); fresh[0].Kind != "debt" || *fresh[3].Previous != 55 || fresh[0].Percent != nil {
		t.Errorf("a fresh period: %+v", fresh)
	}
	if first := Breakdown(now, nil); len(first) != 4 || first[0].Previous != nil {
		t.Errorf("without an earlier period: %+v", first)
	}
	if none := Breakdown(nil, nil); none == nil || len(none) != 0 {
		t.Errorf("nothing = %v, want an empty list", none)
	}
}

// The pieces are the needs and the wants, in both periods.
func TestBreakdownAddsUp(t *testing.T) {
	wallets := []Wallet{daily, buffer, invested, card, mortgage}
	random := func() []Transaction {
		out := []Transaction{{Type: "income", Amount: rand.Int64N(1e9) + 1, From: daily}}
		for range rand.IntN(30) {
			out = append(out, Transaction{
				Type:   []string{"income", "expense", "transfer", "adjustment"}[rand.IntN(4)],
				Amount: rand.Int64N(1e9) + 1, Fee: rand.Int64N(3) * 2500,
				Bucket: []string{"needs", "wants", ""}[rand.IntN(3)], CategoryID: string(rune('a' + rand.IntN(4))),
				From: wallets[rand.IntN(len(wallets))], To: wallets[rand.IntN(len(wallets))],
			})
		}
		return out
	}
	for range 500 {
		now, before := random(), random()
		sums, earlier := map[string]int64{}, map[string]int64{}
		for _, p := range Breakdown(now, before) {
			sums[p.Bucket] += p.Amount
			earlier[p.Bucket] += *p.Previous
		}
		for _, c := range []struct {
			transactions []Transaction
			sums         map[string]int64
		}{{now, sums}, {before, earlier}} {
			if s, _ := Summarize(c.transactions); s.Needs.Amount != c.sums["needs"] || s.Wants.Amount != c.sums["wants"] {
				t.Fatalf("pieces %v, summary %+v of %+v", c.sums, s, c.transactions)
			}
		}
	}
}
