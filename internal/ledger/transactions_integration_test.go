//go:build integration

package ledger

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// books is a user with two wallets, a debt and one category of each type.
type books struct {
	*env
	token, bri, gopay, card, food, salary string
}

func open(e *env, name string) *books {
	b := &books{env: e, token: e.user(name), bri: uuid.NewString(), gopay: uuid.NewString(), card: uuid.NewString()}
	e.do(201, "POST", "/accounts", b.token, with(bank(b.bri), object{"name": "BRI", "opening_balance": 1000000}))
	e.do(201, "POST", "/accounts", b.token, with(bank(b.gopay), object{"name": "GoPay", "kind": "ewallet", "opening_balance": 0}))
	e.do(201, "POST", "/accounts", b.token, card(b.card))
	for _, item := range e.do(200, "GET", "/categories", b.token, nil)["items"].([]any) {
		switch c := item.(object); c["name"] {
		case "Makan dan Minum":
			b.food = c["id"].(string)
		case "Gaji":
			b.salary = c["id"].(string)
		}
	}
	return b
}

func (b *books) expense(amount int) object {
	return object{"id": uuid.NewString(), "type": "expense", "account_id": b.bri, "category_id": b.food,
		"amount": amount, "occurred_at": "2026-12-20T09:15:00+07:00"}
}

func (b *books) transfer(from, to string, amount, fee int) object {
	return object{"id": uuid.NewString(), "type": "transfer", "account_id": from, "to_account_id": to,
		"amount": amount, "fee": fee, "occurred_at": "2026-12-20T10:00:00+07:00"}
}

func (b *books) post(body object) object {
	b.Helper()
	return b.do(201, "POST", "/transactions", b.token, body)
}

func (b *books) patch(id any, body object) object {
	b.Helper()
	return b.do(200, "PATCH", "/transactions/"+id.(string), b.token, body)
}

func (b *books) balance(account string) int {
	b.Helper()
	return int(b.do(200, "GET", "/accounts/"+account, b.token, nil)["balance"].(float64))
}

func (b *books) wantBalance(account string, want int) {
	b.Helper()
	if got := b.balance(account); got != want {
		b.Fatalf("balance = %d, want %d", got, want)
	}
}

func TestTransactionLifecycle(t *testing.T) {
	b := open(setup(t), "budi")
	lunch := with(b.expense(25000), object{"merchant": " Warung Contoh ", "note": "makan siang"})
	made := b.post(lunch)
	if made["version"] != 1.0 || made["merchant"] != "Warung Contoh" || made["fee"] != 0.0 ||
		made["to_account_id"] != nil || made["occurred_at"] != "2026-12-20T02:15:00Z" || made["deleted"] != false {
		t.Fatalf("made = %v", made)
	}
	b.wantBalance(b.bri, 975000)

	// The answer got lost. The moment is the same in any zone.
	again := with(lunch, object{"occurred_at": "2026-12-20T02:15:00.400Z", "account_id": strings.ToUpper(b.bri)})
	b.do(200, "POST", "/transactions", b.token, again)
	b.wantBalance(b.bri, 975000)
	b.do(409, "POST", "/transactions", b.token, with(lunch, object{"amount": 1}))
	// A new balance does not make the wallet itself a different one.
	b.do(200, "POST", "/accounts", b.token, with(bank(b.bri), object{"name": "BRI", "opening_balance": 1000000}))

	id := made["id"]
	b.patch(id, object{"version": 1, "amount": 30000, "fee": 2500})
	b.wantBalance(b.bri, 967500)
	// To another wallet: both balances move.
	b.patch(id, object{"version": 2, "account_id": b.gopay})
	b.wantBalance(b.bri, 1000000)
	b.wantBalance(b.gopay, -32500)
	b.do(409, "PATCH", "/transactions/"+id.(string), b.token, object{"version": 1, "amount": 5})

	// Deleted twice, then brought back.
	gone := b.patch(id, object{"version": 3, "deleted": true})
	if again := b.patch(id, object{"version": 3, "deleted": true}); gone["version"] != 4.0 || again["version"] != 4.0 {
		t.Fatalf("deleted = %v, again = %v", gone, again)
	}
	b.wantBalance(b.gopay, 0)
	if n := len(b.do(200, "GET", "/transactions", b.token, nil)["items"].([]any)); n != 0 {
		t.Fatalf("%d transactions after deleting", n)
	}
	b.do(409, "PATCH", "/transactions/"+id.(string), b.token, object{"version": 3, "amount": 5})
	b.patch(id, object{"version": 4, "deleted": false})
	b.wantBalance(b.gopay, -32500)
}

// The examples of docs/02-domain-rules.md.
func TestTransferFees(t *testing.T) {
	b := open(setup(t), "budi")
	b.post(b.transfer(b.bri, b.gopay, 100000, 1000))
	b.wantBalance(b.bri, 899000)
	b.wantBalance(b.gopay, 100000)
	b.post(b.transfer(b.bri, b.gopay, 99000, 1000))
	b.wantBalance(b.bri, 799000)
	b.wantBalance(b.gopay, 199000)
	// Paying off a card brings the debt closer to zero.
	b.post(b.transfer(b.bri, b.card, 200000, 0))
	b.wantBalance(b.card, -50000)
}

func TestTransactionRules(t *testing.T) {
	b := open(setup(t), "budi")
	other := open(b.env, "ada")
	expense := func(changes object) object { return with(b.expense(1000), changes) }
	transfer := func(changes object) object { return with(b.transfer(b.bri, b.gopay, 1000, 0), changes) }
	for _, tt := range []struct {
		field string
		body  object
	}{
		{"id", expense(object{"id": "1"})},
		{"type", expense(object{"type": nil})},
		{"type", expense(object{"type": "adjustment", "category_id": nil})},
		{"amount", expense(object{"amount": 0})},
		{"amount", expense(object{"amount": -5})},
		{"amount", expense(object{"amount": 1_000_000_000_000_000})},
		{"fee", expense(object{"fee": -1})},
		{"fee", expense(object{"type": "income", "category_id": b.salary, "fee": 1})},
		{"account_id", expense(object{"account_id": nil})},
		{"account_id", expense(object{"account_id": "x"})},
		{"account_id", expense(object{"account_id": uuid.NewString()})},
		{"account_id", expense(object{"account_id": other.bri})},
		{"account_id", expense(object{"account_id": other.bri, "deleted": true})},
		{"category_id", expense(object{"category_id": nil})},
		{"category_id", expense(object{"category_id": b.salary})},
		{"category_id", expense(object{"category_id": other.food})},
		{"to_account_id", expense(object{"to_account_id": b.gopay})},
		{"to_account_id", transfer(object{"to_account_id": nil})},
		{"to_account_id", transfer(object{"to_account_id": b.bri})},
		{"to_account_id", transfer(object{"to_account_id": other.gopay})},
		{"category_id", transfer(object{"category_id": b.food})},
		{"occurred_at", expense(object{"occurred_at": nil})},
		{"occurred_at", expense(object{"occurred_at": "2026-12-20"})},
		{"occurred_at", expense(object{"occurred_at": time.Now().AddDate(0, 0, 3).Format(time.RFC3339)})},
		// One second before the wallet starts, in Jakarta.
		{"occurred_at", expense(object{"occurred_at": "2026-11-30T16:59:59Z"})},
		{"note", expense(object{"note": strings.Repeat("a", 501)})},
		{"merchant", expense(object{"merchant": "a\tb"})},
	} {
		if out := b.do(422, "POST", "/transactions", b.token, tt.body); fieldErrors(out)[tt.field] == nil {
			t.Errorf("%v: %v, want a message for %s", tt.body, out, tt.field)
		}
	}
	b.post(expense(object{"occurred_at": "2026-11-30T17:00:00Z"})) // midnight in Jakarta

	made := b.post(b.expense(1000))
	path := "/transactions/" + made["id"].(string)
	b.do(422, "PATCH", path, b.token, object{"version": 1, "type": "income", "category_id": b.salary})
	b.do(422, "PATCH", path, b.token, object{"version": 1, "deleted": true, "amount": -1})

	// The wallet cannot start after what it already holds.
	late := object{"version": 1, "opening_date": "2026-12-10"}
	if out := b.do(422, "PATCH", "/accounts/"+b.bri, b.token, late); fieldErrors(out)["opening_date"] == nil {
		t.Fatalf("late opening = %v", out)
	}
	b.do(200, "PATCH", "/accounts/"+b.gopay, b.token, late)

	for _, method := range []string{"GET", "PATCH"} {
		b.do(404, method, path, other.token, object{"version": 1, "amount": 1})
	}
	b.do(401, "GET", "/transactions", "", nil)
	b.do(401, "POST", "/transactions", "", b.expense(1))
}

// The steps of knowledge/memakai-arta.md, on a wallet that already holds a
// transaction: the older ones go in and the balance of today stays.
func TestOlderTransactionsKeepTheBalance(t *testing.T) {
	b := open(setup(t), "budi")
	b.post(b.expense(25000))
	b.wantBalance(b.bri, 975000)
	const income, spent = 500000, 700000
	b.do(200, "PATCH", "/accounts/"+b.bri, b.token,
		object{"version": 1, "opening_date": "2026-10-01", "opening_balance": 1000000 - income + spent})
	b.post(with(b.expense(income), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-10-10T05:00:00Z"}))
	b.post(with(b.expense(spent), object{"occurred_at": "2026-10-11T05:00:00Z"}))
	b.wantBalance(b.bri, 975000)
}

// What the balance already includes shows up in its period and nowhere else.
func TestSkipBalance(t *testing.T) {
	b := open(setup(t), "budi")
	salary := with(b.expense(500000), object{"type": "income", "category_id": b.salary, "occurred_at": "2026-10-10T05:00:00Z"})
	if out := b.do(422, "POST", "/transactions", b.token, salary); fieldErrors(out)["occurred_at"] == nil {
		t.Fatalf("before the wallet = %v", out)
	}
	made := b.post(with(salary, object{"skip_balance": true}))
	if made["skip_balance"] != true {
		t.Fatalf("made = %v", made)
	}
	move := b.transfer(b.bri, b.gopay, 100000, 1000)
	move["skip_balance"] = true
	gopay := b.balance(b.gopay)
	b.post(move)
	b.wantBalance(b.bri, 1000000)
	b.wantBalance(b.gopay, gopay)
	if o := b.at("budi", "2026-10-15T05:00:00Z"); o.Summary.Income != 500000 {
		t.Errorf("income in October = %d", o.Summary.Income)
	}

	// It stays that way, unless it is on a day that the wallet knows.
	path := "/transactions/" + made["id"].(string)
	if out := b.do(422, "PATCH", path, b.token, object{"version": 1, "skip_balance": false}); fieldErrors(out)["occurred_at"] == nil {
		t.Fatalf("turned off = %v", out)
	}
	b.do(200, "PATCH", path, b.token, object{"version": 1, "skip_balance": false, "occurred_at": "2026-12-20T05:00:00Z"})
	b.wantBalance(b.bri, 1500000)
}

// Rows that skip the checks of the code still have to make sense.
func TestTransactionConstraints(t *testing.T) {
	b := open(setup(t), "budi")
	made := b.post(b.expense(1000))
	for _, change := range []string{
		"amount = 0", "amount = -1", "fee = -1", "category_id = NULL", "type = 'transfer'", "type = 'lain'",
		"to_account_id = '" + b.gopay + "'", "account_id = gen_random_uuid()",
		"type = 'transfer', category_id = NULL, to_account_id = account_id",
		"type = 'adjustment', category_id = NULL, fee = 1", "type = 'adjustment', category_id = NULL, amount = 0",
		"type = 'adjustment', category_id = NULL, skip_balance = true",
	} {
		if _, err := b.db.Exec("UPDATE transactions SET "+change+" WHERE id = $1", made["id"]); err == nil {
			t.Errorf("the database took %s", change)
		}
	}
}

// Whatever happens to the transactions, a balance is the opening balance plus
// all that is there.
func TestBalanceProperty(t *testing.T) {
	b := open(setup(t), "budi")
	opening := map[string]int{b.bri: 1000000, b.gopay: 0, b.card: -250000}
	accounts := []string{b.bri, b.gopay, b.card}
	seed := uint64(time.Now().UnixNano())
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 1))
	pick := func() string { return accounts[random.IntN(3)] }
	model := map[string]object{}
	var ids []string

	for range 150 {
		if len(ids) == 0 || random.IntN(3) == 0 {
			body := with(b.expense(1+random.IntN(90000)), object{"account_id": pick(), "deleted": false, "fee": 0})
			switch random.IntN(3) {
			case 0:
				body["type"], body["category_id"] = "income", b.salary
			case 1:
				from, to := pick(), pick()
				if from == to {
					continue
				}
				body = with(b.transfer(from, to, 1+random.IntN(90000), random.IntN(3000)), object{"deleted": false})
			default:
				body["fee"] = random.IntN(3000)
			}
			b.post(body)
			ids, model[body["id"].(string)] = append(ids, body["id"].(string)), body
			continue
		}
		id := ids[random.IntN(len(ids))]
		change := object{"deleted": random.IntN(2) == 0}
		if random.IntN(2) == 0 {
			change = object{"amount": 1 + random.IntN(90000)}
			if account := pick(); account != model[id]["to_account_id"] {
				change["account_id"] = account
			}
		}
		version := b.do(200, "GET", "/transactions/"+id, b.token, nil)["version"]
		b.patch(id, with(change, object{"version": version}))
		model[id] = with(model[id], change)
	}

	want := opening
	for _, m := range model {
		if m["deleted"] == true {
			continue
		}
		account, amount := m["account_id"].(string), m["amount"].(int)
		switch m["type"] {
		case "income":
			want[account] += amount
		case "expense":
			want[account] -= amount + m["fee"].(int)
		case "transfer":
			want[account] -= amount + m["fee"].(int)
			want[m["to_account_id"].(string)] += amount
		}
	}
	synced := map[string]int{}
	for _, r := range rows(b.sync(b.token, "0"), "accounts") {
		synced[r.(object)["id"].(string)] = int(r.(object)["balance"].(float64))
	}
	for _, id := range accounts {
		b.wantBalance(id, want[id])
		if synced[id] != want[id] {
			t.Errorf("synced balance = %d, want %d", synced[id], want[id])
		}
	}
}

func TestTransactionsInSync(t *testing.T) {
	b := open(setup(t), "budi")
	cursor := b.sync(b.token, "0")["cursor"].(string)
	made := b.post(b.transfer(b.bri, b.gopay, 5000, 0))
	next := b.sync(b.token, cursor)
	// The wallets come along with their new balance, but keep their version.
	if len(rows(next, "transactions")) != 1 || len(rows(next, "accounts")) != 2 {
		t.Fatalf("next = %v", next)
	}
	for _, r := range rows(next, "accounts") {
		if r.(object)["version"] != 1.0 {
			t.Fatalf("a new balance counted as an edit: %v", r)
		}
	}
	b.patch(made["id"], object{"version": 1, "deleted": true})
	last := rows(b.sync(b.token, next["cursor"].(string)), "transactions")
	if len(last) != 1 || last[0].(object)["deleted"] != true {
		t.Fatalf("after deleting = %v", last)
	}
}

func TestTransactionList(t *testing.T) {
	b := open(setup(t), "budi")
	at := func(moment string) object { return object{"occurred_at": moment} }
	// Around midnight in Jakarta: the 4th and the 5th.
	b.post(with(b.expense(1), with(at("2026-12-04T16:59:59Z"), object{"note": "Kopi 100%"})))
	b.post(with(b.expense(2), at("2026-12-04T17:00:00Z")))
	b.post(with(b.expense(3), with(at("2026-12-05T16:59:59Z"), object{"merchant": "Kedai KOPI"})))
	b.post(with(b.expense(4), with(at("2026-12-05T17:00:00Z"), object{"type": "income", "category_id": b.salary})))
	b.post(with(b.transfer(b.bri, b.gopay, 5, 0), at("2026-12-05T17:00:00Z")))

	list := func(query string) (out string, next any) {
		t.Helper()
		page := b.do(200, "GET", "/transactions?"+query, b.token, nil)
		for _, r := range page["items"].([]any) {
			out += fmt.Sprint(r.(object)["amount"])
		}
		return out, page["next_cursor"]
	}
	for query, want := range map[string]string{
		"from=2026-12-05&to=2026-12-05": "32",
		"to=2026-12-04":                 "1",
		"type=income":                   "4",
		"account_id=" + b.gopay:         "5",
		"category_id=" + b.food:         "321",
		"q=kopi":                        "31",
		"q=100%25":                      "1",
		"type=expense&q=kedai":          "3",
	} {
		if got, _ := list(query); got != want {
			t.Errorf("%s = %s, want %s", query, got, want)
		}
	}
	// Page by page, also between two of the same moment.
	seen, cursor := "", any("")
	for cursor != nil {
		var part string
		part, cursor = list(fmt.Sprintf("limit=1&cursor=%v", cursor))
		seen += part
	}
	if seen != "54321" && seen != "45321" {
		t.Errorf("pages = %s", seen)
	}
	for _, query := range []string{"from=kemarin", "account_id=x", "cursor=x", "limit=0", "limit=201", "q=%00"} {
		b.do(422, "GET", "/transactions?"+query, b.token, nil)
	}
}

func TestReconcile(t *testing.T) {
	b := open(setup(t), "budi")
	path := "/accounts/" + b.bri + "/reconcile"
	reconcile := func(status int, body object) object {
		t.Helper()
		return b.do(status, "POST", path, b.token, body)
	}
	b.post(b.expense(100000))

	// Only looking changes nothing.
	seen := reconcile(200, object{"actual_balance": 885000})
	if seen["recorded_balance"] != 900000.0 || seen["difference"] != -15000.0 || seen["reconciled_at"] != nil {
		t.Fatalf("seen = %v", seen)
	}
	b.wantBalance(b.bri, 900000)

	// Something was recorded in between, so the user has to look again.
	b.post(b.expense(5000))
	save := object{"id": uuid.NewString(), "actual_balance": 885000, "recorded_balance": 900000}
	if out := reconcile(409, save); out["current"].(object)["balance"] != 895000.0 {
		t.Fatalf("conflict = %v", out)
	}
	cursor := b.sync(b.token, "0")["cursor"].(string)
	save["recorded_balance"] = 895000
	done := reconcile(201, save)
	if done["difference"] != -10000.0 || done["reconciled_at"] == nil || done["adjustment_id"] == nil {
		t.Fatalf("done = %v", done)
	}
	b.wantBalance(b.bri, 885000)
	// The answer got lost: nothing is adjusted twice.
	if again := reconcile(200, save); again["adjustment_id"] != done["adjustment_id"] || again["difference"] != -10000.0 {
		t.Fatalf("again = %v", again)
	}
	reconcile(409, with(save, object{"actual_balance": 1}))
	b.wantBalance(b.bri, 885000)

	page := b.sync(b.token, cursor)
	wallet := rows(page, "accounts")[0].(object)
	made := rows(page, "transactions")[0].(object)
	if wallet["reconciled_at"] != done["reconciled_at"] || wallet["version"] != 1.0 ||
		made["type"] != "adjustment" || made["amount"] != -10000.0 || made["category_id"] != nil {
		t.Fatalf("page = %v", page)
	}

	// An adjustment keeps its content, but it can go. Then the wallet no longer
	// counts as compared.
	adjustment := "/transactions/" + done["adjustment_id"].(string)
	b.do(422, "PATCH", adjustment, b.token, object{"version": 1, "amount": -1})
	b.do(200, "PATCH", adjustment, b.token, object{"version": 1, "note": "parkir"})
	b.do(200, "PATCH", adjustment, b.token, object{"version": 2, "deleted": true})
	if wallet := b.do(200, "GET", "/accounts/"+b.bri, b.token, nil); wallet["balance"] != 895000.0 || wallet["reconciled_at"] != nil {
		t.Fatalf("after deleting = %v", wallet)
	}
	b.do(200, "PATCH", adjustment, b.token, object{"version": 3, "deleted": false})
	b.wantBalance(b.bri, 885000)

	// No difference is recorded too.
	same := reconcile(201, object{"id": uuid.NewString(), "actual_balance": 885000, "recorded_balance": 885000})
	if same["difference"] != 0.0 || same["adjustment_id"] != nil || same["reconciled_at"] == nil {
		t.Fatalf("same = %v", same)
	}
	reconcile(422, object{})
	reconcile(422, object{"actual_balance": 1, "recorded_balance": 885000})
	reconcile(422, object{"actual_balance": 1_000_000_000_000_000})
	b.do(404, "POST", path, open(b.env, "ada").token, object{"actual_balance": 1})
	b.do(401, "POST", path, "", object{"actual_balance": 1})
}
