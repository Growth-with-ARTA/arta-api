//go:build integration

package insight

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"arta-api/internal/ai"
	"arta-api/internal/auth"
	"arta-api/internal/config"
	"arta-api/internal/httpx"
	"arta-api/internal/ledger"
	"arta-api/internal/market"
	"arta-api/internal/period"
	"arta-api/internal/testdb"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

type object = map[string]any

type env struct {
	*testing.T
	db       *sql.DB
	router   *gin.Engine
	insights *Service
	requests []string
	// respond gives the arguments of write_insight for the request with this
	// number, from 1; an empty one is a provider that fails.
	respond func(n int) string
}

func setup(t *testing.T, change func(*config.AI)) *env {
	t.Helper()
	e := &env{T: t, db: testdb.New(t)}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		e.requests = append(e.requests, string(raw))
		arguments := e.respond(len(e.requests))
		if arguments == "" {
			w.WriteHeader(500)
			return
		}
		quoted, _ := json.Marshal(arguments)
		_, _ = fmt.Fprintf(w, `data: {"model":"test/model","provider":"Cohere","choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","type":"function",`+
			`"function":{"name":"write_insight","arguments":%s}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":100,"completion_tokens":10,"cost":0.00001}}`+
			"\n\ndata: [DONE]\n\n", quoted)
	}))
	t.Cleanup(provider.Close)
	cfg := config.AI{BaseURL: provider.URL, Key: "test-key", Model: "test/model", Providers: []string{"cohere/fp8"},
		MaxPricePrompt: 0.30, MaxPriceCompletion: 1.20, MonthlyBudget: 5}
	if change != nil {
		change(&cfg)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	gin.SetMode(gin.TestMode)
	router, err := httpx.NewRouter(log, nil, nil, e.db.PingContext)
	if err != nil {
		t.Fatal(err)
	}
	accounts := auth.NewService(auth.Config{AccessSecret: secret}, e.db, nil, log)
	books := ledger.NewService(e.db, log, func() *market.Prices { return nil })
	api := router.Group("/api/v1")
	accounts.Register(api)
	books.Register(api, accounts.Authenticate)
	e.insights = NewService(e.db, log, ai.NewService(cfg, e.db, log), books)
	e.insights.Register(api, accounts.Authenticate)
	e.router = router
	return e
}

func (e *env) do(status int, method, path, token string, body any) object {
	e.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	out := object{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != status {
		e.Fatalf("%s %s = %d %v, want %d", method, path, w.Code, out, status)
	}
	return out
}

func (e *env) exec(query string, args ...any) {
	e.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		e.Fatal(err)
	}
}

type user struct {
	token, id, wallet, food, pay string
}

// month is the first day of the month n months ago, where the users live.
func month(n int) time.Time {
	zone, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(zone)
	return time.Date(now.Year(), now.Month()-time.Month(n), 1, 12, 0, 0, 0, zone)
}

// user agreed to AI. They earned Rp5.000.000 and ate for Rp1.000.000 two months
// ago, and for Rp1.500.000 last month.
func (e *env) user(name string) user {
	e.Helper()
	u := user{wallet: uuid.NewString()}
	if err := e.db.QueryRow(`INSERT INTO users (email, password_hash, display_name, status, email_verified_at, ai_enabled)
		VALUES ($1, 'x', $2, 'active', now(), true) RETURNING id`, name+"@example.com", name).Scan(&u.id); err != nil {
		e.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: u.id, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(secret)
	if err != nil {
		e.Fatal(err)
	}
	u.token = token
	e.do(201, "POST", "/accounts", token, object{"id": u.wallet, "name": "Dompet " + name, "kind": "cash", "role": "daily",
		"opening_balance": 0, "opening_date": month(3).Format(time.DateOnly)})
	for _, item := range e.do(200, "GET", "/categories", token, nil)["items"].([]any) {
		c := item.(object)
		if c["name"] == "Makan dan Minum" {
			u.food = c["id"].(string)
		}
		if c["type"] == "income" && u.pay == "" {
			u.pay = c["id"].(string)
		}
	}
	for ago, food := range map[int]int{2: 1000000, 1: 1500000} {
		e.record(u, "income", u.pay, 5000000, month(ago))
		e.record(u, "expense", u.food, food, month(ago))
	}
	return u
}

func (e *env) record(u user, kind, category string, amount int, at time.Time) (id string) {
	e.Helper()
	id = uuid.NewString()
	e.do(201, "POST", "/transactions", u.token, object{"id": id, "type": kind, "account_id": u.wallet, "category_id": category,
		"amount": amount, "occurred_at": at.Format(time.RFC3339), "merchant": "Warung Rahasia", "note": "catatan pribadi"})
	return id
}

// says is an insight about the food, which is f6.
func says(text string) string {
	raw, _ := json.Marshal(object{"findings": []object{{"fact": "f6", "text": text}},
		"interpretation": "Makan naik selagi pemasukan tetap.", "suggestions": []string{"Coba tetapkan anggaran makan."}})
	return string(raw)
}

const right = "Makan dan Minum naik Rp500.000 menjadi Rp1.500.000."

func start(n int) object { return object{"period_start": month(n).Format(time.DateOnly)} }

func items(out object) (list []object) {
	for _, item := range out["items"].([]any) {
		list = append(list, item.(object))
	}
	return list
}

func TestInsight(t *testing.T) {
	e := setup(t, nil)
	budi, ada := e.user("budi"), e.user("ada")
	e.respond = func(n int) string {
		if n == 1 {
			return says("Makan dan Minum naik Rp600.000.") // made up
		}
		return says(right)
	}
	list := items(e.do(200, "GET", "/insights", budi.token, nil))
	if len(list) != 2 || list[0]["insight"] != nil || list[0]["period"].(object)["start"] != month(1).Format(time.DateOnly) {
		t.Fatalf("list = %v", list)
	}

	// The first text is refused, and the reason goes along with the next try.
	made := e.do(201, "POST", "/insights", budi.token, start(1))
	if len(e.requests) != 2 || !strings.Contains(e.requests[1], "rp600.000") {
		t.Fatalf("requests = %v", e.requests)
	}
	for _, secret := range []string{"budi", "Warung Rahasia", "catatan pribadi", budi.id} {
		if strings.Contains(e.requests[0], secret) {
			t.Errorf("the provider got %q", secret)
		}
	}
	found := made["findings"].([]any)[0].(object)
	if found["text"] != right || found["name"] != "Makan dan Minum" || made["outdated"] != false ||
		found["figure"] != "kebutuhan, Rp1.500.000, 30% dari pemasukan, naik Rp500.000 dari Rp1.000.000 di periode sebelumnya" {
		t.Fatalf("made = %v", made)
	}
	var tokens, asked, questions int
	var cost, kept float64
	if err := e.db.QueryRow(`SELECT u.tokens_in, u.insights, u.requests, u.cost_usd, i.cost_usd FROM ai_usage u JOIN insights i USING (user_id)`).
		Scan(&tokens, &asked, &questions, &cost, &kept); err != nil {
		t.Fatal(err)
	}
	if tokens != 200 || asked != 1 || questions != 0 || cost != 0.00002 || kept != cost {
		t.Fatalf("usage = %d %d %d %v %v", tokens, asked, questions, cost, kept)
	}

	// Asking again for what is there costs nothing.
	if again := e.do(200, "POST", "/insights", budi.token, start(1)); again["id"] != made["id"] || len(e.requests) != 2 {
		t.Fatalf("again = %v", again)
	}

	// Ada sees nothing of it, and nobody without a token.
	path := "/insights/" + made["id"].(string)
	e.do(404, "GET", path, ada.token, nil)
	for _, item := range items(e.do(200, "GET", "/insights", ada.token, nil)) {
		if item["insight"] != nil {
			t.Fatalf("Ada sees %v", item)
		}
	}
	e.do(401, "GET", "/insights", "", nil)
	e.do(401, "GET", path, "", nil)
	e.do(401, "POST", "/insights", "", start(1))
	e.do(404, "GET", "/insights/x", budi.token, nil)

	// A new name changes nothing; a changed amount does, until it is undone.
	outdated := func() bool { e.Helper(); return e.do(200, "GET", path, budi.token, nil)["outdated"].(bool) }
	e.do(200, "PATCH", "/categories/"+budi.food, budi.token, object{"version": 1, "name": "Kuliner"})
	if outdated() {
		t.Fatal("outdated by a name")
	}
	late := e.record(budi, "expense", budi.food, 100000, month(1))
	if !outdated() {
		t.Fatal("not outdated")
	}
	e.do(200, "PATCH", "/transactions/"+late, budi.token, object{"version": 1, "deleted": true})
	if outdated() {
		t.Fatal("still outdated after undoing")
	}
	// The period before counts too: it is what the figures are compared to.
	e.record(budi, "expense", budi.food, 200000, month(2))
	if !outdated() {
		t.Fatal("not outdated by the period before")
	}
	e.respond = func(int) string { return says("Kuliner naik Rp300.000.") }
	if anew := e.do(201, "POST", "/insights", budi.token, start(1)); anew["outdated"] != false || anew["id"] != made["id"] {
		t.Fatalf("anew = %v", anew)
	}

	// It stays readable without consent, and with another day to start on.
	e.exec(`UPDATE users SET ai_enabled = false, period_start_day = 25 WHERE id = $1`, budi.id)
	if got := e.do(200, "GET", path, budi.token, nil); got["outdated"] != false {
		t.Fatalf("got = %v", got)
	}
	n := 0
	for _, item := range items(e.do(200, "GET", "/insights", budi.token, nil)) {
		if item["insight"] != nil {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d insights in the list", n)
	}
}

func TestRefused(t *testing.T) {
	t.Run("periods", func(t *testing.T) {
		e := setup(t, nil)
		budi := e.user("budi")
		e.record(budi, "expense", budi.food, 1000, time.Now())
		for _, body := range []object{{}, {"period_start": "kemarin"}, start(0), start(3), {"period_start": month(1).AddDate(0, 0, 1).Format(time.DateOnly)}} {
			e.do(422, "POST", "/insights", budi.token, body)
		}
		var used int
		if err := e.db.QueryRow(`SELECT count(*) FROM ai_usage`).Scan(&used); err != nil || used != 0 || len(e.requests) != 0 {
			t.Fatalf("used = %d, %v", used, err)
		}
	})
	for _, tt := range []struct {
		name, code string
		status     int
		change     func(*config.AI)
		sql        string
	}{
		{"no key", "ai_unavailable", 503, func(c *config.AI) { c.Key = "" }, ""},
		{"no consent", "ai_consent_required", 403, nil, `UPDATE users SET ai_enabled = false`},
		{"quota", "quota_exceeded", 429, nil, `INSERT INTO ai_usage (user_id, day, insights) SELECT id, (now() AT TIME ZONE timezone)::date, 3 FROM users`},
		{"budget", "ai_budget_spent", 503, func(c *config.AI) { c.MonthlyBudget = 0 }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := setup(t, tt.change)
			budi := e.user("budi")
			e.exec(tt.sql)
			out := e.do(tt.status, "POST", "/insights", budi.token, start(1))
			if out["error"].(object)["code"] != tt.code || len(e.requests) != 0 {
				t.Fatalf("out = %v, %d calls", out, len(e.requests))
			}
			// By itself ARTA is held back by the same, except for the quota.
			if tt.name != "quota" {
				for range 5 {
					e.insights.closePeriod(context.Background(), budi.id, period.Month)
				}
				var attempts int
				if err := e.db.QueryRow(`SELECT count(*) FROM insight_attempts`).Scan(&attempts); err != nil || len(e.requests) != 0 || attempts != 0 {
					t.Fatalf("%d calls, %d attempts, %v", len(e.requests), attempts, err)
				}
			}
		})
	}
	t.Run("wrong figures", func(t *testing.T) {
		e := setup(t, nil)
		budi := e.user("budi")
		e.respond = func(int) string { return says("Makan dan Minum turun Rp500.000.") }
		if out := e.do(502, "POST", "/insights", budi.token, start(1)); out["error"].(object)["code"] != "ai_failed" || len(e.requests) != 2 {
			t.Fatalf("out = %v, %d calls", out, len(e.requests))
		}
		if list := items(e.do(200, "GET", "/insights", budi.token, nil)); list[0]["insight"] != nil {
			t.Fatalf("kept %v", list[0])
		}
	})
}

// A period that ended gets its insight without being asked.
func TestWork(t *testing.T) {
	zone, _ := time.LoadLocation("Asia/Jakarta")
	e := setup(t, nil)
	budi, ada := e.user("budi"), e.user("ada")
	// Let their period begin yesterday, so the one before it ended just now.
	yesterday := time.Now().In(zone).AddDate(0, 0, -1).Day()
	if yesterday > 28 {
		yesterday = 28
	}
	e.exec(`UPDATE users SET period_start_day = $1`, yesterday)
	e.exec(`UPDATE users SET ai_enabled = false WHERE id = $1`, ada.id)
	e.record(budi, "expense", budi.food, 70000, time.Now().AddDate(0, 0, -7))
	general, _ := json.Marshal(object{"findings": []object{{"fact": "f1", "text": "Lihat pemasukan Anda."}},
		"interpretation": "Belum banyak yang tercatat.", "suggestions": []string{"Catat tiap hari."}})

	work := func() { _ = e.insights.closePeriod(context.Background(), budi.id, period.Month) }
	// It ended before there was an account.
	if work(); len(e.requests) != 0 {
		t.Fatalf("%d calls about the time before the account", len(e.requests))
	}
	e.exec(`UPDATE users SET created_at = '2020-01-01'`)
	e.respond = func(int) string { return "" }
	for range 5 {
		work()
	}
	if len(e.requests) != maxAttempts {
		t.Fatalf("%d calls to a provider that fails", len(e.requests))
	}
	e.exec(`DELETE FROM insight_attempts`)
	e.requests = nil
	e.respond = func(int) string { return string(general) }
	for range 3 {
		work()
	}
	var kept, asked int
	var cost float64
	if err := e.db.QueryRow(`SELECT (SELECT count(*) FROM insights), sum(insights), sum(cost_usd) FROM ai_usage`).Scan(&kept, &asked, &cost); err != nil {
		t.Fatal(err)
	}
	// Its cost counts, although nobody asked for anything that day.
	if len(e.requests) != 1 || kept != 1 || asked != 0 || cost != 0.00001 {
		t.Fatalf("%d calls, %d kept, %d asked, cost %v", len(e.requests), kept, asked, cost)
	}
}

// Weeks and years come by themselves too, each once, and only for who agreed.
func TestWorkKinds(t *testing.T) {
	e := setup(t, nil)
	budi, ada := e.user("budi"), e.user("ada")
	e.exec(`UPDATE users SET ai_enabled = false WHERE id = $1`, ada.id)
	today, _, err := e.insights.books.Today(context.Background(), budi.id)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE accounts SET opening_date = '2020-01-01'`)
	e.exec(`UPDATE users SET created_at = '2020-01-01'`)
	want := map[string]bool{}
	for _, kind := range []period.Kind{period.Week, period.Month, period.Year} {
		last := kind.Before(kind.Around(today, 1))
		e.record(budi, "expense", budi.food, 70000, last.Start.Add(5*time.Hour))
		if due(last, today) {
			want[string(kind)+last.Start.Format(time.DateOnly)] = true
		}
	}
	general, _ := json.Marshal(object{"findings": []object{{"fact": "f1", "text": "Lihat data ini."}},
		"interpretation": "Belum banyak yang tercatat.", "suggestions": []string{"Catat tiap hari."}})
	e.respond = func(int) string { return string(general) }
	for range 2 {
		e.insights.Work(context.Background())
	}
	rows, err := e.db.Query(`SELECT kind || period_start::text, user_id::text FROM insights`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		var key, owner string
		if err := rows.Scan(&key, &owner); err != nil {
			t.Fatal(err)
		}
		if n++; !want[key] || owner != budi.id {
			t.Errorf("made %s", key)
		}
	}
	if n != len(want) || len(e.requests) != n {
		t.Fatalf("%d made with %d calls, want %v", n, len(e.requests), want)
	}
}

func TestKinds(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	e.exec(`UPDATE accounts SET opening_date = '2020-01-01'`)
	from, to := month(1), month(0).AddDate(0, 0, -1)
	chosen := func(from, to time.Time) object {
		return object{"kind": "custom", "period_start": from.Format(time.DateOnly), "period_end": to.Format(time.DateOnly)}
	}
	e.respond = func(int) string {
		return `{"findings":[{"fact":"f1","text":"Lihat data ini."}],"interpretation":"Cukup tenang.","suggestions":["Catat tiap hari."]}`
	}

	// The same days as a month and as a choice are two insights.
	a := e.do(201, "POST", "/insights", budi.token, start(1))
	b := e.do(201, "POST", "/insights", budi.token, chosen(from, to))
	if a["kind"] != "month" || b["kind"] != "custom" || a["id"] == b["id"] {
		t.Fatalf("a = %v, b = %v", a, b)
	}
	if again := e.do(200, "POST", "/insights", budi.token, chosen(from, to)); again["id"] != b["id"] || len(e.requests) != 2 {
		t.Fatalf("again = %v", again)
	}
	// An older app names no kind and sees months only.
	for _, item := range items(e.do(200, "GET", "/insights", budi.token, nil)) {
		if item["kind"] != "month" {
			t.Fatalf("item = %v", item)
		}
	}
	list := items(e.do(200, "GET", "/insights?kind=custom", budi.token, nil))
	if len(list) != 1 || list[0]["insight"].(object)["id"] != b["id"] {
		t.Fatalf("custom = %v", list)
	}

	// A few days say nothing about the income of a month.
	e.do(201, "POST", "/insights", budi.token, chosen(from, from.AddDate(0, 0, 2)))
	if last := e.requests[2]; strings.Contains(last, "dari pemasukan") || strings.Contains(last, "Belum dialokasikan") {
		t.Fatalf("sent = %s", last)
	}

	e.do(422, "GET", "/insights?kind=day", budi.token, nil)
	now := time.Now()
	for _, body := range []object{
		{"kind": "day", "period_start": from.Format(time.DateOnly)},
		{"kind": "custom", "period_start": from.Format(time.DateOnly)},
		chosen(to, from), chosen(from, now.AddDate(0, 0, 2)), chosen(now.AddDate(0, 0, -400), now.AddDate(0, 0, -1)),
		chosen(from.AddDate(-2, 0, 0), from.AddDate(-2, 0, 5)), // nothing was recorded
		{"kind": "week", "period_start": from.AddDate(-2, 0, 0).Format(time.DateOnly)},
	} {
		e.do(422, "POST", "/insights", budi.token, body)
	}
	if len(e.requests) != 3 {
		t.Fatalf("%d calls", len(e.requests))
	}
}
