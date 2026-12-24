//go:build integration

package ledger

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"arta-api/internal/analysis"
)

// stepState writes whether a step is met as one word.
func stepState(s analysis.Step) string {
	switch {
	case !s.Applicable:
		return "n/a"
	case s.Met == nil:
		return "unknown"
	case *s.Met:
		return "met"
	}
	return "open"
}

func TestLadder(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
	want := func(current int, states ...string) *ladder {
		t.Helper()
		now, _ := time.Parse(time.RFC3339, goalsNow)
		out, err := NewService(b.db, nil, prices).ladderAt(context.Background(), id, now)
		if err != nil {
			t.Fatal(err)
		}
		for i, state := range states {
			if got := stepState(out.Steps[i]); got != state {
				t.Fatalf("step %d is %s, want %s: %+v", i+1, got, state, out.Steps[i].Progress)
			}
		}
		if out.CurrentStep != current {
			t.Fatalf("current = %d, want %d", out.CurrentStep, current)
		}
		return out
	}
	wallet := func(changes object) string {
		t.Helper()
		body := with(with(bank(uuid.NewString()), object{"opening_date": "2020-01-01"}), changes)
		return b.do(201, "POST", "/accounts", b.token, body)["id"].(string)
	}
	owes := func(kind string, balance int) string {
		t.Helper()
		return wallet(object{"kind": "debt", "role": "debt", "debt_type": kind, "opening_balance": balance})
	}
	change := func(path string, version int, changes object) {
		t.Helper()
		b.do(200, "PATCH", path, b.token, with(object{"version": version}, changes))
	}

	// The money in daily wallets does not count.
	out := want(1, "open", "open", "unknown", "unknown", "unknown", "n/a", "open")
	if out.Steps[0].Progress.Value != 0 || out.Steps[1].Progress.Value != 250000 {
		t.Fatalf("progress = %+v, %+v", out.Steps[0].Progress, out.Steps[1].Progress)
	}

	// 1: what is in the archive does not count.
	wallet(object{"role": "buffer", "opening_balance": 8000000})
	change("/accounts/"+wallet(object{"role": "buffer", "opening_balance": 5000000}), 1, object{"archived": true})
	want(1, "open")
	wallet(object{"role": "emergency", "opening_balance": 5000000})
	want(2, "met", "open")

	// 2: a card with too much on it does not pay another debt.
	b.post(b.transfer(b.bri, b.card, 300000, 0))
	loan := owes("loan", -40000)
	if out := want(2, "met", "open"); out.Steps[1].Progress.Value != 40000 {
		t.Fatalf("debt = %+v", out.Steps[1].Progress)
	}
	change("/accounts/"+loan, 1, object{"archived": true})
	change("/accounts/"+owes("paylater", -90000), 1, object{"paid_in_full": true})
	want(3, "met", "met", "unknown", "unknown")

	// 3: there is a target without a goal for it, also from two periods.
	b.post(with(b.expense(1500000), object{"occurred_at": "2026-10-20T03:00:00Z"}))
	out = want(4, "met", "met", "met", "unknown")
	if p := out.Steps[2].Progress; p.Value != 3000000 || p.Target != 2250000 || out.Emergency.Periods != 2 || out.Emergency.Basis != "expense" {
		t.Fatalf("fund = %+v from %+v", p, out.Emergency)
	}

	// 4: a fifth of the income of three periods, less what was taken out.
	b.post(with(b.expense(5000000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-09-05T03:00:00Z"}))
	stocks := wallet(object{"kind": "investment", "role": "investment", "opening_balance": 900000})
	invest := func(from, to string, amount int, day string) {
		t.Helper()
		b.post(with(b.transfer(from, to, amount, 0), object{"occurred_at": day + "T03:00:00Z"}))
	}
	invest(b.bri, stocks, 1199999, "2026-09-06")
	invest(stocks, b.bri, 200000, "2026-11-06")
	invest(b.bri, stocks, 700000, "2026-12-06") // this period did not end yet
	if out := want(4, "met", "met", "met", "open"); out.Steps[3].Progress.Value != 999999 || *out.Steps[3].Progress.Percent != 99 {
		t.Fatalf("invested = %+v", out.Steps[3].Progress)
	}
	invest(b.bri, stocks, 1, "2026-11-07")
	want(5, "met", "met", "met", "met", "unknown", "n/a", "open")

	// 5: with children, or plans for them.
	me := func(has, plans any) {
		t.Helper()
		b.do(200, "PATCH", "/me", b.token, object{"has_children": has, "plans_children": plans})
	}
	me(false, nil)
	want(7, "met", "met", "met", "met", "n/a")
	me(false, true)
	want(5, "met", "met", "met", "met", "open")
	school := "/goals/" + b.do(201, "POST", "/goals", b.token, b.goal(object{"kind": "education"}))["id"].(string)
	save := func(amount int, day string, transaction any) {
		t.Helper()
		b.do(201, "POST", "/goal-entries", b.token, with(b.entry(school[len("/goals/"):], amount, transaction), object{"occurred_on": day}))
	}
	save(100000, "2026-09-30", nil) // four periods ago, counting this one
	save(-1000, "2026-12-02", nil)
	move := b.post(b.transfer(b.bri, b.gopay, 3000, 0))
	save(3000, "2026-12-20", move["id"])
	want(7, "met", "met", "met", "met", "met")
	b.patch(move["id"], object{"version": 1, "deleted": true})
	want(5, "met", "met", "met", "met", "open")
	save(1, "2026-10-01", nil)
	want(7, "met", "met", "met", "met", "met")
	change(school, 1, object{"status": "paused"})
	want(5, "met", "met", "met", "met", "open")
	change(school, 2, object{"status": "achieved"})
	want(7, "met", "met", "met", "met", "met")
	change(school, 3, object{"status": "archived"})
	want(5, "met", "met", "met", "met", "open")
	// Long ago, but all of it.
	change(school, 4, object{"status": "active", "target_amount": 99001})
	want(7, "met", "met", "met", "met", "met", "n/a")

	// 6 and 7: a mortgage does not count as a small debt.
	house := owes("mortgage", -5000)
	if out := want(6, "met", "met", "met", "met", "met", "open", "open"); out.Steps[5].Progress.Value != 5000 {
		t.Fatalf("mortgage = %+v", out.Steps[5].Progress)
	}
	b.post(b.transfer(b.bri, house, 5000, 0))
	want(7, "met", "met", "met", "met", "met", "met", "open")

	ada := open(b.env, "ada")
	answer := ada.do(200, "GET", "/analysis/ladder", ada.token, nil)
	first := rows(answer, "steps")[0].(object)
	if answer["current_step"] != 1.0 || first["met"] != false || first["progress"].(object)["value"] != 0.0 ||
		answer["emergency"].(object)["average"] != nil || answer["attribution"] == "" {
		t.Fatalf("ada = %v", answer)
	}
	b.do(401, "GET", "/analysis/ladder", "", nil)
}
