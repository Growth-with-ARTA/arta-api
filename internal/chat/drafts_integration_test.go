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

// request is a line of eval/drafts.jsonl: what a user writes, and the draft
// that has to come of it. Empty is what the user did not make clear. Without a
// type there may be no draft at all.
type request struct {
	Said     []string
	Type     string
	Amount   int64
	Account  string
	Category []string // any of these
	DaysAgo  int      `json:"days_ago"`
	// Continues is whether the last message is about the draft before it.
	Continues bool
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

// check says what is wrong with the draft of the last answer.
func (r request) check(draft any, called map[any]string) (wrong []string) {
	d, ok := draft.(object)
	if r.Type == "" || !ok {
		if ok != (r.Type != "") {
			wrong = append(wrong, fmt.Sprintf("draf %v", draft))
		}
		return wrong
	}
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
		{"date", d["occurred_on"], time.Now().In(zone).AddDate(0, 0, -r.DaysAgo).Format(time.DateOnly)},
	} {
		if c.got != c.want {
			wrong = append(wrong, fmt.Sprintf("%s %v, bukan %v", c.field, c.got, c.want))
		}
	}
	if got := called[d["category_id"]]; !slices.Contains(r.Category, got) {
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
	for _, tt := range []struct {
		name, arguments string
		want            request
	}{
		{"all of it", `{"type":"expense","amount":18000,"account":"GoPay","category":"Makan & Minum","note":"kopi"}`,
			request{Said: []string{"kopi 18rb pakai GoPay"}, Type: "expense", Amount: 18000, Account: "GoPay", Category: []string{"Makan & Minum"}}},
		{"an amount and a wallet nobody wrote", `{"type":"expense","amount":20000,"account":"BCA Gaji","category":"Kopi"}`,
			request{Said: []string{"kopi 18rb pakai bca"}, Type: "expense", Amount: 0, Account: "", Category: []string{""}}},
		{"in words", `{"type":"income","amount":100000,"account":"ovo","category":"Lainnya"}`,
			request{Said: []string{"dapat seratus ribu di ovo"}, Type: "income", Amount: 100000, Account: "OVO", Category: []string{"Lainnya"}}},
		{"a transfer", `{"type":"transfer","amount":18000}`, request{Said: []string{"transfer 18rb"}}},
		{"in the future", `{"type":"expense","amount":18000,"date":"2999-01-01"}`, request{Said: []string{"besok 18rb"}}},
		{"no tool", "", request{Said: []string{"halo"}}},
	} {
		message := ask(tt.want.Said[0], tt.arguments)
		if wrong := tt.want.check(message["draft"], called); len(wrong) > 0 {
			t.Errorf("%s: %q", tt.name, wrong)
		}
	}
	if n := len(e.do(200, "GET", "/transactions", token, nil)["items"].([]any)); n != 0 {
		t.Fatalf("%d transactions were saved", n)
	}

	// The history has it too, and what the user has to fill in goes to the model.
	conversation, id := uuid.NewString(), uuid.NewString()
	before, arguments = len(e.sent()), `{"type":"expense","amount":18000}`
	e.ask(token, conversation, id, "kopi 18rb")
	history := e.do(200, "GET", "/conversations/"+conversation+"/messages", token, nil)["items"].([]any)
	if history[0].(object)["draft"] != nil || history[1].(object)["draft"].(object)["amount"] != 18000.0 {
		t.Errorf("history = %v", history)
	}
	if sent := e.sent(); !strings.Contains(sent[len(sent)-1], `\"missing\":[\"category\",\"account\"]`) {
		t.Errorf("sent = %s", sent[len(sent)-1])
	}

	// A correction is the same transaction, and another purchase is not.
	first := history[1].(object)["draft"].(object)["id"].(string)
	next := func(content, args string) (object, string) {
		before, arguments = len(e.sent()), args
		events := e.ask(token, conversation, uuid.NewString(), content)
		sent := e.sent()
		draft, _ := events[len(events)-1].data["message"].(object)["draft"].(object)
		return draft, sent[len(sent)-1]
	}
	corrected, _ := next("pakai gopay", `{"type":"expense","amount":18000,"account":"gopay","continues":true}`)
	if corrected["id"] != first || corrected["amount"] != 18000.0 || called[corrected["account_id"]] != "GoPay" {
		t.Errorf("corrected = %v", corrected)
	}
	other, _ := next("bensin", `{"type":"expense","amount":18000,"account":"gopay","continues":false}`)
	if other["id"] == first || other["amount"] != nil || other["account_id"] != nil {
		t.Errorf("another purchase took over the previous one: %v", other)
	}
	var food any
	for id, name := range called {
		if name == "Makan & Minum" {
			food = id
		}
	}
	e.do(201, "POST", "/transactions", token, object{"id": other["id"], "type": "expense", "account_id": corrected["account_id"],
		"category_id": food, "amount": 5000, "occurred_at": time.Now().Format(time.RFC3339)})
	if again, sent := next("eh 6rb", `{"type":"expense","amount":6000,"continues":true}`); again != nil || !strings.Contains(sent, "sudah disimpan") {
		t.Errorf("a saved draft was prepared again: %v", again)
	}

	// An app that cannot show a draft gets none, whatever the model wants.
	before = len(e.sent())
	res := e.send(context.Background(), "POST", "/conversations/"+uuid.NewString()+"/messages", token,
		object{"id": uuid.NewString(), "content": "kopi 18rb"})
	raw := new(strings.Builder)
	_, _ = bufio.NewReader(res.Body).WriteTo(raw)
	if first := e.sent()[before]; !strings.Contains(raw.String(), `"draft":null`) || strings.Contains(first, "draft_transaction") ||
		!strings.Contains(first, "hanya bisa membaca") {
		t.Errorf("an older app got %s", raw)
	}
}
