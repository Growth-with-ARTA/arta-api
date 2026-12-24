//go:build integration

package ledger

import (
	"testing"

	"github.com/google/uuid"
)

func (b *books) budget(category any, amount int) object {
	return object{"id": uuid.NewString(), "category_id": category, "amount": amount}
}

func TestBudgets(t *testing.T) {
	b := open(setup(t), "budi")
	other := open(b.env, "ada")
	const now = "2026-12-20T03:00:00Z"
	food := b.do(201, "POST", "/budgets", b.token, b.budget(b.food, 100000))
	total := b.do(201, "POST", "/budgets", b.token, b.budget(nil, 1000000))
	if food["category_id"] != b.food || total["category_id"] != nil || total["version"] != 1.0 {
		t.Fatalf("made = %v %v", food, total)
	}
	for _, tt := range []struct {
		field string
		body  object
	}{
		{"amount", b.budget(nil, 0)}, {"amount", b.budget(nil, 1_000_000_000_000_000)},
		{"category_id", b.budget("makan", 5)}, {"category_id", b.budget(b.salary, 5)},
		{"category_id", b.budget(other.food, 5)},
		{"category_id", b.budget(b.food, 5)}, {"category_id", b.budget(nil, 5)}, // there is one already
	} {
		if fields := fieldErrors(b.do(422, "POST", "/budgets", b.token, tt.body)); fields[tt.field] == nil || len(fields) != 1 {
			t.Errorf("%v: %v", tt.body, fields)
		}
	}

	// The fee belongs to the total only; the month before to neither.
	b.post(with(b.expense(80000), object{"fee": 2500}))
	b.post(with(b.expense(7), object{"type": "income", "category_id": b.salary}))
	b.openedLongAgo()
	b.post(with(b.expense(999), object{"occurred_at": "2026-11-30T16:59:59Z"}))
	want := func(spentFood int64, statusFood string, spentTotal int64, attention int) {
		t.Helper()
		out := b.at("budi", now)
		if len(out.Budgets) != 2 || out.Budgets[0].BudgetID != total["id"] || out.Budgets[0].Spent != spentTotal ||
			out.Budgets[1].Spent != spentFood || out.Budgets[0].Left != 1000000-spentTotal || out.Budgets[1].Status != statusFood {
			t.Fatalf("budgets = %+v", out.Budgets)
		}
		n := 0
		for _, a := range out.Attention {
			if a.Type == "budget" && a.BudgetID == food["id"] {
				n++
			}
		}
		if n != attention {
			t.Fatalf("attention = %+v", out.Attention)
		}
	}
	want(80000, "near", 82500, 0)
	b.post(b.expense(20001))
	want(100001, "over", 102501, 1)

	path := "/budgets/" + food["id"].(string)
	b.do(200, "PATCH", path, b.token, object{"version": 1, "amount": 500000})
	want(100001, "safe", 102501, 0)
	b.do(422, "PATCH", path, b.token, object{"version": 2, "category_id": ""})
	b.do(409, "PATCH", path, b.token, object{"version": 1, "amount": 1})

	// Deleting makes room for another one, and then it cannot come back.
	b.do(200, "PATCH", path, b.token, object{"version": 2, "deleted": true})
	again := b.do(201, "POST", "/budgets", b.token, b.budget(b.food, 5))
	b.do(422, "PATCH", path, b.token, object{"version": 3, "deleted": false})
	b.do(200, "PATCH", "/budgets/"+again["id"].(string), b.token, object{"version": 1, "deleted": true})
	b.do(200, "PATCH", path, b.token, object{"version": 3, "deleted": false})

	items := rows(b.do(200, "GET", "/budgets", b.token, nil), "items")
	if len(items) != 2 || items[1].(object)["status"] == nil || items[1].(object)["amount"] != 500000.0 {
		t.Fatalf("items = %v", items)
	}
	if n := len(rows(b.sync(b.token, "0"), "budgets")); n != 3 {
		t.Fatalf("%d budgets in /sync", n)
	}
	if len(other.at("ada", now).Budgets) != 0 {
		t.Fatal("ada sees a budget")
	}
}
