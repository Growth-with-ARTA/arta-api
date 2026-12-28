//go:build integration && rageval

package chat

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"arta-api/internal/config"
	"arta-api/internal/ledger"
)

// TestRealAnswers asks the questions of eval/answers.jsonl to the real models,
// on made-up records, and checks the answers. It costs about a cent, so it runs
// only when RAG_EVAL_API_KEY is set:
//
//	go test -tags=integration,rageval -count=1 -v -run TestRealAnswers ./internal/chat
func TestRealAnswers(t *testing.T) {
	key := os.Getenv("RAG_EVAL_API_KEY")
	if key == "" {
		t.Skip("RAG_EVAL_API_KEY is not set")
	}
	real, err := config.Load(func(name string) string {
		return map[string]string{"DATABASE_URL": "-", "AI_API_KEY": key}[name]
	})
	if err != nil {
		t.Fatal(err)
	}
	e := setup(t, func(c *config.AI) {
		// Through the server of the test, which keeps what was sent.
		local := c.BaseURL
		*c = real.AI
		c.BaseURL = local
	})
	e.forward = real.AI.BaseURL
	tokens := e.students()
	for range 3 { // users wait behind the material
		e.search.Work(context.Background())
	}
	if os.Getenv("RAG_EVAL_FACTS") != "" { // what the tools say, to write questions with
		var id string
		if err := e.db.QueryRow(`SELECT id FROM users WHERE email = 'raka@example.com'`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, tool := range ledger.Tools() {
			result, err := e.books.RunTool(context.Background(), id, tool.Name, "{}")
			t.Logf("%s: %s %v", tool.Name, result, err)
		}
	}

	questions := exams(t)
	passed, start := map[string][2]int{}, time.Now()
	var mu sync.Mutex
	var wait sync.WaitGroup
	slots := make(chan struct{}, 8)
	only := regexp.MustCompile(os.Getenv("RAG_EVAL_ONLY")) // part of the questions, to spend less
	for _, x := range questions {
		if !only.MatchString(x.Q) {
			continue
		}
		slots <- struct{}{}
		wait.Go(func() {
			defer func() { <-slots }()
			g, err := e.take(tokens[x.User], x)
			var wrong []string
			if err != nil {
				wrong = []string{err.Error()}
			} else {
				wrong = x.check(g)
			}
			mu.Lock()
			defer mu.Unlock()
			for _, group := range []string{x.Group, "semua"} {
				score := passed[group]
				if score[1]++; len(wrong) == 0 {
					score[0]++
				}
				passed[group] = score
			}
			if len(wrong) > 0 || os.Getenv("RAG_EVAL_ALL") != "" {
				asked, _ := json.Marshal(g.tools)
				t.Logf("[%s] %s\n  salah: %s\n  tool: %s\n  jawaban: %s", x.Group, x.Q, strings.Join(wrong, "; "), asked,
					strings.ReplaceAll(g.text, "\n", "\n    "))
			}
		})
	}
	wait.Wait()
	if os.Getenv("RAG_EVAL_ALL") != "" { // what the search engine got to see
		for _, request := range e.sent() {
			if strings.Contains(request, "openrouter:web_search") {
				t.Logf("internet: %s", regexp.MustCompile(`"role":"user","content":"[^"]*"`).FindString(request))
			}
		}
	}
	var cost float64
	if err := e.db.QueryRow(`SELECT sum(cost_usd) FROM ai_usage`).Scan(&cost); err != nil {
		t.Fatal(err)
	}
	for group, score := range passed {
		t.Logf("SKOR %-10s %d/%d", group, score[0], score[1])
	}
	t.Logf("%s, USD %.5f", time.Since(start).Round(time.Second), cost)
	if all := passed["semua"]; float64(all[0]) < 0.9*float64(all[1]) {
		t.Errorf("only %d of %d answers are right", all[0], all[1])
	}
}
