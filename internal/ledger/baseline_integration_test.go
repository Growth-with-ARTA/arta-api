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

func (b *books) income(amount int, at string) object {
	return with(b.expense(amount), object{"type": "income", "category_id": b.salary, "occurred_at": at + "T03:00:00Z"})
}

func (b *books) spent(amount int, at string) object {
	return with(b.expense(amount), object{"occurred_at": at + "T03:00:00Z"})
}

func (b *books) userID(name string) string {
	return b.strings(`SELECT id FROM users WHERE email = $1`, name+"@example.com")[0]
}

func (b *books) planAt(moment string) *allocation {
	b.Helper()
	now, _ := time.Parse(time.RFC3339, moment)
	out, err := NewService(b.db, nil, prices).allocationAt(context.Background(), b.userID("budi"), now)
	if err != nil {
		b.Fatal(err)
	}
	return out
}

func TestSalaryCountsLater(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(b.income(4000000, "2026-11-02"))
	early := b.post(with(b.income(3000000, "2026-11-30"), object{"counts_on": "2026-12-01"}))
	if early["counts_on"] != "2026-12-01" {
		t.Fatalf("made = %v", early)
	}
	b.wantBalance(b.bri, 8000000)
	incomes := func(november, december int64) {
		t.Helper()
		nov, dec := b.at("budi", "2026-11-30T05:00:00Z"), b.at("budi", goalsNow)
		if nov.Summary.Income != november || dec.Summary.Income != december {
			t.Fatalf("income = %d and %d, want %d and %d", nov.Summary.Income, dec.Summary.Income, november, december)
		}
	}
	incomes(4000000, 3000000)

	// The chat can tell why the list has two of them in November.
	found, _ := b.look("budi", "search_transactions", `{"from":"2026-11-01","to":"2026-11-30","type":"income"}`)
	total := found["totals"].([]any)[0].(object)
	if total["amount"] != 7000000.0 || total["counted_later"] != 3000000.0 {
		t.Fatalf("totals = %v", total)
	}
	if _, raw := b.look("budi", "get_overview", `{"on":"2026-11-15"}`); !strings.Contains(raw, `"income":4000000`) {
		t.Fatalf("overview = %s", raw)
	}

	// Another start day keeps it in the period that holds the day it counts from.
	b.do(200, "PATCH", "/me", b.token, object{"period_start_day": 28})
	incomes(3000000, 3000000)
	b.do(200, "PATCH", "/me", b.token, object{"period_start_day": 1})

	// A new day asks again, and only an income can count later.
	early = b.patch(early["id"], object{"version": 1, "note": "gaji"})
	if early["counts_on"] != "2026-12-01" {
		t.Fatalf("a note changed it: %v", early)
	}
	early = b.patch(early["id"], object{"version": 2, "occurred_at": "2026-11-29T03:00:00Z"})
	if early["counts_on"] != nil {
		t.Fatalf("another day kept it: %v", early)
	}
	incomes(7000000, 0)
	early = b.patch(early["id"], object{"version": 3, "counts_on": "2026-12-30"})
	incomes(4000000, 3000000)
	b.patch(early["id"], object{"version": 4, "counts_on": ""})
	incomes(7000000, 0)
	for name, body := range map[string]object{
		"an expense":      with(b.spent(1, "2026-11-30"), object{"counts_on": "2026-12-01"}),
		"the same day":    with(b.income(1, "2026-11-30"), object{"counts_on": "2026-11-30"}),
		"over 31 days":    with(b.income(1, "2026-11-30"), object{"counts_on": "2027-01-01"}),
		"no date":         with(b.income(1, "2026-11-30"), object{"counts_on": "besok"}),
		"an earlier date": with(b.income(1, "2026-11-30"), object{"counts_on": "2026-11-01"}),
	} {
		if fields := fieldErrors(b.do(422, "POST", "/transactions", b.token, body)); fields["counts_on"] == nil {
			t.Errorf("%s: %v", name, fields)
		}
	}
}

func TestPlanBeforeAPeriodEnded(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	// Recording began on the 24th, so November says nothing about the needs.
	b.post(b.spent(200000, "2026-11-24"))
	b.post(b.income(4000000, "2026-11-25"))
	if out := b.planAt(goalsNow); out.Plan != nil || out.Periods != 1 {
		t.Fatalf("a plan out of a few days: %+v", out.Plan)
	}
	if fields := fieldErrors(b.do(422, "PATCH", "/me", b.token, object{"living_cost": -1})); fields["living_cost"] == nil {
		t.Fatalf("fields = %v", fields)
	}
	if me := b.do(200, "PATCH", "/me", b.token, object{"living_cost": 1000000}); me["living_cost"] != 1000000.0 {
		t.Fatalf("me = %v", me)
	}
	rule := with(b.internet("2026-12-28"), object{"amount": 300000, "unit": "month", "every": 1})
	b.do(201, "POST", "/recurring", b.token, rule)
	out := b.planAt(goalsNow)
	if n := out.Plan.Needs; n.Amount != 1300000 || n.Source != "living_cost" || n.Average != 0 || n.Periods != 0 {
		t.Fatalf("needs = %+v", n)
	}
	if i := out.Plan.Income; i.Amount != 4000000 || i.Basis != "average" || i.SalaryArrived {
		t.Fatalf("income = %+v", i)
	}
	if h := b.health(goalsNow); *h.Emergency.Average != 1300000 || h.Emergency.Source != "living_cost" {
		t.Fatalf("emergency = %+v", h.Emergency)
	}

	// An app of before this reads only these words, and no nulls.
	raw, _ := json.Marshal(out.Plan)
	var plan object
	_ = json.Unmarshal(raw, &plan)
	income, needs := plan["income"].(object), plan["needs"].(object)
	if income["basis"] != "average" || needs["basis"] != "recurring" || needs["average"] != 0.0 || needs["recurring"] != 300000.0 {
		t.Fatalf("plan = %s", raw)
	}

	b.do(200, "PATCH", "/me", b.token, object{"living_cost": 0})
	if out := b.planAt(goalsNow); out.Plan != nil {
		t.Fatalf("still a plan: %+v", out.Plan)
	}
}

func (b *books) health(moment string) *health {
	b.Helper()
	now, _ := time.Parse(time.RFC3339, moment)
	out, err := NewService(b.db, nil, prices).healthAt(context.Background(), b.userID("budi"), now)
	if err != nil {
		b.Fatal(err)
	}
	return out
}

// A salary that was added for the past says what the user earns, and a period
// without one before recording began says nothing.
func TestSalaryOfBefore(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(with(b.income(3000000, "2026-10-02"), object{"skip_balance": true}))
	b.post(b.spent(1000000, "2026-12-02"))
	b.do(200, "PATCH", "/me", b.token, object{"living_cost": 1000000})
	if i := b.planAt(goalsNow).Plan.Income; i.Amount != 3000000 || i.Basis != "average" {
		t.Fatalf("income = %+v", i)
	}
}

func TestBillAndWhatCanMoveNow(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.do(200, "PATCH", "/me", b.token, object{"living_cost": 1000000})
	// Only this debt: paying the card is not what this is about.
	b.do(200, "PATCH", "/accounts/"+b.card, b.token, object{"version": 1, "archived": true})
	later := uuid.NewString()
	b.do(201, "POST", "/accounts", b.token, with(card(later), object{"name": "Paylater Contoh", "debt_type": "paylater", "opening_balance": -700000}))
	if _, err := b.db.Exec(`UPDATE accounts SET opening_date = '2020-01-01'`); err != nil {
		t.Fatal(err)
	}
	b.post(b.income(4000000, "2026-12-02"))
	// 4 million, of which 1 is needs: 1.2 for wants and 1.8 to save.
	check := func(name string, available, suggested int64) {
		t.Helper()
		plan := b.planAt(goalsNow).Plan
		first := plan.Rows[0]
		if first.AccountID == nil || *first.AccountID != later || first.Reason != "smallest_debt" || first.Needed != 700000 || !first.Bill {
			t.Fatalf("%s: first row = %+v", name, first)
		}
		if plan.Savings.Amount != 1800000 || plan.Now.Available != available || plan.Now.Suggested != suggested {
			t.Fatalf("%s: save %d, now %+v", name, plan.Savings.Amount, plan.Now)
		}
	}
	// 5 million in the wallet, and 1 of it is for the needs.
	check("at first", 4000000, 1800000)
	b.post(with(b.expense(100000), object{"account_id": later, "occurred_at": "2026-12-05T03:00:00Z"}))
	check("a purchase is on the next bill", 4100000, 1800000)
	b.post(with(b.transfer(b.bri, later, 700000, 0), object{"occurred_at": "2026-12-06T03:00:00Z"}))
	check("the bill was paid", 3400000, 1100000)
	if paid := b.planAt(goalsNow).Plan.Rows[0].Paid; paid != 700000 {
		t.Fatalf("paid = %d", paid)
	}

	// No more than what is there.
	b.post(with(b.spent(3200000, "2026-12-07"), object{"category_id": b.category("wants")}))
	check("most of it was spent", 200000, 200000)

	// A salary for January is not there to divide in December.
	b.post(with(b.income(4000000, "2026-12-19"), object{"counts_on": "2027-01-01"}))
	check("the next salary came", 200000, 200000)

	// The chat has the same rows, and stops asking for a bill that was paid.
	now := time.Now()
	today := now.UTC().Format(time.RFC3339)
	b.post(with(b.income(4000000, "2026-12-02"), object{"occurred_at": today}))
	s := NewService(b.db, nil, prices)
	if p, err := s.allocationAt(context.Background(), b.userID("budi"), now); err != nil || p.Plan == nil {
		t.Fatalf("plan now = %+v, %v", p, err)
	}
	out, _ := b.look("budi", "get_decision_plan", `{}`)
	alone, _ := b.look("budi", "get_allocation_plan", `{}`)
	a, _ := json.Marshal(out["plan_this_period"])
	c, _ := json.Marshal(alone)
	if string(a) != string(c) || !strings.Contains(string(a), `"bill_due":true`) {
		t.Fatalf("decision = %s\nplan = %s", a, c)
	}
	// 800,000 was owed, and 700,000 of it was paid in December.
	b.post(with(b.transfer(b.bri, later, 100000, 0), object{"occurred_at": today}))
	if _, raw := b.look("budi", "get_allocation_plan", `{}`); strings.Contains(raw, "bill_due") || !strings.Contains(raw, `"already_paid":100000`) {
		t.Fatalf("plan after paying = %s", raw)
	}
}

func (b *books) category(bucket string) string {
	return b.strings(`SELECT c.id FROM categories c JOIN users u ON u.id = c.user_id
		WHERE u.email = 'budi@example.com' AND c.type = 'expense' AND c.bucket = $1 LIMIT 1`, bucket)[0]
}

func TestFactsOfAPartOfAMonth(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	b.post(b.income(4000000, "2026-11-24"))
	b.post(b.spent(200000, "2026-11-25"))
	b.post(b.income(4000000, "2026-12-02"))
	b.post(b.spent(900000, "2026-12-03"))
	read := func(month time.Month) string {
		t.Helper()
		p := period.Month.Around(time.Date(2026, month, 15, 0, 0, 0, 0, time.UTC), 1)
		facts, err := NewService(b.db, nil, prices).FactsOf(context.Background(), b.userID("budi"), period.Month, p)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(facts)
		return string(raw)
	}
	if nov := read(11); strings.Contains(nov, "elum dialokasikan") || strings.Contains(nov, "% dari pemasukan") || !strings.Contains(nov, "baru dimulai 24 Nov") {
		t.Errorf("november = %s", nov)
	}
	if dec := read(12); strings.Contains(dec, "naik") || !strings.Contains(dec, "elum dialokasikan") || !strings.Contains(dec, "baru dimulai 24 Nov") {
		t.Errorf("december = %s", dec)
	}

	// What the chat reads about a period keeps to the same.
	records, err := NewService(b.db, nil, prices).Records(context.Background(), b.userID("budi"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, r := range records {
		switch {
		case strings.HasPrefix(r.Text, "Periode 1 Nov"):
			seen++
			if strings.Contains(r.Text, "elum dialokasikan") || strings.Contains(r.Text, "% dari pemasukan") {
				t.Errorf("november = %s", r.Text)
			}
		case strings.HasPrefix(r.Text, "Periode 1 Des"):
			seen++
			if strings.Contains(r.Text, "naik") || !strings.Contains(r.Text, "elum dialokasikan") {
				t.Errorf("december = %s", r.Text)
			}
		}
	}
	if seen == 0 {
		t.Errorf("no periods in %+v", records)
	}
}
