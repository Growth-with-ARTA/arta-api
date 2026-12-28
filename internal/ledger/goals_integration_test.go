//go:build integration

package ledger

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (b *books) goal(changes object) object {
	return with(object{"id": uuid.NewString(), "name": "Laptop kerja", "target_amount": 3000000}, changes)
}

func (b *books) entry(goal any, amount int, transaction any) object {
	return object{"id": uuid.NewString(), "goal_id": goal, "amount": amount, "transaction_id": transaction,
		"occurred_on": "2026-12-20"}
}

const goalsNow = "2026-12-20T03:00:00Z"

func (b *books) progress(id any) goalFigures {
	b.Helper()
	for _, g := range b.at("budi", goalsNow).Goals {
		if g.GoalID == id {
			return g
		}
	}
	b.Fatalf("no figures for %v", id)
	return goalFigures{}
}

func TestGoalProgress(t *testing.T) {
	b := open(setup(t), "budi")
	laptop := b.do(201, "POST", "/goals", b.token, b.goal(object{"deadline": "2027-02-10"}))
	if laptop["kind"] != "general" || laptop["priority"] != 2.0 || laptop["status"] != "active" || laptop["sort_order"] != nil {
		t.Fatalf("made = %v", laptop)
	}
	if laptop["purpose"] != "" || laptop["current"] != "" {
		t.Fatalf("nothing was said = %v", laptop)
	}
	// December, January and February.
	if g := b.progress(laptop["id"]); g.Saved != 0 || *g.PeriodsLeft != 3 || *g.PerPeriod != 1000000 {
		t.Fatalf("new = %+v", g)
	}

	// Put aside without moving, and by moving money.
	b.do(201, "POST", "/goal-entries", b.token, b.entry(laptop["id"], 200000, nil))
	move := b.post(b.transfer(b.bri, b.gopay, 300000, 0))
	made := b.do(201, "POST", "/goal-entries", b.token, b.entry(laptop["id"], 300000, move["id"]))
	cursor := b.sync(b.token, "0")["cursor"].(string)
	if g := b.progress(laptop["id"]); g.Saved != 500000 || *g.Percent != 16 || *g.PerPeriod != 833334 {
		t.Fatalf("half a million = %+v", g)
	}

	// The entry follows its transaction: another amount, gone, and back again.
	b.patch(move["id"], object{"version": 1, "amount": 100000})
	if g := b.progress(laptop["id"]); g.Saved != 300000 {
		t.Fatalf("followed = %+v", g)
	}
	entries := rows(b.sync(b.token, cursor), "goal_entries")
	if len(entries) != 1 || entries[0].(object)["amount"] != 100000.0 || entries[0].(object)["version"] != 1.0 {
		t.Fatalf("entries = %v", entries)
	}
	b.patch(move["id"], object{"version": 2, "deleted": true})
	if g := b.progress(laptop["id"]); g.Saved != 200000 {
		t.Fatalf("without the transfer = %+v", g)
	}
	b.patch(move["id"], object{"version": 3, "deleted": false})

	// Spending from it takes it down again.
	spent := b.post(b.expense(50000))
	b.do(201, "POST", "/goal-entries", b.token, b.entry(laptop["id"], -50000, spent["id"]))
	if g := b.progress(laptop["id"]); g.Saved != 250000 {
		t.Fatalf("spent = %+v", g)
	}
	b.patch(spent["id"], object{"version": 1, "amount": 60000})
	if g := b.progress(laptop["id"]); g.Saved != 240000 {
		t.Fatalf("spent more = %+v", g)
	}
	b.do(200, "PATCH", "/goal-entries/"+made["id"].(string), b.token, object{"version": 1, "deleted": true})
	if g := b.progress(laptop["id"]); g.Saved != 140000 {
		t.Fatalf("entry deleted = %+v", g)
	}

	path := "/goals/" + laptop["id"].(string)
	b.do(200, "PATCH", path, b.token, object{"version": 1, "deadline": ""})
	if g := b.progress(laptop["id"]); g.PeriodsLeft != nil || g.PerPeriod != nil {
		t.Fatalf("no deadline = %+v", g)
	}
	b.do(200, "PATCH", path, b.token, object{"version": 2, "deadline": "2026-12-19"})
	if g := b.progress(laptop["id"]); *g.PeriodsLeft != 0 || g.PerPeriod != nil {
		t.Fatalf("passed = %+v", g)
	}
	b.do(200, "PATCH", path, b.token, object{"version": 3, "status": "archived"})
	if n := len(b.at("budi", goalsNow).Goals); n != 0 {
		t.Fatalf("%d goals after archiving", n)
	}
}

func TestGoalRules(t *testing.T) {
	b := open(setup(t), "budi")
	other := open(b.env, "ada")
	mine := b.do(201, "POST", "/goals", b.token, b.goal(nil))["id"]
	theirs := other.do(201, "POST", "/goals", other.token, b.goal(nil))["id"]
	fund := b.do(201, "POST", "/goals", b.token, object{"id": uuid.NewString(), "name": "Dana darurat", "kind": "emergency"})
	if fund["priority"] != 1.0 || fund["target_amount"] != nil {
		t.Fatalf("fund = %v", fund)
	}
	for _, tt := range []struct {
		field, path string
		body        object
	}{
		{"name", "/goals", b.goal(object{"name": " "})},
		{"target_amount", "/goals", b.goal(object{"target_amount": 0})},
		{"target_amount", "/goals", b.goal(object{"target_amount": -1})},
		{"target_amount", "/goals", b.goal(object{"kind": "emergency"})},
		{"kind", "/goals", b.goal(object{"kind": "liburan"})},
		{"kind", "/goals", b.goal(object{"kind": "emergency", "target_amount": nil})}, // a second one
		{"deadline", "/goals", b.goal(object{"deadline": "besok"})},
		{"purpose", "/goals", b.goal(object{"purpose": strings.Repeat("a", 201)})},
		{"current", "/goals", b.goal(object{"current": "\x00"})},
		{"priority", "/goals", b.goal(object{"priority": 4})},
		{"priority", "/goals", b.goal(object{"kind": "emergency", "target_amount": nil, "priority": 2})},
		{"status", "/goals", b.goal(object{"status": "hilang"})},
		{"goal_id", "/goal-entries", b.entry(theirs, 5, nil)},
		{"goal_id", "/goal-entries", b.entry("x", 5, nil)},
		{"goal_id", "/goal-entries", b.entry(fund["id"], 5, nil)},
		{"amount", "/goal-entries", b.entry(mine, 0, nil)},
		{"transaction_id", "/goal-entries", b.entry(mine, 5, uuid.NewString())},
		{"transaction_id", "/goal-entries", b.entry(mine, 5, other.post(other.expense(5))["id"])},
		{"amount", "/goal-entries", b.entry(mine, 6, b.post(b.expense(5))["id"])},
		{"occurred_on", "/goal-entries", with(b.entry(mine, 5, nil), object{"occurred_on": "2199-01-01"})},
	} {
		if fields := fieldErrors(b.do(422, "POST", tt.path, b.token, tt.body)); fields[tt.field] == nil || len(fields) != 1 {
			t.Errorf("%s %v: %v", tt.path, tt.body, fields)
		}
	}
	// One transaction counts once.
	lunch := b.post(b.expense(5))["id"]
	b.do(201, "POST", "/goal-entries", b.token, b.entry(mine, -5, lunch))
	b.do(422, "POST", "/goal-entries", b.token, b.entry(mine, -5, lunch))
	b.do(422, "PATCH", "/goals/"+mine.(string), b.token, object{"version": 1, "kind": "education"})
}

func TestGoalOrder(t *testing.T) {
	b := open(setup(t), "budi")
	other := open(b.env, "ada")
	add := func(name string, changes object) string {
		return b.do(201, "POST", "/goals", b.token, b.goal(with(object{"name": name}, changes)))["id"].(string)
	}
	late, wish := add("tanpa tenggat", nil), add("keinginan", object{"priority": 3})
	soon, safe := add("tenggat", object{"deadline": "2027-01-01"}), add("aman", object{"priority": 1})
	want := func(ids ...string) {
		t.Helper()
		got := b.at("budi", goalsNow).Goals
		for i, id := range ids {
			if got[i].GoalID != id {
				t.Fatalf("place %d: %+v", i, got)
			}
		}
	}
	want(safe, soon, late, wish)
	b.do(204, "PUT", "/goals/order", b.token, object{"ids": []string{late}})
	want(safe, late, soon, wish)
	b.do(204, "PUT", "/goals/order", b.token, object{"ids": []string{wish, soon, late}})
	want(safe, soon, late, wish) // the priority goes first
	theirs := other.do(201, "POST", "/goals", other.token, b.goal(nil))["id"]
	for _, ids := range [][]any{{theirs}, {soon, soon}, {"x"}} {
		b.do(422, "PUT", "/goals/order", b.token, object{"ids": ids})
	}
	want(safe, soon, late, wish)
}

func TestEmergencyFund(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	for role, balance := range map[string]int{"emergency": 9000000, "buffer": 4000000} {
		b.do(201, "POST", "/accounts", b.token, with(bank(uuid.NewString()), object{"role": role, "opening_balance": balance}))
	}
	if b.at("budi", goalsNow).Emergency != nil {
		t.Fatal("figures without the goal")
	}
	id := b.do(201, "POST", "/goals", b.token, object{"id": uuid.NewString(), "name": "Dana darurat", "kind": "emergency"})["id"]
	if g := b.progress(id); g.Saved != 3000000 || g.Target != nil || g.Percent != nil {
		t.Fatalf("before a period ended = %+v", g)
	}
	// October and November ended; this period does not count.
	b.post(with(b.expense(1000000), object{"occurred_at": "2026-10-20T03:00:00Z"}))
	b.post(with(b.expense(2000000), object{"occurred_at": "2026-11-20T03:00:00Z"}))
	b.post(with(b.expense(8000000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-11-20T03:00:00Z"}))
	b.post(b.expense(7777777))
	want := func(multiplier int, average, target int64) {
		t.Helper()
		out := b.at("budi", goalsNow)
		if out.Emergency.Multiplier != multiplier || *out.Emergency.Average != average || out.Emergency.Periods != 2 ||
			*b.progress(id).Target != target {
			t.Fatalf("figures = %+v, target %d", out.Emergency, *b.progress(id).Target)
		}
	}
	want(3, 1500000, 4500000)
	// One thing from before that does not make September a period of its own.
	b.post(with(b.expense(1000), object{"occurred_at": "2026-09-20T03:00:00Z", "skip_balance": true}))
	want(3, 1500000, 4500000)
	me := func(changes object) object { t.Helper(); return b.do(200, "PATCH", "/me", b.token, changes) }
	me(object{"supports_others": true})
	want(4, 1500000, 6000000)
	me(object{"supports_others": false, "employment": "freelance"})
	want(6, 1500000, 9000000)
	me(object{"employment": ""})
	want(3, 1500000, 4500000)
	me(object{"marital_status": "married", "has_children": false})
	want(4, 1500000, 6000000)
	me(object{"has_children": true, "plans_children": false})
	want(6, 1500000, 9000000)
	if out := me(object{"emergency_multiplier": 5, "emergency_basis": "income"}); out["emergency_multiplier"] != 5.0 ||
		out["marital_status"] != "married" {
		t.Fatalf("me = %v", out)
	}
	want(5, 4000000, 20000000)
	if out := me(object{"emergency_multiplier": 0}); out["emergency_multiplier"] != nil {
		t.Fatalf("me = %v", out)
	}
	want(6, 4000000, 24000000)
	for _, bad := range []object{{"marital_status": "x"}, {"emergency_basis": "x"}, {"emergency_multiplier": 7}, {"emergency_multiplier": 2}} {
		b.do(422, "PATCH", "/me", b.token, bad)
	}
}
