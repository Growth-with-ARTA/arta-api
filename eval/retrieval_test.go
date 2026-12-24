//go:build integration && rageval

// Package eval measures the search of Tanya ARTA against a real embedding
// model, on made-up records (docs/06-ai-rag.md). It costs a little money, so it
// runs only when RAG_EVAL_API_KEY is set:
//
//	go test -tags=integration,rageval -count=1 -v ./eval
package eval

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"arta-api/internal/ai"
	"arta-api/internal/config"
	"arta-api/internal/ledger"
	"arta-api/internal/market"
	"arta-api/internal/rag"
	"arta-api/internal/testdb"
)

const wanted = 0.9

func lines[T any](t *testing.T, name string) (out []T) {
	t.Helper()
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		var v T
		if err := json.Unmarshal(scanner.Bytes(), &v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out = append(out, v)
	}
	return out
}

// question has a piece to find: one that contains Expect or, with DaysAgo, the
// record of that merchant on that day. Without Expect there is nothing to find.
type question struct {
	Group, Tool, Query, Expect string
	DaysAgo                    int `json:"days_ago"`
	FromDays                   int `json:"from_days"`
	ToDays                     int `json:"to_days"`
}

func (q question) search(vector []float32) rag.Query {
	out := rag.Query{Text: q.Query, Vector: vector, Kinds: []string{rag.Knowledge}}
	if q.Tool == "search_my_notes" {
		out.Kinds = []string{rag.Note, rag.PeriodSummary}
	}
	if q.FromDays > 0 {
		out.From = time.Now().AddDate(0, 0, -q.FromDays).Format(time.DateOnly)
		out.To = time.Now().AddDate(0, 0, -q.ToDays).Format(time.DateOnly)
	}
	return out
}

func TestRecallAt5(t *testing.T) {
	key := os.Getenv("RAG_EVAL_API_KEY")
	if key == "" {
		t.Skip("RAG_EVAL_API_KEY is not set")
	}
	db := testdb.New(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	model := ai.NewService(config.AI{BaseURL: "https://openrouter.ai/api/v1", Key: key, MonthlyBudget: 1}, db, log)
	search := rag.NewService(db, log, model, ledger.NewService(db, log, func() *market.Prices { return nil }))

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	var user string
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, display_name, status, ai_enabled)
		VALUES ('eval@example.com', 'x', 'Eval', 'active', true) RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO accounts (user_id, id, name, kind, role, opening_balance, opening_date, sort_order, change_seq)
		VALUES ($1, $2, 'GoPay', 'ewallet', 'daily', 5000000, '2025-01-01', 1, 1)`, user, uuid.NewString())
	exec(`INSERT INTO categories (user_id, id, name, type, bucket, sort_order, change_seq)
		VALUES ($1, $2, 'Lainnya', 'expense', 'wants', 1, 1)`, user, uuid.NewString())
	type record struct {
		merchant string
		daysAgo  int
	}
	ids := map[record]string{}
	spend := func(daysAgo int, merchant, note string) {
		id := uuid.NewString()
		ids[record{merchant, daysAgo}] = id
		exec(`INSERT INTO transactions (user_id, id, type, account_id, amount, category_id, occurred_at, merchant, note, change_seq)
			SELECT $1, $2, 'expense', a.id, $6, c.id, $3, $4, $5, $7 FROM accounts a, categories c WHERE a.user_id = $1 AND c.user_id = $1`,
			user, id, time.Now().AddDate(0, 0, -daysAgo), merchant, note, 15000+500*(daysAgo%7), len(ids)+1)
	}
	for _, note := range lines[struct {
		DaysAgo  int `json:"days_ago"`
		Merchant string
		Note     string
	}](t, "notes.jsonl") {
		spend(note.DaysAgo, note.Merchant, note.Note)
	}
	// Real records repeat: a year of habits, which crowd out everything rare.
	for _, habit := range []struct {
		first, every   int
		merchant, note string
	}{
		{1, 2, "Kopi Tetangga", "kopi susu"},
		{1, 1, "Gojek", "ojek ke kantor"},
		{2, 3, "Indomaret", "jajan dan air minum"},
		{3, 1, "Kantin Kantor", "makan siang"},
		{5, 7, "Pertamina", "bensin"},
		{10, 30, "Telkomsel", "paket data"},
		{4, 30, "Netflix", "langganan film"},
	} {
		for day := habit.first; day <= 180; day += habit.every {
			spend(day, habit.merchant, habit.note)
		}
	}
	indexed, start := 0, time.Now()
	for range 10 { // a run takes a part of a long history
		search.Work(ctx)
		if err := db.QueryRow(`SELECT count(*) FROM rag_chunks`).Scan(&indexed); err != nil {
			t.Fatal(err)
		}
	}
	if indexed < len(ids)+20 {
		t.Fatalf("only %d pieces indexed: is the key right?", indexed)
	}
	t.Logf("%d pieces indexed in %s", indexed, time.Since(start).Round(time.Millisecond))

	type score struct {
		asked, hits int
		reciprocal  float64
	}
	groups := map[string]*score{}
	all := &score{}
	var embedding, searching []time.Duration
	questions := lines[question](t, "retrieval.jsonl")
	texts := make([]string, len(questions))
	for i, q := range questions {
		texts[i] = ai.AsQuestion(q.Query)
	}
	vectors, err := model.EmbedShared(ctx, texts)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range questions[:5] { // one at a time, as when somebody asks
		began := time.Now()
		if _, err := model.EmbedShared(ctx, []string{ai.AsQuestion(q.Query)}); err != nil {
			t.Fatal(err)
		}
		embedding = append(embedding, time.Since(began))
	}
	for i, q := range questions {
		began := time.Now()
		found, err := search.Search(ctx, user, q.search(vectors[i]))
		if err != nil {
			t.Fatal(err)
		}
		searching = append(searching, time.Since(began))
		titles := make([]string, len(found))
		place := 0
		for i, s := range found {
			titles[i] = s.Title + ": " + s.Text[strings.LastIndexByte(s.Text, '\n')+1:]
			hit := q.Expect != "" && strings.Contains(s.Title+"\n"+s.Text, q.Expect)
			if q.DaysAgo > 0 {
				hit = s.ID == ids[record{q.Expect, q.DaysAgo}]
			}
			if s.Kind == rag.PeriodSummary && found[0].Kind != s.Kind {
				// Periods come after the notes, with places of their own.
				i -= slices.IndexFunc(found, func(s rag.Source) bool { return s.Kind == rag.PeriodSummary })
			}
			if hit && place == 0 {
				place = i + 1
			}
		}
		if q.Expect == "" {
			t.Logf("nothing to find for %q: %d found", q.Query, len(found))
			continue
		}
		if groups[q.Group] == nil {
			groups[q.Group] = &score{}
		}
		for _, s := range []*score{groups[q.Group], all} {
			s.asked++
			if place > 0 {
				s.hits++
				s.reciprocal += 1 / float64(place)
			}
		}
		if place == 0 {
			t.Logf("missed (%s) %q: found %q", q.Group, q.Query, titles)
		}
	}
	for name, s := range groups {
		t.Logf("%-8s recall@5 %d/%d, MRR %.2f", name, s.hits, s.asked, s.reciprocal/float64(s.asked))
	}
	slices.Sort(embedding)
	slices.Sort(searching)
	t.Logf("median: %s to embed a question, %s to search", embedding[len(embedding)/2].Round(time.Millisecond),
		searching[len(searching)/2].Round(100*time.Microsecond))
	recall := float64(all.hits) / float64(all.asked)
	t.Logf("recall@5 = %d/%d = %.2f, MRR = %.2f", all.hits, all.asked, recall, all.reciprocal/float64(all.asked))
	if recall < wanted {
		t.Errorf("recall@5 = %.2f, want at least %.2f", recall, wanted)
	}
}
