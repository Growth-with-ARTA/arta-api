//go:build integration

package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// expected is a draft. Empty is what the user did not make clear.
type expected struct {
	Type        string
	Amount, Fee int64
	Account, To string
	Category    []string // any of these
	DaysAgo     int      `json:"days_ago"`
}

// request is a line of eval/drafts.jsonl: what a user writes, and the drafts
// that have to come of it. Without a type there may be none at all.
type request struct {
	Said []string
	expected
	More []expected
	// Continues is the draft before it, counted from 1, that the first one of
	// the last message is about, or 0.
	Continues int
}

func requests(t *testing.T) (out []request) {
	t.Helper()
	file, err := os.Open("../../eval/drafts.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		var r request
		if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
			t.Fatalf("%s: %v", scanner.Text(), err)
		}
		out = append(out, r)
	}
	return out
}

// dina has wallets with names that look alike. called gives names for ids.
func (e *env) dina() (token string, called map[any]string) {
	e.Helper()
	token, called = e.token("dina"), map[any]string{nil: ""}
	for _, name := range []string{"BCA Gaji", "BCA Belanja", "GoPay", "OVO", "Mandiri"} {
		e.do(201, "POST", "/accounts", token, object{"id": uuid.NewString(), "name": name, "kind": "bank", "role": "daily", "opening_balance": 1000000})
	}
	e.do(201, "POST", "/accounts", token, object{"id": uuid.NewString(), "name": "Kartu Kredit", "kind": "debt", "role": "debt",
		"debt_type": "credit_card", "opening_balance": -100000})
	for _, path := range []string{"/accounts", "/categories"} {
		for _, item := range e.do(200, "GET", path, token, nil)["items"].([]any) {
			called[item.(object)["id"]] = item.(object)["name"].(string)
		}
	}
	return token, called
}

// check says what is wrong with the drafts of the last answer.
func (r request) check(drafts any, called map[any]string) (wrong []string) {
	want := append([]expected{r.expected}, r.More...)
	if r.Type == "" {
		want = nil
	}
	got, _ := drafts.([]any)
	if len(got) != len(want) {
		return []string{fmt.Sprintf("%d draf, bukan %d: %v", len(got), len(want), got)}
	}
	for i := range want {
		wrong = append(wrong, want[i].check(got[i].(object), called)...)
	}
	return wrong
}

func (r expected) check(d object, called map[any]string) (wrong []string) {
	zone, _ := time.LoadLocation("Asia/Jakarta")
	var amount any
	if r.Amount > 0 {
		amount = float64(r.Amount)
	}
	for _, c := range []struct {
		field     string
		got, want any
	}{
		{"type", d["type"], r.Type}, {"amount", d["amount"], amount}, {"account", called[d["account_id"]], r.Account},
		{"to", called[d["to_account_id"]], r.To}, {"fee", d["fee"], float64(r.Fee)},
		{"date", d["occurred_on"], time.Now().In(zone).AddDate(0, 0, -r.DaysAgo).Format(time.DateOnly)},
	} {
		if c.got != c.want {
			wrong = append(wrong, fmt.Sprintf("%s %v, bukan %v", c.field, c.got, c.want))
		}
	}
	if got := called[d["category_id"]]; !slices.Contains(r.Category, got) && (got != "" || r.Type != "transfer") {
		wrong = append(wrong, fmt.Sprintf("category %q, bukan %q", got, r.Category))
	}
	return wrong
}

func TestDrafts(t *testing.T) {
	e := setup(t, nil)
	token, called := e.dina()
	arguments, answer := "", "Periksa drafnya."
	before := 0
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n-before == 1 && arguments != "" {
			write(w, call("draft_transaction", arguments))
			return
		}
		write(w, text(answer), end)
	}
	ask := func(said, args string) object {
		t.Helper()
		before, arguments = len(e.sent()), args
		events := e.ask(token, uuid.NewString(), uuid.NewString(), said)
		return events[len(events)-1].data["message"].(object)
	}
	one := func(item string) string { return `{"transactions":[` + item + `]}` }
	for _, tt := range []struct {
		name, arguments string
		want            request
	}{
		{"all of it", one(`{"type":"expense","amount":18000,"account":"GoPay","category":"Makan dan Minum","note":"kopi"}`),
			request{Said: []string{"kopi 18rb pakai GoPay"}, expected: expected{Type: "expense", Amount: 18000, Account: "GoPay", Category: []string{"Makan dan Minum"}}}},
		{"an amount and a wallet nobody wrote", one(`{"type":"expense","amount":20000,"account":"BCA Gaji","category":"Kopi"}`),
			request{Said: []string{"kopi 18rb pakai bca"}, expected: expected{Type: "expense", Category: []string{""}}}},
		{"in words", one(`{"type":"income","amount":100000,"account":"ovo","category":"Lainnya"}`),
			request{Said: []string{"dapat seratus ribu di ovo"}, expected: expected{Type: "income", Amount: 100000, Account: "OVO", Category: []string{"Lainnya"}}}},
		{"several", `{"transactions":[{"text":"kopi 18rb gopay","type":"expense","amount":18000,"account":"gopay","category":"Makan dan Minum"},` +
			`{"text":"isi ovo 50rb dari mandiri","type":"transfer","amount":50000,"account":"mandiri","to_account":"ovo"}]}`,
			request{Said: []string{"kopi 18rb gopay, isi ovo 50rb dari mandiri"}, expected: expected{Type: "expense", Amount: 18000, Account: "GoPay", Category: []string{"Makan dan Minum"}},
				More: []expected{{Type: "transfer", Amount: 50000, Account: "Mandiri", To: "OVO"}}}},
		{"another type", one(`{"type":"adjustment","amount":18000}`), request{Said: []string{"sesuaikan 18rb"}}},
		{"in the future", one(`{"type":"expense","amount":18000,"date":"2999-01-01"}`), request{Said: []string{"besok 18rb"}}},
		{"nothing", `{"type":"expense"}`, request{Said: []string{"18rb"}}},
		{"no tool", "", request{Said: []string{"halo"}}},
	} {
		message := ask(tt.want.Said[0], tt.arguments)
		if wrong := tt.want.check(message["drafts"], called); len(wrong) > 0 {
			t.Errorf("%s: %q", tt.name, wrong)
		}
	}
	if n := len(e.do(200, "GET", "/transactions", token, nil)["items"].([]any)); n != 0 {
		t.Fatalf("%d transactions were saved", n)
	}
	six := strings.Repeat(`{"type":"expense"},`, 6)
	message := ask("banyak", `{"transactions":[`+six[:len(six)-1]+`]}`)
	if sent := e.sent(); len(message["drafts"].([]any)) != 5 || !strings.Contains(sent[len(sent)-1], "Paling banyak 5") {
		t.Errorf("six at once = %v", message["drafts"])
	}

	// The history has them too, and what the user has to fill in goes to the model.
	conversation, id := uuid.NewString(), uuid.NewString()
	before, arguments = len(e.sent()), one(`{"type":"expense","amount":18000}`)
	e.ask(token, conversation, id, "kopi 18rb")
	history := e.do(200, "GET", "/conversations/"+conversation+"/messages", token, nil)["items"].([]any)
	if len(history[0].(object)["drafts"].([]any)) != 0 || history[1].(object)["drafts"].([]any)[0].(object)["amount"] != 18000.0 {
		t.Fatalf("history = %v", history)
	}
	if sent := e.sent(); !strings.Contains(sent[len(sent)-1], `\"missing\":[\"account\",\"category\"]`) {
		t.Errorf("sent = %s", sent[len(sent)-1])
	}

	// A correction is the same transaction, and another purchase is not.
	first := history[1].(object)["drafts"].([]any)[0].(object)["id"].(string)
	next := func(content, args string) (object, string) {
		before, arguments = len(e.sent()), args
		events := e.ask(token, conversation, uuid.NewString(), content)
		sent := e.sent()
		drafts := events[len(events)-1].data["message"].(object)["drafts"].([]any)
		if len(drafts) == 0 {
			return nil, sent[len(sent)-1]
		}
		return drafts[0].(object), sent[len(sent)-1]
	}
	corrected, sent := next("pakai gopay", one(`{"type":"expense","account":"gopay","continues":1}`))
	if corrected["id"] != first || corrected["amount"] != 18000.0 || called[corrected["account_id"]] != "GoPay" ||
		!strings.Contains(sent, `\"number\":1`) {
		t.Errorf("corrected = %v", corrected)
	}
	other, _ := next("bensin", one(`{"type":"expense","amount":18000,"account":"gopay","continues":0}`))
	if other["id"] == first || other["amount"] != nil || other["account_id"] != nil {
		t.Errorf("another purchase took over the previous one: %v", other)
	}
	var food any
	for id, name := range called {
		if name == "Makan dan Minum" {
			food = id
		}
	}
	save := func(id any, note string) {
		e.do(201, "POST", "/transactions", token, object{"id": id, "type": "expense", "account_id": corrected["account_id"],
			"category_id": food, "amount": 5000, "note": note, "occurred_at": time.Now().Format(time.RFC3339)})
	}
	// The one corrected last is the last of the list.
	save(other["id"], "")
	if again, sent := next("eh 6rb", one(`{"type":"expense","amount":6000,"continues":2}`)); again != nil || !strings.Contains(sent, "sudah disimpan") {
		t.Errorf("a saved draft was prepared again: %v", again)
	}
	for range 3 {
		save(uuid.NewString(), "bakso")
	}
	usual, sent := next("bakso 6rb", one(`{"type":"expense","amount":6000,"note":"bakso","continues":0}`))
	if called[usual["account_id"]] != "GoPay" || usual["category_id"] != food || len(usual["suggested"].([]any)) != 2 || !strings.Contains(sent, "from_habit") {
		t.Errorf("from habit = %v", usual)
	}

	// An app that cannot show drafts gets none, whatever the model wants.
	before = len(e.sent())
	res := e.send(context.Background(), "POST", "/conversations/"+uuid.NewString()+"/messages", token,
		object{"id": uuid.NewString(), "content": "kopi 18rb"})
	raw := new(strings.Builder)
	_, _ = bufio.NewReader(res.Body).WriteTo(raw)
	if first := e.sent()[before]; !strings.Contains(raw.String(), `"drafts":[]`) || strings.Contains(first, "draft_transaction") ||
		!strings.Contains(first, "hanya bisa membaca") {
		t.Errorf("an older app got %s", raw)
	}
}
