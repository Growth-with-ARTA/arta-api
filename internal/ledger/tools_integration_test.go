//go:build integration

package ledger

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// look runs a tool for a user and returns its answer.
func (b *books) look(name, tool, arguments string) (object, string) {
	b.Helper()
	id := b.strings(`SELECT id FROM users WHERE email = $1`, name+"@example.com")[0]
	raw, err := NewService(b.db, slog.New(slog.NewTextHandler(io.Discard, nil)), prices).RunTool(context.Background(), id, tool, arguments)
	if err != nil {
		b.Fatalf("%s %s: %v", tool, arguments, err)
	}
	var out object
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		b.Fatal(err)
	}
	return out, raw
}

// The model gets the numbers of the screens, with names and never an id.
func TestToolsSayWhatTheScreensSay(t *testing.T) {
	e := setup(t)
	b := fill(e, "budi")
	fill(e, "ada")
	today := b.day(0) + "T12:00:00+07:00"
	b.post(with(b.expense(4000000), object{"type": "income", "category_id": b.salary, "occurred_at": today}))
	b.post(with(b.expense(18000), object{"fee": 500, "occurred_at": today, "merchant": "Kedai Kopi"}))
	e.do(201, "POST", "/goals", b.token, b.goal(object{"name": "Dana darurat", "kind": "emergency", "target_amount": nil}))

	id := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-`)
	for _, tool := range Tools() {
		if !json.Valid(tool.Parameters) || strings.Contains(string(tool.Parameters), "user") {
			t.Errorf("%s takes %s", tool.Name, tool.Parameters)
		}
		out, raw := b.look("budi", tool.Name, "{}")
		if out["error"] != nil || id.MatchString(raw) {
			t.Errorf("%s = %s", tool.Name, raw)
		}
	}

	screen := e.do(200, "GET", "/analysis/benchmark", b.token, nil)
	spending, raw := b.look("budi", "get_spending_by_category", "{}")
	needs := screen["summary"].(object)["needs"].(object)["amount"].(float64)
	wants := screen["summary"].(object)["wants"].(object)["amount"].(float64)
	var sum, food float64
	for _, c := range rows(spending, "categories") {
		sum += c.(object)["amount"].(float64)
		if before, ok := c.(object)["previous_period"].(float64); ok && c.(object)["change"] != c.(object)["amount"].(float64)-before {
			t.Errorf("change = %v", c)
		}
		if c.(object)["name"] == "Makan dan Minum" {
			food = c.(object)["amount"].(float64)
		}
	}
	if spending["total"] != needs+wants || sum != needs+wants || food < 18000 {
		t.Errorf("spending = %s, screen = %v", raw, screen["summary"])
	}

	overview := e.do(200, "GET", "/overview", b.token, nil)
	for _, tool := range []string{"get_overview", "get_account_balances"} {
		if out, raw := b.look("budi", tool, "{}"); out["total_money"] != overview["total_money"] || out["total_debt"] != overview["total_debt"] {
			t.Errorf("%s = %s, screen = %v", tool, raw, overview)
		}
	}
	if out, raw := b.look("budi", "get_overview", "{}"); out["total_spent"] != needs+wants {
		t.Errorf("overview = %s, want %v spent", raw, needs+wants)
	}
	if out, raw := b.look("budi", "get_overview", "{}"); out["not_in_balance"] != nil {
		t.Errorf("overview = %s", raw)
	}
	b.post(with(b.expense(4000), object{"skip_balance": true, "occurred_at": today}))
	if out, raw := b.look("budi", "get_overview", "{}"); out["not_in_balance"] == nil || out["not_in_balance"].(object)["expense"] != 4000.0 ||
		out["total_money"] != overview["total_money"] {
		t.Errorf("overview = %s", raw)
	}
	// A period that is over says nothing about the balances of today.
	if out, raw := b.look("budi", "get_overview", `{"on": "2026-01-15"}`); out["still_running"] != false || out["total_money"] != nil {
		t.Errorf("past = %s", raw)
	}
}

func TestToolSearch(t *testing.T) {
	e := setup(t)
	budi, ada := open(e, "budi"), open(e, "ada")
	ada.post(ada.expense(777))
	other := map[string]string{}
	for _, item := range e.do(200, "GET", "/categories", budi.token, nil)["items"].([]any) {
		if c := item.(object); c["name"] == "Lainnya" {
			other[c["type"].(string)] = c["id"].(string)
		}
	}
	for range 55 {
		budi.post(budi.expense(1000))
	}
	budi.post(with(budi.expense(5000), object{"type": "income", "category_id": other["income"]}))
	budi.post(with(budi.expense(3000), object{"category_id": other["expense"]}))
	// Already the next day in Jakarta.
	budi.post(with(budi.transfer(budi.bri, budi.gopay, 20000, 1000), object{"occurred_at": "2026-12-21T18:00:00Z", "note": "isi saldo"}))

	for _, tt := range []struct {
		arguments     string
		count, shown  int
		amount, extra float64 // of the first and the second type
	}{
		{`{"category": "makan"}`, 55, 50, 55000, 0},
		{`{"category": "Lainnya"}`, 2, 2, 3000, 5000},
		{`{"category": "lainnya", "type": "income"}`, 1, 1, 5000, 0},
		{`{"account": "gopay"}`, 1, 1, 20000, 0},
		{`{"from": "2026-12-22", "to": "2026-12-22"}`, 1, 1, 20000, 0},
		{`{"text": "SALDO"}`, 1, 1, 20000, 0},
		{`{"text": "tidak ada"}`, 0, 0, 0, 0},
		{`{"text": "saldo", "user_id": "` + uuid.NewString() + `"}`, 1, 1, 20000, 0},
	} {
		out, raw := budi.look("budi", "search_transactions", tt.arguments)
		if out["error"] != nil || int(out["count"].(float64)) != tt.count || len(rows(out, "transactions")) != tt.shown {
			t.Errorf("%s = %.300s", tt.arguments, raw)
			continue
		}
		for i, want := range []float64{tt.amount, tt.extra} {
			if want > 0 && rows(out, "totals")[i].(object)["amount"] != want {
				t.Errorf("%s: totals = %v", tt.arguments, out["totals"])
			}
		}
	}
	out, _ := budi.look("budi", "search_transactions", `{"text": "saldo"}`)
	if found := rows(out, "transactions")[0].(object); found["date"] != "2026-12-22" || found["account"] != "BRI" || found["to_account"] != "GoPay" {
		t.Errorf("found = %v", found)
	}

	// The model hears what was wrong and can try again.
	for _, tt := range [][2]string{
		{"search_transactions", `{"category": "kucing"}`}, {"search_transactions", `{"from": "kemarin"}`},
		{"search_transactions", `{"type": "semua"}`}, {"search_transactions", `{"text": "\u0000"}`},
		{"search_transactions", `{"text": 5}`}, {"get_overview", `{"on": "besok"}`},
		{"get_overview", `{"on": "` + time.Now().AddDate(1, 0, 0).Format(time.DateOnly) + `"}`},
		{"search_transactions", `{"merchant": "Warung"}`}, {"simulate_compounding", `{"years": 90}`}, {"delete_everything", `{}`},
	} {
		if out, raw := budi.look("budi", tt[0], tt[1]); out["error"] == nil {
			t.Errorf("%s = %s", tt, raw)
		}
	}
}
