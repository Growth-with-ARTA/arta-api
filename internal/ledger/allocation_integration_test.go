//go:build integration

package ledger

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAllocation(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
	names := map[string]string{}
	read := func() *allocation {
		t.Helper()
		now, _ := time.Parse(time.RFC3339, goalsNow)
		out, err := NewService(b.db, nil, prices).allocationAt(context.Background(), id, now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	want := func(rows ...string) {
		t.Helper()
		var got []string
		for _, r := range read().Plan.Rows {
			name := r.Kind
			if r.AccountID != nil {
				name = names[*r.AccountID]
			}
			if r.GoalID != nil {
				name = names[*r.GoalID]
			}
			got = append(got, fmt.Sprintf("%s %s %d", name, r.Reason, r.Amount))
		}
		if strings.Join(got, "\n") != strings.Join(rows, "\n") {
			t.Fatalf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(rows, "\n"))
		}
	}
	add := func(path, name string, body object) string {
		t.Helper()
		made := b.do(201, "POST", path, b.token, with(object{"id": uuid.NewString()}, body))["id"].(string)
		names[made] = name
		return made
	}
	wallet := func(name string, changes object) string {
		t.Helper()
		return add("/accounts", name, with(with(bank(uuid.NewString()), object{"opening_date": "2020-01-01"}), changes))
	}

	if out := read(); out.Plan != nil || out.Periods != 0 {
		t.Fatalf("before a period ended = %+v", out)
	}
	b.post(with(b.expense(4000000), object{"occurred_at": "2026-11-02T03:00:00Z"}))
	if out := read(); out.Plan != nil || out.Periods != 1 {
		t.Fatalf("without income = %+v", out)
	}
	b.post(with(b.expense(10000000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-11-02T03:00:00Z"}))

	// A loan with an installment, a motorcycle whose installment is a need, and
	// a card that is always paid in full.
	loan := wallet("loan", object{"kind": "debt", "role": "debt", "debt_type": "loan", "opening_balance": -900000})
	motor := wallet("motor", object{"kind": "debt", "role": "debt", "debt_type": "installment", "opening_balance": -700000})
	always := wallet("always", object{"kind": "debt", "role": "debt", "debt_type": "paylater", "opening_balance": -80000, "paid_in_full": true})
	pay := func(to string, amount, fee int) {
		t.Helper()
		rule := with(b.internet("2026-12-28"), object{"type": "transfer", "category_id": nil, "to_account_id": to,
			"amount": amount, "fee": fee, "unit": "month", "every": 1})
		add("/recurring", "", with(rule, object{"id": uuid.NewString()}))
	}
	pay(loan, 300000, 2500)
	pay(motor, 500000, 0)
	pay(always, 80000, 0)
	goal := func(name string, changes object) string {
		t.Helper()
		return add("/goals", name, with(b.goal(object{"id": uuid.NewString()}), changes))
	}
	laptop := goal("laptop", object{"target_amount": 400000})
	goal("paused", object{"status": "paused", "priority": 1})
	goal("fund", object{"kind": "emergency", "target_amount": nil})
	goal("holiday", object{"priority": 3, "target_amount": 900000, "deadline": "2027-02-10"})
	b.do(201, "POST", "/goal-entries", b.token, b.entry(laptop, 100000, nil))

	// Step 1: all of the savings, after the bill of the card, which has no
	// installment, and the installment of the loan.
	names[b.card] = "card"
	want("card smallest_debt 250000", "loan installment 300000", "buffer first_step 2450000", "holiday goal_estimate 300000", "free remainder 2700000")
	if p := read().Plan; p.Needs.Recurring != 502500 || p.Needs.Amount != 4000000 || p.Savings.Amount != 3000000 {
		t.Fatalf("plan = %+v", p)
	}

	// Step 2: the smallest first, less what the installments pay already.
	wallet("reserve", object{"role": "buffer", "opening_balance": 10000000})
	want("card smallest_debt 250000", "loan installment 300000", "motor smallest_debt 200000", "loan smallest_debt 600000",
		"laptop goal_target 300000", "free remainder 1350000", "holiday goal_estimate 300000", "free remainder 2700000")

	// What was recorded so far comes along, and more income makes a larger plan.
	b.post(with(b.expense(20000000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-12-05T03:00:00Z"}))
	if out := read(); out.Summary.Income != 20000000 || out.Plan.Income.Basis != "recorded" || out.Plan.Wants.Amount != 6000000 {
		t.Fatalf("more income = %+v", out.Plan)
	}

	ada := open(b.env, "ada")
	if out := ada.do(200, "GET", "/analysis/allocation", ada.token, nil); out["plan"] != nil || out["period"] == nil {
		t.Fatalf("ada = %v", out)
	}
}
