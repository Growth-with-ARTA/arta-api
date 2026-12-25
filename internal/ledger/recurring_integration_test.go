//go:build integration

package ledger

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"arta-api/internal/period"
)

// internet is a monthly bill of BRI.
func (b *books) internet(due string) object {
	return object{"id": uuid.NewString(), "type": "expense", "account_id": b.bri, "category_id": b.food,
		"amount": 350000, "merchant": " Internet rumah ", "unit": "month", "every": 1, "next_due": due}
}

func (b *books) day(offset int) string {
	b.Helper()
	day, err := period.DateIn(time.Now(), "Asia/Jakarta")
	if err != nil {
		b.Fatal(err)
	}
	return day.AddDate(0, 0, offset).Format(time.DateOnly)
}

func (b *books) due() []any {
	b.Helper()
	return b.do(200, "GET", "/recurring/due", b.token, nil)["items"].([]any)
}

// openedLongAgo lets rules of any date use the wallets.
func (b *books) openedLongAgo() {
	b.Helper()
	if _, err := b.db.Exec(`UPDATE accounts SET opening_date = '2020-01-01'`); err != nil {
		b.Fatal(err)
	}
}

func TestRecurringLifecycle(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	bill := b.internet("2026-01-31")
	made := b.do(201, "POST", "/recurring", b.token, bill)
	if made["merchant"] != "Internet rumah" || made["fee"] != 0.0 || made["to_account_id"] != nil || made["deleted"] != false {
		t.Fatalf("made = %v", made)
	}
	b.do(200, "POST", "/recurring", b.token, bill)
	b.do(409, "POST", "/recurring", b.token, with(bill, object{"amount": 1}))
	path := "/recurring/" + made["id"].(string)
	cursor := b.sync(b.token, "0")["cursor"].(string)

	// Nothing is recorded before the user says so.
	b.wantBalance(b.bri, 1000000)
	if n := len(b.due()); n != 1 {
		t.Fatalf("%d due", n)
	}
	if a := b.do(200, "GET", "/overview", b.token, nil)["attention"].([]any)[0].(object); a["type"] != "recurring" ||
		a["recurring_id"] != made["id"] || a["account_id"] != nil {
		t.Fatalf("attention = %v", a)
	}

	first := object{"id": uuid.NewString(), "due": "2026-01-31", "amount": 365000}
	out := b.do(201, "POST", path+"/confirm", b.token, first)
	transaction, rule := out["transaction"].(object), out["recurring"].(object)
	if transaction["recurring_id"] != made["id"] || transaction["amount"] != 365000.0 || transaction["merchant"] != "Internet rumah" ||
		transaction["occurred_at"] != "2026-01-31T05:00:00Z" {
		t.Fatalf("transaction = %v", transaction)
	}
	if rule["next_due"] != "2026-02-28" || rule["version"] != 2.0 || rule["amount"] != 350000.0 {
		t.Fatalf("rule = %v", rule)
	}
	b.wantBalance(b.bri, 635000)
	// A device hears of all three: the rule, the transaction and the balance.
	page := b.sync(b.token, cursor)
	if len(rows(page, "recurring")) != 1 || len(rows(page, "transactions")) != 1 || len(rows(page, "accounts")) != 1 {
		t.Fatalf("page = %v", page)
	}

	// The answer got lost, and another device looks at the same date.
	if again := b.do(200, "POST", path+"/confirm", b.token, first); !reflect.DeepEqual(again, out) {
		t.Fatalf("again = %v", again)
	}
	stale := b.do(409, "POST", path+"/confirm", b.token, object{"id": uuid.NewString(), "due": "2026-01-31"})
	if stale["current"].(object)["next_due"] != "2026-02-28" {
		t.Fatalf("stale = %v", stale)
	}
	b.wantBalance(b.bri, 635000)

	// Skipping records nothing, and a second time changes nothing.
	for range 2 {
		if out := b.do(200, "POST", path+"/skip", b.token, object{"due": "2026-02-28"}); out["next_due"] != "2026-03-31" || out["version"] != 3.0 {
			t.Fatalf("skipped = %v", out)
		}
	}
	b.do(409, "POST", path+"/skip", b.token, object{"due": "2026-04-30"})
	b.wantBalance(b.bri, 635000)

	// Other changes leave the day of the month alone; a new date sets it.
	b.do(200, "PATCH", path, b.token, object{"version": 3, "next_due": "2026-04-30"})
	b.do(200, "PATCH", path, b.token, object{"version": 4, "amount": 400000, "next_due": "2026-04-30"})
	if out := b.do(200, "POST", path+"/skip", b.token, object{"due": "2026-04-30"}); out["next_due"] != "2026-05-30" {
		t.Fatalf("moved = %v", out)
	}
	b.do(422, "PATCH", path, b.token, object{"version": 6, "type": "income"})

	b.do(200, "PATCH", path, b.token, object{"version": 6, "deleted": true})
	b.do(404, "POST", path+"/confirm", b.token, object{"id": uuid.NewString(), "due": "2026-05-30"})
	if n := len(b.do(200, "GET", "/recurring", b.token, nil)["items"].([]any)); n != 0 || len(b.due()) != 0 {
		t.Fatalf("%d rules after deleting", n)
	}
	// What was recorded stays.
	b.wantBalance(b.bri, 635000)
	b.do(200, "PATCH", path, b.token, object{"version": 7, "deleted": false})
}

func TestRecurringToday(t *testing.T) {
	b := open(setup(t), "budi")
	b.openedLongAgo()
	today := b.do(201, "POST", "/recurring", b.token, with(b.internet(b.day(0)), object{"unit": "week"}))
	later := b.do(201, "POST", "/recurring", b.token, b.internet(b.day(1)))
	if list := b.due(); len(list) != 1 || list[0].(object)["id"] != today["id"] {
		t.Fatalf("due = %v", list)
	}
	fields := fieldErrors(b.do(422, "POST", "/recurring/"+later["id"].(string)+"/confirm", b.token,
		object{"id": uuid.NewString(), "due": b.day(1)}))
	if fields["due"] == nil {
		t.Fatalf("fields = %v", fields)
	}
	b.do(422, "POST", "/recurring/"+later["id"].(string)+"/skip", b.token, object{"due": b.day(1)})

	out := b.do(201, "POST", "/recurring/"+today["id"].(string)+"/confirm", b.token,
		object{"id": uuid.NewString(), "due": b.day(0)})
	at, err := time.Parse(time.RFC3339, out["transaction"].(object)["occurred_at"].(string))
	if err != nil || time.Since(at) > time.Minute || out["recurring"].(object)["next_due"] != b.day(7) {
		t.Fatalf("out = %v", out)
	}
}

func TestRecurringTransferMovesMoney(t *testing.T) {
	b := open(setup(t), "budi")
	rule := b.do(201, "POST", "/recurring", b.token, object{"id": uuid.NewString(), "type": "transfer", "account_id": b.bri,
		"to_account_id": b.gopay, "amount": 100000, "fee": 2500, "unit": "week", "every": 2, "next_due": "2026-12-10"})
	b.do(201, "POST", "/recurring/"+rule["id"].(string)+"/confirm", b.token, object{"id": uuid.NewString(), "due": "2026-12-10"})
	b.wantBalance(b.bri, 897500)
	b.wantBalance(b.gopay, 100000)
}

// Two devices confirm the same date at the same moment: one of them wins.
func TestRecurringConfirmedTwiceAtOnce(t *testing.T) {
	b := open(setup(t), "budi")
	rule := b.do(201, "POST", "/recurring", b.token, b.internet("2026-12-20"))
	codes := make([]int, 8)
	var all sync.WaitGroup
	for i := range codes {
		all.Go(func() {
			codes[i], _ = b.try("POST", "/recurring/"+rule["id"].(string)+"/confirm", b.token,
				object{"id": uuid.NewString(), "due": "2026-12-20"})
		})
	}
	all.Wait()
	made := 0
	for _, code := range codes {
		if code == 201 {
			made++
		} else if code != 409 {
			t.Fatalf("codes = %v", codes)
		}
	}
	if made != 1 {
		t.Fatalf("codes = %v", codes)
	}
	b.wantBalance(b.bri, 650000)
}

func TestRecurringValidation(t *testing.T) {
	b := open(setup(t), "budi")
	for field, changes := range map[string]object{
		"unit":        {"unit": "year"},
		"every":       {"every": 0},
		"next_due":    {"next_due": "31-12-2026"},
		"amount":      {"amount": 0},
		"category_id": {"category_id": b.salary},
		"type":        {"type": "adjustment"},
	} {
		if fields := fieldErrors(b.do(422, "POST", "/recurring", b.token, with(b.internet("2026-12-20"), changes))); fields[field] == nil {
			t.Errorf("%s: %v", field, fields)
		}
	}
	// The wallet starts on 1 December.
	if fields := fieldErrors(b.do(422, "POST", "/recurring", b.token, b.internet("2026-11-30"))); fields["next_due"] == nil {
		t.Errorf("early = %v", fields)
	}
	rule := b.do(201, "POST", "/recurring", b.token, b.internet("2026-12-20"))
	path := "/recurring/" + rule["id"].(string)
	b.do(422, "POST", path+"/confirm", b.token, object{"id": "x", "due": "2026-12-20"})
	b.do(422, "POST", path+"/confirm", b.token, object{"id": uuid.NewString(), "due": "besok"})
	b.do(422, "POST", path+"/confirm", b.token, object{"id": uuid.NewString(), "due": "2026-12-20", "amount": -5})
	// A client cannot claim a rule by itself.
	made := b.post(with(b.expense(1000), object{"recurring_id": rule["id"]}))
	if made["recurring_id"] != nil {
		t.Errorf("made = %v", made)
	}
	taken := b.do(409, "POST", path+"/confirm", b.token, object{"id": made["id"], "due": "2026-12-20"})
	if taken["current"].(object)["id"] != made["id"] {
		t.Errorf("taken = %v", taken)
	}
}

func TestRecurringCalendar(t *testing.T) {
	e := setup(t)
	b, ada := open(e, "budi"), open(e, "ada")
	b.openedLongAgo()
	bill := b.do(201, "POST", "/recurring", b.token, b.internet("2027-01-31"))["id"]
	gone := b.do(201, "POST", "/recurring", b.token, b.internet("2027-01-31"))
	b.do(200, "PATCH", "/recurring/"+gone["id"].(string), b.token, object{"version": 1, "deleted": true})
	weekly := b.do(201, "POST", "/recurring", b.token, with(b.internet("2027-02-20"), object{"unit": "week"}))["id"]
	days := func(token, from, to string) []any {
		return b.do(200, "GET", "/recurring/calendar?from="+from+"&to="+to, token, nil)["items"].([]any)
	}
	on := func(id any, date string) any { return object{"recurring_id": id, "date": date} }
	// The 31st is the 28th in February and the 31st again in March.
	want := []any{on(weekly, "2027-02-20"), on(weekly, "2027-02-27"), on(bill, "2027-02-28"), on(weekly, "2027-03-06"),
		on(weekly, "2027-03-13"), on(weekly, "2027-03-20"), on(weekly, "2027-03-27"), on(bill, "2027-03-31")}
	if got := days(b.token, "2027-02-01", "2027-03-31"); !reflect.DeepEqual(got, want) {
		t.Fatalf("days = %v", got)
	}
	if n := len(days(b.token, "2026-12-01", "2027-01-30")); n != 0 {
		t.Fatalf("%d days before the first", n)
	}
	if n := len(days(ada.token, "2027-02-01", "2027-03-31")); n != 0 {
		t.Fatalf("Ada sees %d days", n)
	}
	for _, query := range []string{"", "?from=2027-01-01", "?from=2027-02-01&to=2027-01-01", "?from=2027-01-01&to=2027-03-04", "?from=x&to=y"} {
		b.do(422, "GET", "/recurring/calendar"+query, b.token, nil)
	}
	b.do(401, "GET", "/recurring/calendar?from=2027-01-01&to=2027-01-31", "", nil)
}
