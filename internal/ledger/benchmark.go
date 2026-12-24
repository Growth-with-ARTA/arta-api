package ledger

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"arta-api/internal/analysis"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

// benchmark puts where the income went next to 50/30/20 and to the period
// before.
type benchmark struct {
	Period    period.Period    `json:"period"`
	Summary   analysis.Summary `json:"summary"`
	Benchmark analysis.Split   `json:"benchmark"`
	Breakdown []analysis.Piece `json:"breakdown"`
	Previous  *pastPeriod      `json:"previous"` // null when nothing was recorded then
}

type pastPeriod struct {
	Period  period.Period    `json:"period"`
	Summary analysis.Summary `json:"summary"`
}

func (s *Service) benchmark(c *gin.Context) {
	out, err := s.benchmarkAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) benchmarkAt(ctx context.Context, userID string, now time.Time) (*benchmark, error) {
	var out *benchmark
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		p, _, zone, err := periodAt(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		recorded, err := within(ctx, tx, userID, p, zone)
		if err != nil {
			return err
		}
		before, err := within(ctx, tx, userID, p.Previous(), zone)
		if err != nil {
			return err
		}
		out = &benchmark{Period: p, Breakdown: analysis.Breakdown(recorded, before)}
		out.Summary, _ = analysis.Summarize(recorded)
		out.Benchmark = analysis.NewSplit(out.Summary.Income)
		if len(before) > 0 {
			past, _ := analysis.Summarize(before)
			out.Previous = &pastPeriod{p.Previous(), past}
		}
		return nil
	})
	return out, err
}
