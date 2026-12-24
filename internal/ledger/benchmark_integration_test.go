//go:build integration

package ledger

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBenchmark(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	read := func(moment string) *benchmark {
		t.Helper()
		now, _ := time.Parse(time.RFC3339, moment)
		id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
		out, err := NewService(b.db, nil, prices).benchmarkAt(context.Background(), id, now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	house, fun := uuid.NewString(), uuid.NewString()
	b.do(201, "POST", "/accounts", b.token, with(card(house), object{"debt_type": "mortgage", "opening_balance": -90000000}))
	b.do(201, "POST", "/categories", b.token, object{"id": fun, "name": "Berkebun", "type": "expense", "bucket": "wants"})
	b.post(with(b.expense(5000000), object{"type": "income", "category_id": b.salary}))
	b.post(with(b.expense(900000), object{"fee": 2500}))
	b.post(with(b.expense(400000), object{"category_id": fun}))
	b.post(b.transfer(b.bri, house, 1500000, 100000))

	first := read(goalsNow)
	if first.Previous != nil || first.Breakdown[0].Previous != nil {
		t.Fatalf("nothing came before: %+v", first)
	}
	// The last second of November in Jakarta.
	b.post(with(b.expense(700000), object{"occurred_at": "2026-11-30T16:59:59Z"}))

	out := read(goalsNow)
	if out.Summary.Needs.Amount != 2502500 || *out.Summary.Needs.Percent != 50 || out.Benchmark.Needs.Amount != 2500000 {
		t.Fatalf("needs = %+v of %+v", out.Summary.Needs, out.Benchmark)
	}
	if out.Previous.Summary.Needs.Amount != 700000 || out.Previous.Period.End.Format(time.DateOnly) != "2026-11-30" ||
		out.Previous.Summary.Needs.Percent != nil {
		t.Fatalf("previous = %+v", out.Previous)
	}
	var kinds []string
	for _, p := range out.Breakdown {
		kinds = append(kinds, p.Kind)
	}
	if len(kinds) != 4 || kinds[0] != "debt" || *out.Breakdown[1].CategoryID != b.food || *out.Breakdown[1].Previous != 700000 ||
		*out.Breakdown[2].CategoryID != fun || out.Breakdown[2].Bucket != "wants" || out.Breakdown[3].Amount != 102500 {
		t.Fatalf("breakdown = %+v", out.Breakdown)
	}

	ada := open(b.env, "ada")
	answer := ada.do(200, "GET", "/analysis/benchmark", ada.token, nil)
	if len(rows(answer, "breakdown")) != 0 || answer["previous"] != nil ||
		answer["summary"].(object)["income"] != 0.0 || answer["benchmark"].(object)["needs"].(object)["percent"] != 50.0 {
		t.Fatalf("ada = %v", answer)
	}
	b.do(401, "GET", "/analysis/benchmark", "", nil)
}
