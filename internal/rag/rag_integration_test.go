//go:build integration

package rag

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"arta-api/internal/ai"
	"arta-api/internal/config"
	"arta-api/internal/ledger"
	"arta-api/internal/market"
	"arta-api/internal/testdb"
)

type env struct {
	*testing.T
	db     *sql.DB
	model  *ai.Service
	search *Service

	mu   sync.Mutex
	sent []string // every text that went to the provider
	// during runs while the provider works; status, when set, is its refusal.
	during func()
	status int
}

func setup(t *testing.T, budget float64) *env {
	t.Helper()
	e := &env{T: t, db: testdb.New(t)}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.during != nil {
			e.during()
		}
		if e.status != 0 {
			w.WriteHeader(e.status)
			return
		}
		e.sent = append(e.sent, testdb.Embeddings(w, body)...)
	}))
	t.Cleanup(provider.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.model = ai.NewService(config.AI{BaseURL: provider.URL, Key: "test-key", MonthlyBudget: budget}, e.db, log)
	e.search = NewService(e.db, log, e.model, ledger.NewService(e.db, log, func() *market.Prices { return nil }))
	return e
}

func (e *env) exec(query string, args ...any) {
	e.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		e.Fatal(err)
	}
}

func (e *env) count(query string, args ...any) (n int) {
	e.Helper()
	if err := e.db.QueryRow(query, args...).Scan(&n); err != nil {
		e.Fatal(err)
	}
	return n
}

// user has a wallet and a category, and agreed to AI or not.
func (e *env) user(name string, agreed bool) (id string) {
	e.Helper()
	if err := e.db.QueryRow(`INSERT INTO users (email, password_hash, display_name, status, ai_enabled)
		VALUES ($1, 'x', $2, 'active', $3) RETURNING id`, name+"@example.com", name, agreed).Scan(&id); err != nil {
		e.Fatal(err)
	}
	e.exec(`INSERT INTO accounts (user_id, id, name, kind, role, opening_balance, opening_date, sort_order, change_seq)
		VALUES ($1, $2, 'GoPay', 'ewallet', 'daily', 1000000, '2026-01-01', 1, 1)`, id, uuid.NewString())
	e.exec(`INSERT INTO categories (user_id, id, name, type, bucket, sort_order, change_seq)
		VALUES ($1, $2, 'Makan dan Minum', 'expense', 'needs', 1, 1)`, id, uuid.NewString())
	e.exec(`UPDATE users SET change_seq = 1 WHERE id = $1`, id)
	return id
}

// spend records an expense the way the API does, counting up change_seq.
func (e *env) spend(userID, id, merchant string, at time.Time) {
	e.Helper()
	e.exec(`WITH next AS (UPDATE users SET change_seq = change_seq + 1 WHERE id = $1 RETURNING change_seq)
		INSERT INTO transactions (user_id, id, type, account_id, amount, category_id, occurred_at, merchant, change_seq)
		SELECT $1, $2, 'expense', a.id, 18000, c.id, $4, $3, next.change_seq
		FROM next, accounts a, categories c WHERE a.user_id = $1 AND c.user_id = $1`, userID, id, merchant, at)
}

func (e *env) change(userID, id, set string) {
	e.Helper()
	e.exec(`UPDATE users SET change_seq = change_seq + 1 WHERE id = $1`, userID)
	e.exec(`UPDATE transactions SET `+set+` WHERE user_id = $1 AND id = $2`, userID, id)
}

// find searches the way a question of userID does, and returns the titles and texts.
func (e *env) find(userID, query string, kinds ...string) string {
	e.Helper()
	vectors, err := e.model.EmbedShared(context.Background(), []string{query})
	if err != nil {
		e.Fatal(err)
	}
	found, err := e.search.Search(context.Background(), userID, Query{Text: query, Vector: vectors[0], Kinds: kinds})
	if err != nil {
		e.Fatal(err)
	}
	var out strings.Builder
	for _, s := range found {
		out.WriteString(s.Kind + " | " + s.Title + " | " + s.Text + "\n")
	}
	return out.String()
}

func (e *env) took() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.sent
	e.sent = nil
	return out
}

func mentions(texts []string, what string) bool {
	return slices.ContainsFunc(texts, func(s string) bool { return strings.Contains(s, what) })
}

func TestIndex(t *testing.T) {
	e := setup(t, 5)
	budi, ada, cici := e.user("budi", true), e.user("ada", true), e.user("cici", false)
	now := time.Now()
	// The client chooses the ids, so two users can have the same one.
	same := uuid.NewString()
	e.spend(budi, same, "Kedai Budi", now)
	e.spend(ada, same, "Kedai Ada", now)
	e.spend(cici, uuid.NewString(), "Kedai Cici", now)
	e.spend(budi, uuid.NewString(), "Warung Lama", now.AddDate(0, -2, 0))
	e.spend(budi, uuid.NewString(), "", now) // nothing to read

	e.search.Work(context.Background())
	sent := e.took()
	if !mentions(sent, "Materi: 7 Tangga Ternak Uang") || !mentions(sent, "Kedai Budi") || !mentions(sent, "Kedai Ada") || mentions(sent, "Cici") {
		t.Fatalf("sent = %q", sent)
	}
	if mentions(sent, "budi@example.com") {
		t.Fatal("the email went out")
	}
	if n := e.count(`SELECT count(*) FROM rag_chunks WHERE user_id = $1 AND source_type = 'note'`, budi); n != 2 {
		t.Fatalf("Budi has %d notes", n)
	}
	// A period that ended is told in numbers that ARTA worked out.
	if got := e.find(budi, "ringkasan pengeluaran periode", PeriodSummary); !strings.Contains(got, "Rp18.000") || !strings.Contains(got, "Makan dan Minum") {
		t.Fatalf("summaries = %q", got)
	}
	if got := e.find(budi, "Kedai Ada", Note, PeriodSummary); strings.Contains(got, "Kedai Ada") || !strings.Contains(got, "Kedai Budi") {
		t.Fatalf("Budi finds %q", got)
	}
	if got := e.find(cici, "dana darurat", Knowledge, Note); !strings.Contains(got, "knowledge | Materi: Dana darurat") || strings.Contains(got, "note |") {
		t.Fatalf("material = %q", got)
	}
	if e.count(`SELECT count(*) FROM ai_usage WHERE user_id = $1 AND cost_usd > 0 AND requests = 0`, budi) != 1 {
		t.Fatal("the cost is not on the books, or it used up a message")
	}

	// Nothing changed: nothing goes out.
	e.took()
	e.search.Work(context.Background())
	if sent := e.took(); len(sent) != 0 {
		t.Fatalf("sent again: %q", sent)
	}

	// An edited note goes out alone, and a deleted one is out of search at once.
	e.change(budi, same, "merchant = 'Toko Baru'")
	e.search.Work(context.Background())
	if sent := e.took(); len(sent) != 1 || !mentions(sent, "Toko Baru") {
		t.Fatalf("after an edit: %q", sent)
	}
	e.change(budi, same, "deleted_at = now()")
	if got := e.find(budi, "Toko Baru", Note); strings.Contains(got, "Toko Baru") {
		t.Fatalf("still found: %q", got)
	}
	e.search.Work(context.Background())
	if n := e.count(`SELECT count(*) FROM rag_chunks WHERE user_id = $1 AND source_type = 'note'`, budi); n != 1 {
		t.Fatalf("%d notes after a delete", n)
	}
	if n := e.count(`SELECT count(*) FROM rag_chunks WHERE user_id = $1 AND source_type = 'note'`, ada); n != 1 {
		t.Fatalf("Ada has %d notes", n)
	}
}

func TestConsentWithdrawnMidway(t *testing.T) {
	e := setup(t, 5)
	e.search.Work(context.Background()) // the material first
	budi := e.user("budi", true)
	e.spend(budi, uuid.NewString(), "Kedai Budi", time.Now())
	e.during = func() { e.exec(`UPDATE users SET ai_enabled = false WHERE id = $1`, budi) }
	e.search.Work(context.Background())
	if n := e.count(`SELECT count(*) FROM rag_chunks WHERE user_id = $1`, budi); n != 0 {
		t.Fatalf("%d rows after consent was withdrawn", n)
	}
	if n := e.count(`SELECT count(*) FROM embedding_jobs WHERE user_id = $1`, budi); n != 0 {
		t.Fatal("a job stayed")
	}
}

func TestLater(t *testing.T) {
	e := setup(t, 5)
	e.search.Work(context.Background())
	budi := e.user("budi", true)
	e.spend(budi, uuid.NewString(), "Kedai Budi", time.Now())

	// The provider fails: an attempt, and a wait.
	e.status = 500
	e.search.Work(context.Background())
	if n := e.count(`SELECT attempts FROM embedding_jobs WHERE user_id = $1 AND run_after > now() AND last_error = 'ai_failed'`, budi); n != 1 {
		t.Fatalf("attempts = %d", n)
	}
	e.status = 0
	e.took()
	e.search.Work(context.Background())
	if len(e.took()) != 0 {
		t.Fatal("did not wait")
	}
	e.exec(`UPDATE embedding_jobs SET run_after = now()`)
	e.search.Work(context.Background())
	if !mentions(e.took(), "Kedai Budi") || e.count(`SELECT attempts FROM embedding_jobs WHERE user_id = $1`, budi) != 0 {
		t.Fatal("not indexed after the wait")
	}

	// A spent budget is not the user's fault and does not count.
	e.exec(`INSERT INTO ai_usage (user_id, day, cost_usd) VALUES ($1, (now() AT TIME ZONE 'UTC')::date, 9)
		ON CONFLICT (user_id, day) DO UPDATE SET cost_usd = 9`, budi)
	e.spend(budi, uuid.NewString(), "Toko Lain", time.Now())
	e.search.Work(context.Background())
	if len(e.took()) != 0 || e.count(`SELECT count(*) FROM embedding_jobs
		WHERE user_id = $1 AND attempts = 0 AND run_after > now() + interval '30 minutes' AND last_error = 'ai_budget_spent'`, budi) != 1 {
		t.Fatal("not put back for later")
	}
}

func TestHabits(t *testing.T) {
	e := setup(t, 5)
	e.search.Work(context.Background())
	e.took()
	budi := e.user("budi", true)
	now := time.Now()
	for day := range 100 {
		e.spend(budi, uuid.NewString(), "Kopi Tetangga", now.AddDate(0, 0, -day))
	}
	e.spend(budi, uuid.NewString(), "Kopi Seberang", now.AddDate(0, 0, -50))
	e.search.Work(context.Background())
	sent, notes := e.took(), 0
	for _, text := range sent {
		if strings.Contains(text, "Kopi") {
			notes++
		}
	}
	if notes != 2 || e.count(`SELECT count(*) FROM rag_chunks WHERE user_id = $1 AND source_type = 'note'`, budi) != 101 {
		t.Fatalf("a habit went out more than once: %q", sent)
	}

	vector := func(text string) []float32 {
		vectors, err := e.model.EmbedShared(context.Background(), []string{text})
		if err != nil {
			t.Fatal(err)
		}
		return vectors[0]
	}
	search := func(q Query) []Source {
		q.Kinds = []string{Note}
		found, err := e.search.Search(context.Background(), budi, q)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	day := func(ago int) string { return now.UTC().AddDate(0, 0, -ago).Format(time.DateOnly) }

	// The habit takes one place and shows its newest record.
	found := search(Query{Text: "kopi", Vector: vector("kopi")})
	if len(found) != 2 {
		t.Fatalf("found %+v", found)
	}
	i := slices.IndexFunc(found, func(s Source) bool { return strings.Contains(s.Text, "Tetangga") })
	if i < 0 || found[i].Times != 100 || e.count(`SELECT count(*) FROM transactions WHERE id = $1 AND occurred_at > $2`, found[i].ID, now.Add(-time.Hour)) != 1 {
		t.Fatalf("not the newest: %+v", found)
	}
	// Days limit what is searched and counted.
	found = search(Query{Text: "tetangga", From: day(32), To: day(29)})
	if len(found) != 1 || found[0].Times < 3 || found[0].Times > 4 {
		t.Fatalf("within days: %+v", found)
	}
	// Without the provider, words and spelling still find it.
	if found = search(Query{Text: "sebrang"}); len(found) != 1 || !strings.Contains(found[0].Text, "Seberang") {
		t.Fatalf("by spelling: %+v", found)
	}

	// Editing one record of a habit needs no provider, nor does going back.
	id := found[0].ID
	for _, to := range []string{"Kopi Tetangga", "Kopi Seberang"} {
		e.took()
		e.change(budi, id, "merchant = '"+to+"'")
		e.search.Work(context.Background())
		sent := e.took()
		if want := map[string]int{"Kopi Tetangga": 0, "Kopi Seberang": 1}[to]; len(sent) != want {
			t.Fatalf("to %s: sent %q", to, sent)
		}
	}
}
