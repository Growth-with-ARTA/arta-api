//go:build integration

package ledger

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHealth(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.do(201, "POST", "/accounts", b.token, with(bank(uuid.NewString()), object{"role": "emergency", "opening_balance": 13000000}))
	b.post(with(b.expense(2000000), object{"occurred_at": "2026-11-20T03:00:00Z"}))
	b.post(with(b.expense(8000000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-11-20T03:00:00Z"}))

	// Counted: the bill with its fee, and paying the card. Not: the salary, and
	// moving money to an own wallet.
	b.do(201, "POST", "/recurring", b.token, with(b.internet("2026-12-28"), object{"amount": 300000, "fee": 2500, "unit": "month", "every": 1}))
	again := func(changes object) object {
		rule := with(b.internet("2026-12-28"), object{"id": uuid.NewString(), "fee": 0, "unit": "month", "every": 1})
		return b.do(201, "POST", "/recurring", b.token, with(rule, changes))
	}
	again(object{"type": "transfer", "category_id": nil, "to_account_id": b.card, "amount": 600000, "every": 2})
	again(object{"type": "transfer", "category_id": nil, "to_account_id": b.gopay, "amount": 7})
	again(object{"type": "income", "category_id": b.salary, "amount": 8000000})
	gone := again(object{"amount": 9})
	b.do(200, "PATCH", "/recurring/"+gone["id"].(string), b.token, object{"version": 1, "deleted": true})

	read := func() *health {
		t.Helper()
		now, _ := time.Parse(time.RFC3339, goalsNow)
		id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
		out, err := NewService(b.db, nil, prices).healthAt(context.Background(), id, now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	h := read()
	if h.Obligations.PerPeriod != 602500 || *h.Obligations.Percent != 8 {
		t.Fatalf("obligations = %+v", h.Obligations)
	}
	// Without a buffer the first step takes 10 million.
	if h.Emergency.Saved != 3000000 || *h.Emergency.Months != 1.5 || h.Emergency.Periods != 1 {
		t.Fatalf("emergency = %+v", h.Emergency)
	}
	if h.Completeness.ToReconcile == 0 || h.Completeness.Percent != nil {
		t.Fatalf("completeness = %+v", h.Completeness)
	}

	// A card that is always paid in full repeats spending that counted already.
	if _, err := b.db.Exec(`UPDATE accounts SET paid_in_full = true WHERE id = $1`, b.card); err != nil {
		t.Fatal(err)
	}
	if h := read(); h.Obligations.PerPeriod != 302500 {
		t.Fatalf("obligations = %+v", h.Obligations)
	}

	ada := open(b.env, "ada")
	out := ada.do(200, "GET", "/analysis/health", ada.token, nil)
	if out["obligations"].(object)["per_period"] != 0.0 || out["emergency"].(object)["months"] != nil || out["period"] == nil {
		t.Fatalf("ada = %v", out)
	}
}
