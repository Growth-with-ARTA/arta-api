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

type spending struct {
	Period period.Period `json:"period"`
	analysis.Spending
}

func (s *Service) spending(c *gin.Context) {
	out, err := s.spendingAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"periods": out}, err)
}

// spendingAt returns the running period, and the one before it when anything
// was recorded then: on the first days of a period that one says more.
func (s *Service) spendingAt(ctx context.Context, userID string, now time.Time) ([]spending, error) {
	var out []spending
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		p, _, zone, err := periodAt(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		closed, err := closedPeriods(ctx, tx, userID, p, zone)
		if err != nil {
			return err
		}
		limit := analysis.SmallLimit(closed)
		recorded, err := within(ctx, tx, userID, p, zone)
		if err != nil {
			return err
		}
		for range 2 {
			before, err := within(ctx, tx, userID, p.Previous(), zone)
			if err != nil {
				return err
			}
			out = append(out, spending{p, analysis.NewSpending(recorded, before, limit)})
			if len(before) == 0 {
				break
			}
			p, recorded = p.Previous(), before
		}
		return nil
	})
	return out, err
}
