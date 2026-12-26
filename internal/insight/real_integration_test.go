//go:build integration && rageval

package insight

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"arta-api/internal/config"
	"arta-api/internal/period"
)

// TestRealModel shows how often the model passes the check, on made-up records.
// It costs less than a cent, so it runs only when RAG_EVAL_API_KEY is set:
//
//	go test -tags=integration,rageval -count=1 -v -run TestRealModel ./internal/insight
func TestRealModel(t *testing.T) {
	key := os.Getenv("RAG_EVAL_API_KEY")
	if key == "" {
		t.Skip("RAG_EVAL_API_KEY is not set")
	}
	e := setup(t, func(c *config.AI) {
		real, err := config.Load(func(name string) string {
			return map[string]string{"DATABASE_URL": "-", "AI_API_KEY": key}[name]
		})
		if err != nil {
			t.Fatal(err)
		}
		*c = real.AI
	})
	budi := e.user("budi")
	// Another shape per run: more food, then a trip, then hardly any income.
	kinds := []period.Kind{period.Week, period.Month, period.Year, period.Custom}
	const runs = 6 // of each kind
	written := map[period.Kind]int{}
	for i := range runs * len(kinds) {
		n, kind := i/len(kinds), kinds[i%len(kinds)]
		if i%len(kinds) == 0 {
			e.record(budi, "expense", budi.food, 137500*(n+1), month(1))
			if n%3 == 1 {
				e.record(budi, "income", budi.pay, 1250000, month(2))
			}
		}
		day, err := period.DateIn(month(1), "Asia/Jakarta")
		if err != nil {
			t.Fatal(err)
		}
		p := kind.Around(day, 1)
		if kind == period.Custom {
			p = period.Period{Start: day, End: day.AddDate(0, 0, 9)}
		}
		facts, err := e.insights.books.FactsOf(context.Background(), budi.id, kind, p)
		if err != nil {
			t.Fatal(err)
		}
		allowed, err := e.insights.ai.BeginUnasked(context.Background(), budi.id)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		text, reply, err := write(context.Background(), allowed, kind, p, facts)
		if err != nil && !errors.Is(err, errRejected) {
			t.Fatal(err)
		}
		if err == nil {
			written[kind]++
		}
		t.Logf("%s: %s, %d tokens in, %d out, USD %.6f, %v\n%+v", kind, time.Since(start).Round(time.Millisecond), reply.TokensIn, reply.TokensOut, reply.CostUSD, err, text)
	}
	for _, kind := range kinds {
		t.Logf("SKOR %s %d/%d", kind, written[kind], runs)
		if written[kind] < runs-1 {
			t.Errorf("%s: only %d of %d pass the check", kind, written[kind], runs)
		}
	}
}
