package analysis

import (
	"math/rand/v2"
	"testing"
)

var (
	daily    = Wallet{Role: "daily"}
	buffer   = Wallet{Role: "buffer"}
	invested = Wallet{Role: "investment"}
	card     = Wallet{Role: "debt"}
	mortgage = Wallet{Role: "debt", CountsAsNeed: true}
)

func TestSummarize(t *testing.T) {
	salary := Transaction{Type: "income", Amount: 1000, From: daily}
	for name, c := range map[string]struct {
		transactions                               []Transaction
		income, needs, wants, savings, unallocated int64
		unrecorded                                 Unrecorded
	}{
		"nothing":     {},
		"only income": {transactions: []Transaction{salary}, income: 1000, unallocated: 1000},
		"income put aside": {
			transactions: []Transaction{{Type: "income", Amount: 1000, From: buffer}},
			income:       1000, savings: 1000},
		"a fee is a need, also on a want": {
			transactions: []Transaction{salary, {Type: "expense", Amount: 100, Fee: 5, Bucket: "wants", From: daily}},
			income:       1000, needs: 5, wants: 100, unallocated: 895},
		"moving daily money costs only the fee": {
			transactions: []Transaction{salary, {Type: "transfer", Amount: 100, Fee: 1, From: daily, To: daily}},
			income:       1000, needs: 1, unallocated: 999},
		"saving, and taking some of it back": {
			transactions: []Transaction{salary,
				{Type: "transfer", Amount: 300, From: daily, To: invested},
				{Type: "transfer", Amount: 100, Fee: 2, From: invested, To: daily}},
			income: 1000, needs: 2, savings: 198, unallocated: 800},
		"spent from savings": {
			transactions: []Transaction{{Type: "expense", Amount: 50, Bucket: "needs", From: buffer}},
			needs:        50, savings: -50},
		"a card is paid later": {
			transactions: []Transaction{salary, {Type: "expense", Amount: 200, Bucket: "wants", From: card}},
			income:       1000, wants: 200, savings: -200, unallocated: 1000},
		"and paid in the same period": {
			transactions: []Transaction{salary,
				{Type: "expense", Amount: 200, Bucket: "wants", From: card},
				{Type: "transfer", Amount: 200, From: daily, To: card}},
			income: 1000, wants: 200, unallocated: 800},
		"a mortgage payment with interest is a need": {
			transactions: []Transaction{salary, {Type: "transfer", Amount: 400, Fee: 50, From: daily, To: mortgage}},
			income:       1000, needs: 450, unallocated: 550},
		"borrowed money is no income": {
			transactions: []Transaction{{Type: "transfer", Amount: 500, From: card, To: daily}},
			savings:      -500, unallocated: 500},
		"adjustments stand apart": {
			transactions: []Transaction{salary,
				{Type: "adjustment", Amount: -30, From: daily},
				{Type: "adjustment", Amount: 70, From: invested}},
			income: 1000, unallocated: 1000, unrecorded: Unrecorded{Out: 30, In: 70}},
	} {
		s, u := Summarize(c.transactions)
		got := [5]int64{s.Income, s.Needs.Amount, s.Wants.Amount, s.Savings.Amount, s.Unallocated.Amount}
		if want := [5]int64{c.income, c.needs, c.wants, c.savings, c.unallocated}; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
		if u != c.unrecorded {
			t.Errorf("%s: unrecorded %+v, want %+v", name, u, c.unrecorded)
		}
	}
}

// What is left is exactly what the daily wallets gained (docs/02), as long as
// debts that count as needs only receive payments.
func TestUnallocatedIsTheChangeOfDailyMoney(t *testing.T) {
	wallets := []Wallet{daily, {Role: "daily"}, buffer, {Role: "emergency"}, {Role: "goal"}, invested, card}
	for range 500 {
		var transactions []Transaction
		var change int64
		move := func(w Wallet, amount int64) {
			if w.Role == "daily" {
				change += amount
			}
		}
		for range rand.IntN(30) {
			tr := Transaction{Amount: rand.Int64N(1e9) + 1, From: wallets[rand.IntN(len(wallets))]}
			switch rand.IntN(3) {
			case 0:
				tr.Type = "income"
				move(tr.From, tr.Amount)
			case 1:
				tr.Type, tr.Fee = "expense", rand.Int64N(5000)
				tr.Bucket = []string{"needs", "wants"}[rand.IntN(2)]
				move(tr.From, -tr.Amount-tr.Fee)
			case 2:
				tr.Type, tr.Fee = "transfer", rand.Int64N(5000)
				tr.To = append(wallets, mortgage)[rand.IntN(len(wallets)+1)]
				move(tr.From, -tr.Amount-tr.Fee)
				move(tr.To, tr.Amount)
			}
			transactions = append(transactions, tr)
		}
		if s, _ := Summarize(transactions); s.Unallocated.Amount != change {
			t.Fatalf("unallocated %d, daily money changed by %d: %+v", s.Unallocated.Amount, change, transactions)
		}
	}
}

func TestPercent(t *testing.T) {
	for _, c := range []struct {
		part, whole int64
		want        int
	}{{0, 3, 0}, {1, 3, 33}, {2, 3, 67}, {1, 200, 1}, {-1, 200, -1}, {-1, 3, -33}, {5, 4, 125}, {1e15, 1e15, 100}} {
		if got := percent(c.part, c.whole); got == nil || *got != c.want {
			t.Errorf("percent(%d, %d) = %v, want %d", c.part, c.whole, got, c.want)
		}
	}
	if percent(5, 0) != nil {
		t.Error("without income there is no percentage")
	}
}
