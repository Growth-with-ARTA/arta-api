//go:build integration

package chat

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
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
	"arta-api/internal/rag"
	"arta-api/internal/testdb"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

type object = map[string]any

type env struct {
	*testing.T
	db     *sql.DB
	server *httptest.Server
	router *gin.Engine
	search *rag.Service
	books  *ledger.Service

	mu       sync.Mutex
	requests []string // what the provider got, without the requests for vectors
	embedded []string // the texts that went out for vectors
	// respond plays the provider for the request with this number, from 1.
	respond func(n int, w http.ResponseWriter, r *http.Request)
	// forward is the address of a real provider, which then answers instead.
	forward string
}

func setup(t *testing.T, change func(*config.AI)) *env {
	t.Helper()
	e := &env{T: t, db: testdb.New(t)}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if e.forward != "" {
			if r.URL.Path != "/embeddings" {
				e.mu.Lock()
				e.requests = append(e.requests, string(raw))
				e.mu.Unlock()
			}
			pass(w, r, e.forward, string(raw))
			return
		}
		if r.URL.Path == "/embeddings" {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.embedded = append(e.embedded, testdb.Embeddings(w, raw)...)
			return
		}
		e.mu.Lock()
		e.requests = append(e.requests, string(raw))
		n := len(e.requests)
		e.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		e.respond(n, w, r)
	}))
	t.Cleanup(provider.Close)
	cfg := config.AI{BaseURL: provider.URL, Key: "test-key", Model: "test/model", Providers: []string{"cohere/fp8"},
		MaxPricePrompt: 0.30, MaxPriceCompletion: 1.20, UserDailyMessages: 30, MonthlyBudget: 5}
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
	model := ai.NewService(cfg, e.db, log)
	e.books, e.search = books, rag.NewService(e.db, log, model, books)
	NewService(e.db, log, model, books, e.search).Register(api, accounts.Authenticate)
	e.router = router
	e.server = httptest.NewServer(router)
	t.Cleanup(e.server.Close)
	return e
}

func (e *env) sent() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.requests)
}

// token is the key of a new user who has agreed to AI.
func (e *env) token(name string) string {
	e.Helper()
	var id string
	if err := e.db.QueryRow(`INSERT INTO users (email, password_hash, display_name, status, email_verified_at, ai_enabled)
		VALUES ($1, 'x', $2, 'active', now(), true) RETURNING id`, name+"@example.com", name).Scan(&id); err != nil {
		e.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: id, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(secret)
	if err != nil {
		e.Fatal(err)
	}
	return token
}

// user has agreed to AI and spent Rp18.000 on food today.
func (e *env) user(name string) (token string) {
	e.Helper()
	token = e.token(name)
	wallet := uuid.NewString()
	e.do(201, "POST", "/accounts", token, object{"id": wallet, "name": "Dompet " + name, "kind": "cash", "role": "daily", "opening_balance": 100000})
	for _, item := range e.do(200, "GET", "/categories", token, nil)["items"].([]any) {
		if c := item.(object); c["name"] == "Makan & Minum" {
			e.do(201, "POST", "/transactions", token, object{"id": uuid.NewString(), "type": "expense", "account_id": wallet,
				"category_id": c["id"], "amount": 18000, "occurred_at": time.Now().Format(time.RFC3339)})
		}
	}
	return token
}

func (e *env) send(ctx context.Context, method, path, token string, body any) *http.Response {
	e.Helper()
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, method, e.server.URL+"/api/v1"+path, strings.NewReader(string(raw)))
	if err != nil {
		e.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.Fatal(err)
	}
	e.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func (e *env) do(status int, method, path, token string, body any) object {
	e.Helper()
	res := e.send(context.Background(), method, path, token, body)
	out := object{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != status {
		e.Fatalf("%s %s = %d %v, want %d", method, path, res.StatusCode, out, status)
	}
	return out
}

type event struct {
	name string
	data object
}

// ask sends a question and reads all events of the answer.
func (e *env) ask(token, conversation, id, content string) []event {
	e.Helper()
	res := e.send(context.Background(), "POST", "/conversations/"+conversation+"/messages", token, object{"id": id, "content": content})
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		raw, _ := io.ReadAll(res.Body)
		e.Fatalf("ask = %d %s", res.StatusCode, raw)
	}
	var out []event
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
			out = append(out, event{name: name})
		}
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			if err := json.Unmarshal([]byte(data), &out[len(out)-1].data); err != nil {
				e.Fatal(err)
			}
		}
	}
	return out
}

func names(events []event) (out string) {
	for _, e := range events {
		out += e.name + " "
	}
	return strings.TrimSpace(out)
}

func text(content string) string {
	raw, _ := json.Marshal(content)
	return `data: {"model":"test/model","provider":"Cohere","choices":[{"delta":{"content":` + string(raw) + `}}]}` + "\n\n"
}

const end = `data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":10,"cost":0.00001}}` + "\n\ndata: [DONE]\n\n"

func call(name, arguments string) string {
	raw, _ := json.Marshal(arguments)
	return `data: {"provider":"Cohere","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"` +
		name + `","arguments":` + string(raw) + `}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":100,"completion_tokens":10,"cost":0.00001}}` +
		"\n\ndata: [DONE]\n\n"
}

func write(w io.Writer, parts ...string) {
	for _, part := range parts {
		_, _ = io.WriteString(w, part)
	}
}

// "Berapa pengeluaran makan bulan ini?" is answered with the number of the tool.
func TestAnswerFromTool(t *testing.T) {
	e := setup(t, nil)
	budi, ada := e.user("budi"), e.user("ada")
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n%2 == 1 {
			write(w, text("Saya cek dulu. "), call("get_spending_by_category", `{"user_id": "someone"}`))
			return
		}
		write(w, text("Rp18.000 "), text("untuk makan ☕."), end)
	}
	conversation, id := uuid.NewString(), uuid.NewString()
	const question = "Berapa pengeluaran makan\nbulan ini?"
	events := e.ask(budi, conversation, id, "  "+question+" ")
	if names(events) != "token tool token token done" || events[1].data["name"] != "get_spending_by_category" {
		t.Fatalf("events = %v", events)
	}
	answer := events[4].data["message"].(object)
	if answer["content"] != "Rp18.000 untuk makan ☕." || answer["role"] != "assistant" || fmt.Sprint(answer["tools"]) != "[get_spending_by_category]" {
		t.Fatalf("answer = %v", answer)
	}
	sent := e.sent()
	if len(sent) != 2 || !strings.Contains(sent[1], `\"name\":\"Makan \\u0026 Minum\",\"bucket\":\"needs\",\"amount\":18000`) {
		t.Fatalf("sent = %v", sent)
	}
	for _, secret := range []string{"budi@example.com", "ada", "@"} {
		if strings.Contains(sent[1], secret+`"`) {
			t.Errorf("the provider got %s", secret)
		}
	}

	// The answer got lost: the same question again costs nothing.
	again := e.ask(budi, conversation, id, question)
	if names(again) != "done" || fmt.Sprint(again[0].data["message"]) != fmt.Sprint(answer) || len(e.sent()) != 2 {
		t.Fatalf("again = %v", again)
	}
	e.do(409, "POST", "/conversations/"+conversation+"/messages", budi, object{"id": id, "content": "Lain?"})
	e.do(409, "POST", "/conversations/"+uuid.NewString()+"/messages", budi, object{"id": id, "content": question})

	list := e.do(200, "GET", "/conversations", budi, nil)["items"].([]any)
	if len(list) != 1 || list[0].(object)["title"] != "Berapa pengeluaran makan bulan ini?" {
		t.Fatalf("list = %v", list)
	}
	messages := e.do(200, "GET", "/conversations/"+conversation+"/messages", budi, nil)["items"].([]any)
	if len(messages) != 2 || messages[0].(object)["content"] != question || fmt.Sprint(messages[1]) != fmt.Sprint(answer) {
		t.Fatalf("messages = %v", messages)
	}
	var requests, tokens int
	var cost, kept float64
	if err := e.db.QueryRow(`SELECT requests, tokens_in, cost_usd, (SELECT sum(cost_usd) FROM messages) FROM ai_usage`).Scan(&requests, &tokens, &cost, &kept); err != nil {
		t.Fatal(err)
	}
	if requests != 1 || tokens != 200 || cost != 0.00002 || kept != cost {
		t.Fatalf("usage = %d %d %v %v", requests, tokens, cost, kept)
	}

	// Ada knows the id of the conversation, and still sees nothing of it.
	path := "/conversations/" + conversation
	if n := len(e.do(200, "GET", "/conversations", ada, nil)["items"].([]any)); n != 0 {
		t.Fatalf("Ada sees %d", n)
	}
	e.do(404, "GET", path+"/messages", ada, nil)
	e.do(404, "DELETE", path, ada, nil)
	e.do(404, "PATCH", path, ada, object{"title": "Milik Ada"})

	// A new name stays, also after another question, and does not move it up.
	renamed := e.do(200, "PATCH", path, budi, object{"title": "  Makan \n Desember "})
	if renamed["title"] != "Makan Desember" || renamed["updated_at"] != list[0].(object)["updated_at"] {
		t.Fatalf("renamed = %v", renamed)
	}
	for _, name := range []string{"", " \n ", strings.Repeat("a", 61), "a\x00b"} {
		e.do(422, "PATCH", path, budi, object{"title": name})
	}
	if got := e.do(200, "GET", "/conversations", budi, nil)["items"].([]any)[0].(object)["title"]; got != "Makan Desember" {
		t.Fatalf("title = %v", got)
	}
	e.ask(ada, conversation, uuid.NewString(), "Apa yang ditanyakan tadi?")
	if last := e.sent()[3]; strings.Contains(last, "pengeluaran makan") || strings.Contains(last, "budi") {
		t.Fatalf("Ada's provider got %s", last)
	}

	e.do(204, "DELETE", path, budi, nil)
	e.do(404, "DELETE", path, budi, nil)
	e.do(404, "GET", path+"/messages", budi, nil)
	if n := len(e.do(200, "GET", path+"/messages", ada, nil)["items"].([]any)); n != 2 {
		t.Fatalf("Ada has %d messages left", n)
	}
	for _, route := range e.router.Routes() {
		if strings.Contains(route.Path, "/conversations") {
			e.do(401, route.Method, strings.Replace(strings.TrimPrefix(route.Path, "/api/v1"), ":id", conversation, 1), "", object{})
		}
	}
}

// Before the answer begins, a refusal is an ordinary response and keeps nothing.
func TestRefused(t *testing.T) {
	for _, tt := range []struct {
		name, code string
		status     int
		change     func(*config.AI)
		sql        string
	}{
		{"no key", "ai_unavailable", 503, func(c *config.AI) { c.Key = "" }, ""},
		{"no consent", "ai_consent_required", 403, nil, `UPDATE users SET ai_enabled = false`},
		{"quota", "quota_exceeded", 429, func(c *config.AI) { c.UserDailyMessages = 0 }, `INSERT INTO ai_usage (user_id, day, requests)
			SELECT id, (now() AT TIME ZONE timezone)::date, 1 FROM users`},
		{"budget", "ai_budget_spent", 503, func(c *config.AI) { c.MonthlyBudget = 0 }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := setup(t, tt.change)
			budi := e.user("budi")
			if _, err := e.db.Exec(tt.sql); err != nil {
				t.Fatal(err)
			}
			out := e.do(tt.status, "POST", "/conversations/"+uuid.NewString()+"/messages", budi, object{"id": uuid.NewString(), "content": "Halo"})
			if out["error"].(object)["code"] != tt.code || len(e.sent()) != 0 {
				t.Fatalf("out = %v, %d calls", out, len(e.sent()))
			}
			if n := len(e.do(200, "GET", "/conversations", budi, nil)["items"].([]any)); n != 0 {
				t.Fatalf("%d conversations", n)
			}
		})
	}
	e := setup(t, nil)
	budi := e.user("budi")
	for _, body := range []object{
		{"content": "Halo"}, {"id": uuid.NewString()}, {"id": uuid.NewString(), "content": " \n "},
		{"id": uuid.NewString(), "content": strings.Repeat("a", 1001)}, {"id": uuid.NewString(), "content": "a\x00b"},
	} {
		e.do(422, "POST", "/conversations/"+uuid.NewString()+"/messages", budi, body)
	}
	e.do(404, "POST", "/conversations/x/messages", budi, object{"id": uuid.NewString(), "content": "Halo"})
}

func TestFailures(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	conversation, id := uuid.NewString(), uuid.NewString()

	// The provider fails, and answers when the user tries again.
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n == 1 {
			w.WriteHeader(500)
			return
		}
		write(w, text("Halo."), end)
	}
	events := e.ask(budi, conversation, id, "Halo?")
	if names(events) != "error" || events[0].data["code"] != "ai_failed" {
		t.Fatalf("events = %v", events)
	}
	if n := len(e.do(200, "GET", "/conversations/"+conversation+"/messages", budi, nil)["items"].([]any)); n != 1 {
		t.Fatalf("%d messages after a failure", n)
	}
	if events = e.ask(budi, conversation, id, "Halo?"); names(events) != "token done" {
		t.Fatalf("again = %v", events)
	}
	if n := len(e.do(200, "GET", "/conversations/"+conversation+"/messages", budi, nil)["items"].([]any)); n != 2 {
		t.Fatalf("%d messages", n)
	}

	// Nothing worth keeping came back, so the question stays open.
	broken := uuid.NewString()
	for _, answer := range []string{text(" \n") + end, call("get_goals", "{")} {
		e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) { write(w, answer) }
		if events = e.ask(budi, conversation, broken, "Tujuan saya?"); events[len(events)-1].name != "error" {
			t.Fatalf("broken = %v", events)
		}
	}
	before := len(e.sent())
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n == before+1 {
			write(w, call("get_goals", ""))
			return
		}
		write(w, text("Belum ada tujuan."), end)
	}
	if events = e.ask(budi, conversation, broken, "Tujuan saya?"); names(events) != "tool token done" {
		t.Fatalf("no arguments = %v", events)
	}

	// A model that only looks things up has to answer in the end.
	before = len(e.sent())
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n-before <= maxRounds {
			write(w, call("get_goals", "{}"))
			return
		}
		write(w, text("Belum ada tujuan."), end)
	}
	if events = e.ask(budi, conversation, uuid.NewString(), "Tujuan saya?"); names(events) != "tool tool tool tool token done" {
		t.Fatalf("rounds = %v", events)
	}
	if last := e.sent(); !strings.Contains(last[len(last)-1], `"tool_choice":"none"`) || strings.Contains(last[len(last)-2], "tool_choice") {
		t.Fatal("only the last round must answer")
	}

	// Deleted on another device while the answer is on its way.
	e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = e.db.Exec(`DELETE FROM conversations`)
		write(w, text("Halo."), end)
	}
	if events = e.ask(budi, conversation, uuid.NewString(), "Halo?"); names(events) != "token error" {
		t.Fatalf("deleted = %v", events)
	}
	if n := len(e.do(200, "GET", "/conversations", budi, nil)["items"].([]any)); n != 0 {
		t.Fatal("the conversation came back")
	}

	// Consent withdrawn between two calls: nothing more leaves.
	before = len(e.sent())
	e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = e.db.Exec(`UPDATE users SET ai_enabled = false`)
		write(w, call("get_goals", "{}"))
	}
	events = e.ask(budi, uuid.NewString(), uuid.NewString(), "Tujuan saya?")
	if names(events) != "tool error" || events[1].data["code"] != "ai_consent_required" || len(e.sent()) != before+1 {
		t.Fatalf("withdrawn = %v, %d calls", events, len(e.sent())-before)
	}
}

func TestLeavingStopsTheProvider(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	stopped := make(chan struct{})
	e.respond = func(_ int, w http.ResponseWriter, r *http.Request) {
		write(w, text("Satu "))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(stopped)
	}
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	res := e.send(ctx, "POST", "/conversations/"+uuid.NewString()+"/messages", budi, object{"id": uuid.NewString(), "content": "Halo"})
	// The first piece is there while the provider is still talking.
	if first, err := bufio.NewReader(res.Body).ReadString('\n'); err != nil || first != "event: token\n" {
		t.Fatalf("first = %q, %v", first, err)
	}
	leave()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the provider goes on for nobody")
	}
}

func TestSummary(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) {
		if last := e.sent(); strings.Contains(last[len(last)-1], "Ringkas percakapan") {
			write(w, text("Budi menabung untuk laptop."), end)
			return
		}
		write(w, text("Jawaban."), end)
	}
	conversation := uuid.NewString()
	ask := func(n int) string {
		t.Helper()
		if events := e.ask(budi, conversation, uuid.NewString(), fmt.Sprintf("Pertanyaan nomor-%d.", n)); names(events) != "token done" {
			t.Fatalf("events = %v", events)
		}
		sent := e.sent()
		return sent[len(sent)-1]
	}
	for n := 1; n <= 10; n++ {
		if strings.Contains(ask(n), "Ringkas percakapan") {
			t.Fatalf("summarized after %d questions", n)
		}
	}
	summary := ask(11)
	if !strings.Contains(summary, "nomor-1.") || !strings.Contains(summary, "nomor-6.") || strings.Contains(summary, "nomor-7.") || strings.Contains(summary, `"tools"`) {
		t.Fatalf("summary of %s", summary)
	}
	next := ask(12)
	if !strings.Contains(next, "laptop") || strings.Contains(next, "nomor-6.") || !strings.Contains(next, "nomor-7.") || !strings.Contains(next, "nomor-12.") {
		t.Fatalf("next = %s", next)
	}
	if n := len(e.do(200, "GET", "/conversations/"+conversation+"/messages", budi, nil)["items"].([]any)); n != 24 {
		t.Fatalf("%d messages are left to read", n)
	}
}

// "Apa itu dana darurat?" is answered from the material, "kopi apa?" from the
// notes, and both say where from.
func TestAnswerWithSources(t *testing.T) {
	e := setup(t, nil)
	budi, ada := e.user("budi"), e.user("ada")
	note := func(token, merchant string) {
		t.Helper()
		id := e.do(200, "GET", "/accounts", token, nil)["items"].([]any)[0].(object)["id"]
		var category any
		for _, item := range e.do(200, "GET", "/categories", token, nil)["items"].([]any) {
			if c := item.(object); c["name"] == "Makan & Minum" {
				category = c["id"]
			}
		}
		e.do(201, "POST", "/transactions", token, object{"id": uuid.NewString(), "type": "expense", "account_id": id,
			"category_id": category, "amount": 25000, "merchant": merchant, "note": "kopi susu", "occurred_at": time.Now().Format(time.RFC3339)})
	}
	note(budi, "Kedai Budi")
	note(ada, "Kedai Ada")
	e.search.Work(context.Background())

	first := 0
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		switch n - first {
		case 1:
			write(w, call("search_knowledge", `{"query":"apa itu dana darurat"}`))
		case 2:
			write(w, call("search_my_notes", `{"query":"kopi susu","user_id":"ada"}`))
		default:
			write(w, text("Dana darurat untuk hal tak terduga [1]. Anda membeli kopi susu [6, 99]."), end)
		}
	}
	conversation := uuid.NewString()
	events := e.ask(budi, conversation, uuid.NewString(), "Apa itu dana darurat, dan kopi apa yang saya beli?")
	if names(events) != "tool tool token done" {
		t.Fatalf("events = %v", events)
	}
	answer := events[3].data["message"].(object)
	citations := answer["citations"].([]any)
	if answer["content"] != "Dana darurat untuk hal tak terduga [1]. Anda membeli kopi susu [6]." || len(citations) != 2 {
		t.Fatalf("answer = %v", answer)
	}
	material, mine := citations[0].(object), citations[1].(object)
	if material["kind"] != "knowledge" || !strings.Contains(material["title"].(string), "Dana darurat") ||
		mine["kind"] != "note" || !strings.Contains(mine["text"].(string), "Kedai Budi") || mine["n"] != 6.0 {
		t.Fatalf("citations = %v", citations)
	}
	for _, request := range e.sent() {
		if strings.Contains(request, "Kedai Ada") {
			t.Fatalf("Budi's provider got the note of Ada: %s", request)
		}
	}
	// Stored as it was given, and read the same way.
	stored := e.do(200, "GET", "/conversations/"+conversation+"/messages", budi, nil)["items"].([]any)
	if fmt.Sprint(stored[1]) != fmt.Sprint(answer) || len(stored[0].(object)["citations"].([]any)) != 0 {
		t.Fatalf("stored = %v", stored)
	}

	// The next turn gets the text without numbers that point at nothing.
	first = len(e.sent())
	e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) { write(w, text("Baik."), end) }
	e.ask(budi, conversation, uuid.NewString(), "Lanjut")
	if last := e.sent(); strings.Contains(last[len(last)-1], "terduga [1]") || !strings.Contains(last[len(last)-1], "tak terduga.") {
		t.Fatalf("history = %s", last[len(last)-1])
	}
}

// The tools of one round run side by side, in the order they were asked for,
// and none holds a connection while it waits for another one.
func TestToolsSideBySide(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	e.search.Work(context.Background())
	asked := [][2]string{{"get_overview", `{}`}, {"get_goals", `{}`}, {"get_health_indicators", `{}`}, {"get_ladder", `{}`},
		{"get_allocation_plan", `{}`}, {"search_transactions", `{"text":"kopi"}`}, {"search_knowledge", `{"query":"dana darurat"}`},
		{"search_my_notes", `{"query":"kopi"}`}, {"get_budget_status", `{}`}}
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n > 1 {
			write(w, text("Selesai [1]."), end)
			return
		}
		calls := []object{}
		for i, a := range asked {
			calls = append(calls, object{"index": i, "id": fmt.Sprint("call_", i), "type": "function",
				"function": object{"name": a[0], "arguments": a[1]}})
		}
		raw, _ := json.Marshal(calls)
		write(w, `data: {"choices":[{"delta":{"tool_calls":`+string(raw)+`},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
	}
	e.db.SetMaxOpenConns(1)
	events := e.ask(budi, uuid.NewString(), uuid.NewString(), "Semuanya?")
	if names(events) != strings.Repeat("tool ", 8)+"token done" {
		t.Fatalf("events = %v", events)
	}
	var request struct {
		Messages []struct {
			Role, Content string
			ID            string `json:"tool_call_id"`
		}
	}
	if err := json.Unmarshal([]byte(e.sent()[1]), &request); err != nil {
		t.Fatal(err)
	}
	results := request.Messages[len(request.Messages)-len(asked):]
	for i, r := range results {
		if r.Role != "tool" || r.ID != fmt.Sprint("call_", i) || strings.Contains(r.Content, `"error"`) != (i == 8) {
			t.Errorf("result %d = %+v", i, r)
		}
	}
	if !strings.Contains(results[6].Content, "Dana darurat") {
		t.Errorf("knowledge = %s", results[6].Content)
	}
}

// pass sends a request on to the real provider, and its answer back as it comes.
func pass(w http.ResponseWriter, r *http.Request, to, body string) {
	out, err := http.NewRequestWithContext(r.Context(), r.Method, to+r.URL.Path, strings.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	out.Header = r.Header.Clone()
	out.Header.Del("Accept-Encoding")
	res, err := http.DefaultClient.Do(out)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer func() { _ = res.Body.Close() }()
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}
