//go:build integration

package ledger

import (
	"context"
	"strings"
	"testing"
	"time"

	"arta-api/internal/period"
)

// Something older that was added later does not hide that the week before was
// only recorded from halfway.
func TestFactsBegunHalfway(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(with(b.expense(5000), object{"occurred_at": "2026-11-14T03:00:00Z"}))
	b.post(with(b.expense(90000), object{"occurred_at": "2026-11-18T03:00:00Z"}))
	b.post(with(b.expense(1000), object{"occurred_at": "2026-09-01T03:00:00Z", "skip_balance": true}))
	id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
	read := func(day int) string {
		t.Helper()
		week := period.Week.Around(time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC), 1)
		facts, err := NewService(b.db, nil, prices).FactsOf(context.Background(), id, period.Week, week)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(facts.Limits, "\n")
	}
	if limits := read(18); !strings.Contains(limits, "baru dimulai 14 Nov") {
		t.Errorf("limits = %s", limits)
	}
}
