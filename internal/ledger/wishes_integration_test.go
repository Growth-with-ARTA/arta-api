//go:build integration

package ledger

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (b *books) wish(changes object) object {
	return with(object{"id": uuid.NewString(), "name": "Sepeda lipat baru", "price": 4000000, "current": "Sepeda lama, rem aus",
		"repair_cost": 250000, "reason": "Dipakai ke kantor tiap hari", "wait_until": "2026-12-21"}, changes)
}

func TestWishes(t *testing.T) {
	b := open(setup(t), "budi")
	const before, on = "2026-12-20T03:00:00Z", "2026-12-21T03:00:00Z"
	b.openedLongAgo()
	if out := b.at("budi", before).Wishes; out.LongWaitFrom != nil || len(out.Waiting) != 0 || out.CancelledTotal != 0 {
		t.Fatalf("without anything = %+v", out)
	}
	b.post(with(b.expense(8000000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-11-20T03:00:00Z"}))
	b.post(with(b.expense(2000000), object{"occurred_at": "2026-11-20T03:00:00Z"}))

	id := b.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
	day, _ := time.Parse(time.RFC3339, on)
	plan := func() any {
		t.Helper()
		out, err := NewService(b.db, nil, prices).allocationAt(context.Background(), id, day)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	planned, money := plan(), b.at("budi", on).TotalMoney

	made := b.do(201, "POST", "/wishes", b.token, b.wish(nil))
	if made["status"] != "waiting" || made["repair_cost"] != 250000.0 || made["wait_until"] != "2026-12-21" || made["deleted"] != false {
		t.Fatalf("made = %v", made)
	}
	bare := b.do(201, "POST", "/wishes", b.token, object{"id": uuid.NewString(), "name": "Topi", "price": 90000, "wait_until": "2026-12-28"})
	if bare["repair_cost"] != nil || bare["current"] != "" {
		t.Fatalf("bare = %v", bare)
	}
	due := func(moment string) (n int) {
		for _, a := range b.at("budi", moment).Attention {
			if a.Type == "wish" && a.WishID == made["id"] {
				n++
			}
		}
		return n
	}
	if due(before) != 0 || due(on) != 1 {
		t.Fatalf("due = %d, %d", due(before), due(on))
	}
	out := b.at("budi", on).Wishes
	if *out.LongWaitFrom != 800000 || len(out.Waiting) != 2 || out.Waiting[0].WishID != made["id"] || *out.Waiting[0].Percent != 50 || *out.Waiting[1].Percent != 1 {
		t.Fatalf("figures = %+v", out)
	}

	path := "/wishes/" + made["id"].(string)
	b.do(200, "PATCH", path, b.token, object{"version": 1, "wait_until": "2026-12-28", "repair_cost": 0})
	if due(on) != 0 {
		t.Fatal("still due after waiting longer")
	}
	b.do(409, "PATCH", path, b.token, object{"version": 1, "status": "bought"})
	b.do(200, "PATCH", path, b.token, object{"version": 2, "status": "cancelled"})
	if out := b.at("budi", "2026-12-29T03:00:00Z"); out.Wishes.CancelledTotal != 4000000 || out.TotalMoney != money || due("2026-12-29T03:00:00Z") != 0 {
		t.Fatalf("after cancelling = %+v", out)
	}
	if !reflect.DeepEqual(plan(), planned) {
		t.Fatal("a wish changed the allocation")
	}
	if items := rows(b.do(200, "GET", "/wishes", b.token, nil), "items"); len(items) != 2 || items[0].(object)["id"] != bare["id"] {
		t.Fatalf("list = %v", items)
	}
	b.do(200, "PATCH", path, b.token, object{"version": 3, "deleted": true})
	if out := b.at("budi", on).Wishes; out.CancelledTotal != 0 {
		t.Fatalf("after deleting = %+v", out)
	}
	if n := len(rows(b.sync(b.token, "0"), "wishes")); n != 2 {
		t.Fatalf("%d wishes in /sync", n)
	}

	for field, value := range map[string]any{"name": " ", "price": 0, "repair_cost": -1, "wait_until": "besok", "status": "hilang",
		"current": string(make([]rune, 81)), "reason": "\x00"} {
		if fields := fieldErrors(b.do(422, "POST", "/wishes", b.token, b.wish(object{field: value}))); fields[field] == nil || len(fields) != 1 {
			t.Errorf("%s: %v", field, fields)
		}
	}
}

// What someone wants can be private, and the consent does not mention it.
func TestWishesStayAwayFromAI(t *testing.T) {
	b := open(setup(t), "budi")
	b.do(201, "POST", "/wishes", b.token, b.wish(object{"wait_until": "2020-01-01"}))
	for _, tool := range Tools() {
		if _, text := b.look("budi", tool.Name, `{}`); strings.Contains(text, "Sepeda") || strings.Contains(text, "wish") || strings.Contains(text, "4000000") {
			t.Errorf("%s shows it: %s", tool.Name, text)
		}
	}
}
