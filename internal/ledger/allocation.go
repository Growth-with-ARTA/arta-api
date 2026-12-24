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

// allocation suggests how to divide the income of the running period.
type allocation struct {
	Period  period.Period        `json:"period"`
	Periods int                  `json:"periods"` // how many the averages are of, at most 3
	Summary analysis.Summary     `json:"summary"` // what was recorded so far; the plan is for the whole period
	Plan    *analysis.Allocation `json:"plan"`    // null before a period ended or without any income
}

func (s *Service) allocation(c *gin.Context) {
	out, err := s.allocationAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) allocationAt(ctx context.Context, userID string, now time.Time) (*allocation, error) {
	var out *allocation
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		p, today, zone, err := periodAt(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		recorded, err := within(ctx, tx, userID, p, zone)
		if err != nil {
			return err
		}
		wallets, err := accounts.query(ctx, tx, "AND archived_at IS NULL", userID)
		if err != nil {
			return err
		}
		at, _, err := standing(ctx, tx, userID, p, zone, wallets)
		if err != nil {
			return err
		}
		var means analysis.Means
		means.Now, _ = analysis.Summarize(recorded)
		var payments map[string]int64
		if means.RecurringNeeds, payments, err = obligations(ctx, tx, userID); err != nil {
			return err
		}
		for _, w := range wallets {
			if a := w.Fields; a.isDebt() && !a.PaidInFull {
				means.Debts = append(means.Debts, analysis.Debt{ID: w.ID, Owed: a.owed(), Installment: payments[w.ID],
					CountsAsNeed: a.CountsAsNeed, Mortgage: a.DebtType == "mortgage"})
			}
		}
		listed, _, err := goalsAt(ctx, tx, userID, today, p, zone, at.Emergency, at.Buffer)
		if err != nil {
			return err
		}
		for _, g := range listed {
			if g.fields.Status == "active" && g.fields.Kind != goalEmergency {
				means.Goals = append(means.Goals, analysis.Goal{ID: g.GoalID, Priority: g.fields.Priority,
					Left: max(0, *g.Target-g.Saved), PerPeriod: g.PerPeriod})
			}
		}
		out = &allocation{p, len(at.Closed), means.Now, analysis.Allocate(at, means)}
		return nil
	})
	return out, err
}
