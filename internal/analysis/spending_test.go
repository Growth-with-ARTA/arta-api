package analysis

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSpending(t *testing.T) {
	buy := func(category, merchant string, amount int64) Transaction {
		return Transaction{Type: "expense", Amount: amount, Bucket: "wants", CategoryID: category, Merchant: merchant}
	}
	now := []Transaction{
		buy("food", " kopi  Pagi ", 20000), buy("food", "Kopi Pagi", 50000), buy("fun", "KOPI PAGI", 10000),
		buy("food", "", 5000), buy("food", "", 5000), buy("food", "", 5000),
		buy("fun", "", 5000), buy("fun", "", 5000), // twice is no habit
		buy("fun", "Parkir", 1000), buy("fun", "Parkir", 1000), buy("fun", "Parkir", 1000), buy("fun", "Parkir", 1000),
		buy("fun", "Kopi Pagi", 50001), // not small
		{Type: "transfer", Amount: 1000, Fee: 2500, From: Wallet{Role: RoleDaily}, To: Wallet{Role: RoleDaily}},
		{Type: "adjustment", Amount: -7000, From: Wallet{Role: RoleDaily}},
		{Type: "income", Amount: 900000, From: Wallet{Role: RoleDaily}},
	}
	s := NewSpending(now, nil, 50000)
	if s.Total != 161501 || s.Previous != nil || s.Unrecorded.Out != 7000 {
		t.Fatalf("%+v", s)
	}
	if food := s.Pieces[0]; food.Amount != 85000 || food.Count != 5 || *food.Percent != 53 {
		t.Fatalf("pieces = %+v", s.Pieces)
	}
	if s.Small.Total != 109000 || s.Small.Count != 12 || !slices.Equal(s.Small.Often, []Habit{ // the most often first, then the most money
		{"Parkir", "fun", 4000, 4}, {"kopi Pagi", "food", 80000, 3}, {"", "food", 15000, 3}}) {
		t.Fatalf("small = %+v", s.Small)
	}
	if empty := NewSpending(nil, now, 50000); empty.Total != 0 || *empty.Previous != s.Total || empty.Small.Often == nil ||
		empty.Pieces[0].Percent != nil || empty.Pieces[0].Count != 0 {
		t.Fatalf("empty = %+v", empty)
	}
}

func TestSpendingAddsUp(t *testing.T) {
	for range 500 {
		now, before := randomPeriod(), randomPeriod()
		s := NewSpending(now, before, 50000)
		var amount, was int64
		for _, p := range s.Pieces {
			amount += p.Amount
			if p.Previous != nil {
				was += *p.Previous
			}
		}
		if amount != s.Total || s.Previous != nil && was != *s.Previous || s.Small.Total > s.Total {
			t.Fatalf("%d of %+v", amount, s)
		}
	}
}

func randomPeriod() []Transaction {
	out := make([]Transaction, rand.IntN(20))
	for i := range out {
		out[i] = Transaction{Type: []string{"expense", "expense", "transfer", "income", "adjustment"}[rand.IntN(5)],
			Amount: 1 + rand.Int64N(90000), Fee: rand.Int64N(2) * 2500, Bucket: []string{"needs", "wants"}[rand.IntN(2)],
			Merchant: []string{"", "Kopi", "Parkir"}[rand.IntN(3)], From: Wallet{Role: RoleDaily},
			To: Wallet{Role: RoleDebt, CountsAsNeed: rand.IntN(2) == 0}}
		if out[i].Type == "expense" {
			out[i].CategoryID = out[i].Bucket + []string{"1", "2"}[rand.IntN(2)]
		}
		if out[i].Type != "transfer" {
			out[i].To = Wallet{}
		}
	}
	return out
}

func TestSmallLimit(t *testing.T) {
	for _, c := range []struct {
		incomes []int64
		want    int64
	}{{nil, 50000}, {[]int64{0}, 50000}, {[]int64{3000000}, 50000}, {[]int64{8000000, 4000000, 0}, 50000}, {[]int64{9000000, 7000000}, 80000}} {
		var closed []Summary
		for _, income := range c.incomes {
			closed = append(closed, Summary{Income: income})
		}
		if got := SmallLimit(closed); got != c.want {
			t.Errorf("%v: %d, not %d", c.incomes, got, c.want)
		}
	}
}
