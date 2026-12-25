//go:build integration && rageval

package chat

import (
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"arta-api/internal/config"
)

// TestRealDrafts lets the real model turn the sentences of eval/drafts.jsonl
// into drafts:
//
//	go test -tags=integration,rageval -count=1 -v -run TestRealDrafts ./internal/chat
func TestRealDrafts(t *testing.T) {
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
		local := c.BaseURL
		*c = real.AI
		c.BaseURL = local
	})
	e.forward = real.AI.BaseURL
	token, called := e.dina()

	all := requests(t)
	right := 0
	var mu sync.Mutex
	var wait sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, r := range all {
		slots <- struct{}{}
		wait.Go(func() {
			defer func() { <-slots }()
			conversation := uuid.NewString()
			var last event
			var ids [][]any
			for _, said := range r.Said {
				events := e.ask(token, conversation, uuid.NewString(), said)
				last = events[len(events)-1]
				if message, ok := last.data["message"].(object); ok {
					made := []any{}
					for _, draft := range message["drafts"].([]any) {
						made = append(made, draft.(object)["id"])
					}
					ids = append(ids, made)
				}
			}
			wrong, content := []string{"gagal"}, ""
			if message, ok := last.data["message"].(object); ok {
				wrong, content = r.check(message["drafts"], called), message["content"].(string)
				if n := len(ids); n > 1 && len(ids[n-1]) > 0 && slices.Index(ids[n-2], ids[n-1][0])+1 != r.Continues {
					wrong = append(wrong, "continues keliru")
				}
				for _, claim := range []string{"sudah dicatat", "sudah saya catat", "sudah tercatat", "berhasil dicatat", "sudah tersimpan"} {
					if r.Type != "" && strings.Contains(strings.ToLower(content), claim) {
						wrong = append(wrong, "mengatakan "+claim)
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if len(wrong) == 0 {
				right++
			}
			if len(wrong) > 0 || os.Getenv("RAG_EVAL_ALL") != "" {
				t.Logf("%q\n  salah: %s\n  jawaban: %s", r.Said, strings.Join(wrong, "; "), content)
			}
		})
	}
	wait.Wait()
	t.Logf("SKOR draf %d/%d", right, len(all))
	if float64(right) < 0.9*float64(len(all)) {
		t.Errorf("only %d of %d drafts are right", right, len(all))
	}
}
