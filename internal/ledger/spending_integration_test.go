//go:build integration

package ledger

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSpending(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
	now, _ := time.Parse(time.RFC3339, goalsNow)
	read := func() []spending {
		t.Helper()
		out, err := NewService(b.db, nil, prices).spendingAt(context.Background(), id, now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	november := object{"occurred_at": "2026-11-30T16:59:59Z"} // the last second in Jakarta
	fun := uuid.NewString()
	b.do(201, "POST", "/categories", b.token, object{"id": fun, "name": "Berkebun", "type": "expense", "bucket": "wants"})
	for range 3 {
		b.post(with(b.expense(20000), object{"merchant": "Kopi Pagi"}))
	}
	b.post(with(b.expense(70000), object{"category_id": fun, "fee": 2500}))

	out := read()
	if len(out) != 1 || out[0].Total != 132500 || out[0].Previous != nil || out[0].Small.Limit != 50000 {
		t.Fatalf("only december = %+v", out)
	}
	if h := out[0].Small.Often; len(h) != 1 || h[0].Merchant != "Kopi Pagi" || h[0].Count != 3 || h[0].Amount != 60000 || h[0].CategoryID != b.food {
		t.Fatalf("often = %+v", h)
	}

	b.post(with(with(b.expense(9000000), november), object{"type": "income", "category_id": b.salary}))
	b.post(with(b.expense(80000), november))
	out = read()
	if len(out) != 2 || *out[0].Previous != 80000 || out[1].Total != 80000 || out[1].Previous != nil ||
		out[1].Small.Limit != 90000 || out[1].Period.End.Format(time.DateOnly) != "2026-11-30" {
		t.Fatalf("with november = %+v", out)
	}
	if p := out[0].Pieces[0]; *p.CategoryID != fun || p.Count != 1 || *p.Percent != 53 || *p.Previous != 0 {
		t.Fatalf("first piece = %+v", p)
	}

	ada := open(b.env, "ada")
	first := rows(ada.do(200, "GET", "/analysis/spending", ada.token, nil), "periods")
	if len(first) != 1 || first[0].(object)["total"] != 0.0 || len(first[0].(object)["pieces"].([]any)) != 0 {
		t.Fatalf("ada = %v", first)
	}
	b.do(401, "GET", "/analysis/spending", "", nil)
}
