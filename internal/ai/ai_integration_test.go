//go:build integration

package ai

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"arta-api/internal/httpx"
	"arta-api/internal/testdb"
)

func addUser(t *testing.T, db *sql.DB, name string, agreed bool) (id string) {
	t.Helper()
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, display_name, status, ai_enabled)
		VALUES ($1, 'x', $2, 'active', $3) RETURNING id`, name+"@example.com", name, agreed).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func code(err error) string {
	var failure *httpx.Error
	if errors.As(err, &failure) {
		return failure.Code
	}
	return ""
}

var question = Prompt{Messages: []Message{{Role: "user", Content: "Berapa pengeluaran saya?"}}}

// ask is a whole message: count it, then call the model once.
func ask(s *Service, userID string) (Reply, error) {
	q, err := s.Begin(context.Background(), userID)
	if err != nil {
		return Reply{}, err
	}
	return q.Ask(context.Background(), question, nil)
}

// TestNothingLeaves is the promise of the consent screen: the provider hears
// nothing at all in any of these cases.
func TestNothingLeaves(t *testing.T) {
	db := testdb.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f := newFake(t, delta("Halo", "stop")+usage+done)
	s := NewService(f.AI, db, log)
	now := time.Date(2026, 12, 24, 16, 59, 0, 0, time.UTC) // 23:59 in Jakarta
	s.now = func() time.Time { return now }

	refused := func(name, want string, s *Service, userID string) {
		t.Helper()
		if _, err := ask(s, userID); code(err) != want {
			t.Errorf("%s: err = %v, want %s", name, err, want)
		}
		if n := f.calls.Load(); n != 0 {
			t.Fatalf("%s: %d calls left", name, n)
		}
	}
	refused("never agreed", "ai_consent_required", s, addUser(t, db, "baru", false))
	refused("unknown user", "ai_consent_required", s, "7f1c2a9e-0000-4000-8000-000000000001")
	rejected := addUser(t, db, "ditolak", true)
	exec(t, db, `UPDATE users SET status = 'rejected' WHERE id = $1`, rejected)
	refused("not active", "ai_consent_required", s, rejected)

	off := f.AI
	off.Key = ""
	budi := addUser(t, db, "budi", true)
	refused("no key", "ai_unavailable", NewService(off, db, log), budi)

	// Withdrawn between two calls for the same message.
	q, err := s.Begin(context.Background(), budi)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, db, `UPDATE users SET ai_enabled = false WHERE id = $1`, budi)
	if _, err := q.Ask(context.Background(), question, nil); code(err) != "ai_consent_required" {
		t.Errorf("withdrawn: err = %v", err)
	}
	exec(t, db, `UPDATE users SET ai_enabled = true WHERE id = $1`, budi)

	exec(t, db, `UPDATE ai_usage SET requests = 3 WHERE user_id = $1`, budi)
	refused("quota", "quota_exceeded", s, budi)
	var limit *httpx.Error
	if _, err := s.Begin(context.Background(), budi); !errors.As(err, &limit) || limit.RetryAfter != time.Minute {
		t.Errorf("wait = %v, want a minute until midnight in Jakarta", limit)
	}

	ada := addUser(t, db, "ada", true)
	exec(t, db, `INSERT INTO ai_usage (user_id, day, cost_usd) VALUES ($1, '2026-12-01', 5)`, budi)
	refused("budget spent by someone else", "ai_budget_spent", s, ada)

	// A new month, and with it a new day.
	now = time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	if reply, err := ask(s, budi); err != nil || reply.Text != "Halo" || f.calls.Load() != 1 {
		t.Fatalf("reply = %+v, %v, %d calls", reply, err, f.calls.Load())
	}
}

func TestCreditSpent(t *testing.T) {
	db := testdb.New(t)
	f := newFake(t, `status 403 {"error":{"metadata":{"limit_source":"openrouter_key_limit"}}}`)
	s := NewService(f.AI, db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	budi := addUser(t, db, "budi", true)
	if _, err := ask(s, budi); code(err) != "ai_budget_spent" || !NotNow(err) {
		t.Errorf("question: %v", err)
	}
	if _, err := s.EmbedFor(context.Background(), budi, []string{"kopi"}); code(err) != "ai_budget_spent" || !NotNow(err) {
		t.Errorf("records: %v", err)
	}
}

func TestUsage(t *testing.T) {
	db := testdb.New(t)
	f := newFake(t, delta("Halo", "stop")+usage+done, "status 503", delta("Ha", ""))
	s := NewService(f.AI, db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	budi := addUser(t, db, "budi", true)
	read := func() (requests, in, out int, cost float64) {
		t.Helper()
		if err := db.QueryRow(`SELECT requests, tokens_in, tokens_out, cost_usd FROM ai_usage WHERE user_id = $1`, budi).
			Scan(&requests, &in, &out, &cost); err != nil {
			t.Fatal(err)
		}
		return
	}
	if _, err := ask(s, budi); err != nil {
		t.Fatal(err)
	}
	if requests, in, out, cost := read(); requests != 1 || in != 120 || out != 8 || cost != 0.0000076 {
		t.Fatalf("after one answer: %d %d %d %v", requests, in, out, cost)
	}
	if _, err := ask(s, budi); code(err) != "ai_failed" {
		t.Fatalf("err = %v", err)
	}
	if requests, _, _, cost := read(); requests != 2 || cost != 0.0000076 {
		t.Fatalf("after a refusal: %d %v", requests, cost)
	}

	// The user leaves in the middle of the answer: it still costs.
	q, err := s.Begin(context.Background(), budi)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := q.Ask(ctx, question, func(string) { cancel() }); err == nil {
		t.Fatal("an answer that broke off counts as one")
	}
	if _, _, _, cost := read(); cost < 0.001 {
		t.Fatalf("after leaving: %v", cost)
	}
}

func TestLastPlace(t *testing.T) {
	db := testdb.New(t)
	f := newFake(t, delta("Halo", "stop")+usage+done)
	s := NewService(f.AI, db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	budi := addUser(t, db, "budi", true)
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	for range 12 {
		wg.Go(func() {
			if _, err := s.Begin(context.Background(), budi); err == nil {
				mu.Lock()
				passed++
				mu.Unlock()
			} else if code(err) != "quota_exceeded" {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if passed != f.UserDailyMessages {
		t.Fatalf("%d got through, want %d", passed, f.UserDailyMessages)
	}
}
