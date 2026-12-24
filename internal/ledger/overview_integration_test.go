//go:build integration

package ledger

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"arta-api/internal/analysis"
)

// at asks for the overview as it is at the given moment.
func (b *books) at(name, moment string) *overview {
	b.Helper()
	now, err := time.Parse(time.RFC3339, moment)
	if err != nil {
		b.Fatal(err)
	}
	var id string
	if err := b.db.QueryRow(`SELECT id FROM users WHERE email = $1`, name+"@example.com").Scan(&id); err != nil {
		b.Fatal(err)
	}
	out, err := NewService(b.db, slog.New(slog.NewTextHandler(io.Discard, nil)), prices).overviewAt(context.Background(), id, now)
	if err != nil {
		b.Fatal(err)
	}
	return out
}

func TestOverview(t *testing.T) {
	e := setup(t)
	b := open(e, "budi")
	open(e, "ada") // her wallets must not show up anywhere
	if _, err := b.db.Exec(`UPDATE users SET period_start_day = 10`); err != nil {
		t.Fatal(err)
	}
	const now = "2026-12-20T03:00:00Z"

	empty := b.at("budi", now)
	if empty.TotalMoney != 1000000 || empty.TotalDebt != 250000 || empty.Net != 750000 ||
		empty.Summary.Income != 0 || empty.Summary.Needs.Percent != nil {
		t.Fatalf("empty = %+v", empty)
	}

	savings, extra := uuid.NewString(), uuid.NewString()
	b.do(201, "POST", "/accounts", b.token, with(bank(savings), object{"role": "buffer", "opening_balance": 0, "opening_date": "2026-12-15"}))
	b.do(201, "POST", "/accounts", b.token, with(bank(extra), object{"opening_balance": 70000}))
	b.post(with(b.expense(4000000), object{"type": "income", "category_id": b.salary}))
	b.post(with(b.expense(100000), object{"fee": 2500}))
	b.post(b.transfer(b.bri, savings, 1000000, 0))
	b.post(b.transfer(b.bri, b.card, 50000, 0))
	gone := b.post(b.expense(999))
	b.patch(gone["id"], object{"version": 1, "deleted": true})
	// The last second of one period and the first of the next, in Jakarta.
	b.post(with(b.expense(1), object{"occurred_at": "2026-12-09T16:59:59Z"}))
	b.post(with(b.expense(10), object{"occurred_at": "2026-12-09T17:00:00Z"}))

	// An archived wallet leaves the totals, and what it paid stays.
	b.post(with(b.expense(5000), object{"account_id": extra}))
	b.do(200, "PATCH", "/accounts/"+extra, b.token, object{"version": 1, "archived": true})

	out := b.at("budi", now)
	if start := out.Period.Start.Format(time.DateOnly); start != "2026-12-10" {
		t.Fatalf("period starts %s", start)
	}
	parts := func(s analysis.Summary) [5]int64 {
		return [5]int64{s.Income, s.Needs.Amount, s.Wants.Amount, s.Savings.Amount, s.Unallocated.Amount}
	}
	if got, want := parts(out.Summary), [5]int64{4000000, 107510, 0, 1050000, 2842490}; got != want {
		t.Fatalf("summary = %v, want %v", got, want)
	}
	if p := out.Summary.Savings.Percent; p == nil || *p != 26 {
		t.Fatalf("savings percent = %v", p)
	}
	if out.TotalMoney != 1000000+4000000-102500-50000-11 || out.TotalDebt != 200000 || out.Net != out.TotalMoney-200000 {
		t.Fatalf("totals = %+v", out)
	}
	if got := parts(b.at("budi", "2026-12-09T16:59:59Z").Summary); got != [5]int64{0, 1, 0, 0, -1} {
		t.Fatalf("the period before = %v", got)
	}

	// The two daily wallets were last known before the 10th; the savings were
	// opened after it, and a debt or an archived wallet is not asked about.
	if len(out.Attention) != 2 || out.Attention[0].AccountID != b.bri || out.Attention[1].AccountID != b.gopay {
		t.Fatalf("attention = %+v", out.Attention)
	}
	recorded := b.balance(b.bri)
	b.do(201, "POST", "/accounts/"+b.bri+"/reconcile", b.token,
		object{"id": uuid.NewString(), "actual_balance": recorded - 20000, "recorded_balance": recorded})
	// Reconciling happens on the real clock.
	if _, err := b.db.Exec(`UPDATE transactions SET occurred_at = $1 WHERE type = 'adjustment'`, now); err != nil {
		t.Fatal(err)
	}
	after := b.at("budi", now)
	if len(after.Attention) != 1 || after.Unrecorded != (analysis.Unrecorded{Out: 20000}) ||
		parts(after.Summary) != parts(out.Summary) || after.TotalMoney != out.TotalMoney-20000 {
		t.Fatalf("after = %+v", after)
	}

	if ada := b.at("ada", now); ada.TotalMoney != 1000000 || ada.Summary.Income != 0 {
		t.Fatalf("ada = %+v", ada)
	}
	answer := b.do(200, "GET", "/overview", b.token, nil)
	if answer["net"] != float64(after.Net) || answer["period"].(object)["start"] == nil {
		t.Fatalf("answer = %v", answer)
	}
	b.do(401, "GET", "/overview", "", nil)
	// Lists, never null: the app reads them.
	if answer["market"].(object)["usd"] != 18433.0 {
		t.Fatalf("market = %v", answer["market"])
	}
	if len(rows(answer, "budgets")) != 0 || len(rows(answer, "goals")) != 0 || answer["emergency"] != nil {
		t.Fatalf("plan = %v", answer)
	}
}
