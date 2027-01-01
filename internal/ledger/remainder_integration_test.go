//go:build integration

package ledger

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"arta-api/internal/period"
)

func (b *books) leftAt(moment, arguments string) remainder {
	b.Helper()
	now, _ := time.Parse(time.RFC3339, moment)
	raw, err := NewService(b.db, nil, prices).moneyLeftAt(context.Background(), b.userID("budi"), arguments, func(int64) bool { return true }, now)
	if err != nil {
		b.Fatal(err)
	}
	// The period is written as dates, which only the rest of it reads back.
	var out struct {
		remainder
		Period map[string]string `json:"period"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || strings.Contains(raw, `"error"`) {
		b.Fatalf("%s: %v", raw, err)
	}
	out.remainder.Period.Start, _ = time.Parse(time.DateOnly, out.Period["start"])
	return out.remainder
}

// What is left without anything that the user says is the free money of the
// plan, less the bills that it lists.
func TestMoneyLeftIsThatOfThePlan(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(b.spent(1200000, "2026-11-10"))
	b.post(b.income(4000000, "2026-12-01"))
	b.post(b.spent(300000, "2026-12-10"))
	b.do(200, "PATCH", "/me", b.token, object{"living_cost": 1500000})
	check := func(name string, bill int64) {
		t.Helper()
		plan, out := b.planAt(goalsNow), b.leftAt(goalsNow, `{}`)
		if out.Left != plan.Plan.Now.Available-bill || out.Short != 0 || out.Left == 0 {
			t.Errorf("%s: left %d, plan %+v, bill %d\n%+v", name, out.Left, plan.Plan.Now, bill, out.Minus)
		}
	}
	check("a card with a bill", 250000)

	// Paying it takes the money and the bill away together.
	before := b.leftAt(goalsNow, `{}`).Left
	b.post(with(b.transfer(b.bri, b.card, 250000, 0), object{"occurred_at": "2026-12-15T03:00:00Z"}))
	check("paid", 0)
	if after := b.leftAt(goalsNow, `{}`); after.Left != before {
		t.Errorf("paying the bill changed %d into %+v", before, after)
	}
	// So does a recurring need, before and after it is confirmed.
	rule := b.do(201, "POST", "/recurring", b.token, with(b.internet("2026-12-20"), object{"amount": 100000, "unit": "month", "every": 1}))
	before = b.leftAt(goalsNow, `{}`).Left
	check("a recurring need", 0)
	b.do(201, "POST", "/recurring/"+rule["id"].(string)+"/confirm", b.token, object{"id": uuid.NewString(), "due": "2026-12-20"})
	if after := b.leftAt(goalsNow, `{}`); after.Left != before {
		t.Errorf("confirming changed %d into %+v", before, after)
	}
	if out := b.leftAt(goalsNow, `{"costs":[{"name":"internet rumah","amount":100000,"per":"month"}]}`); out.Left != before || len(out.Recorded) != 1 {
		t.Errorf("paid already, and subtracted again: %+v", out)
	}
}

// A subscription and a gift are needs, but not what the living cost is for. Food
// is, and so is not a bill that comes back.
func TestLivingCostIsForFood(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(b.income(4000000, "2026-12-01"))
	b.do(200, "PATCH", "/me", b.token, object{"living_cost": 800000})
	left := func(lower int64, what string) {
		t.Helper()
		plan, out := b.planAt(goalsNow), b.leftAt(goalsNow, `{}`)
		if want := 5000000 - 250000 - 800000 - lower; out.Left != want || plan.Plan.Now.Available != want+250000 {
			t.Errorf("%s: left %d, available %d, want %d\n%+v", what, out.Left, plan.Plan.Now.Available, want, out.Minus)
		}
	}
	left(0, "nothing yet")
	named := func(name string) string {
		return b.strings(`SELECT c.id FROM categories c JOIN users u ON u.id = c.user_id WHERE u.email = 'budi@example.com' AND c.name = $1`, name)[0]
	}
	b.post(with(b.spent(40000, "2026-12-10"), object{"category_id": named("Tagihan dan Langganan")}))
	b.post(with(b.spent(25000, "2026-12-10"), object{"category_id": named("Sedekah dan Donasi")}))
	left(65000, "a subscription and a gift")
	b.post(b.spent(90000, "2026-12-11"))
	left(65000, "food")
	b.post(with(b.spent(30000, "2026-12-11"), object{"category_id": named("Transportasi")}))
	left(65000, "transport")
	rule := b.do(201, "POST", "/recurring", b.token, with(b.internet("2026-12-20"), object{"amount": 100000, "unit": "month", "every": 1}))
	before := b.leftAt(goalsNow, `{}`).Left
	b.do(201, "POST", "/recurring/"+rule["id"].(string)+"/confirm", b.token, object{"id": uuid.NewString(), "due": "2026-12-20"})
	if after := b.leftAt(goalsNow, `{}`); before != 5000000-250000-800000-65000-100000 || after.Left != before {
		t.Errorf("a bill: %d, then %+v", before, after)
	}
}

// A salary that arrives in the last days counts for the period that is asked about.
func TestMoneyLeftOfTheNextPeriod(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(with(b.income(3000000, "2026-12-30"), object{"counts_on": "2027-01-01"}))
	const moment = "2026-12-31T03:00:00Z"
	now, next := b.leftAt(moment, `{}`), b.leftAt(moment, `{"period":"next"}`)
	if now.Money != 4000000 || now.Left != 750000 || next.Left != 3750000 || next.Period.Start.Format(time.DateOnly) != "2027-01-01" || next.Missing == "" {
		t.Errorf("now %+v\nnext %+v", now, next)
	}
}

func TestRecurringForTheModel(t *testing.T) {
	b := open(setup(t), "budi")
	due, _ := time.Parse(time.DateOnly, b.day(0))
	b.do(201, "POST", "/recurring", b.token, with(b.internet(b.day(0)), object{"unit": "month", "every": 1}))
	out, raw := b.look("budi", "get_recurring", `{}`)
	item := out["recurring"].([]any)[0].(object)
	if item["name"] != "Internet rumah" || item["amount"] != 350000.0 || item["day"] != period.Weekday(due) || item["due_today"] != true ||
		item["overdue"] != nil || out["remaining"].(object)["expense"] != 350000.0 || strings.Contains(raw, b.bri) {
		t.Errorf("recurring = %s", raw)
	}
	b.post(b.expense(18000))
	if _, raw := b.look("budi", "search_transactions", `{}`); !strings.Contains(raw, `"day":"`) {
		t.Errorf("no day in %s", raw)
	}
}
