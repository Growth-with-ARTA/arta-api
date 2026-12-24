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

// ladder is where the user stands on the 7 Tangga.
type ladder struct {
	CurrentStep int              `json:"current_step"`
	Steps       []analysis.Step  `json:"steps"`
	Emergency   emergencyFigures `json:"emergency"` // where the target of step 3 comes from
	Attribution string           `json:"attribution"`
}

func (s *Service) ladder(c *gin.Context) {
	out, err := s.ladderAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) ladderAt(ctx context.Context, userID string, now time.Time) (*ladder, error) {
	var out *ladder
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		p, _, zone, err := periodAt(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		var at analysis.Standing
		wallets, err := accounts.query(ctx, tx, "AND archived_at IS NULL", userID)
		if err != nil {
			return err
		}
		for _, w := range wallets {
			a := w.Fields
			switch owed := max(0, -a.balance()); {
			case a.Role == "buffer":
				at.Buffer += a.balance()
			case a.Role == emergency:
				at.Emergency += a.balance()
			case a.DebtType == "mortgage":
				if at.Mortgage != nil {
					owed += *at.Mortgage
				}
				at.Mortgage = &owed
			case a.isDebt() && !a.PaidInFull:
				at.Debt += owed
			}
		}
		fund, err := emergencyTarget(ctx, tx, userID, p, zone)
		if err != nil {
			return err
		}
		at.EmergencyTarget = fund.target()
		if at.Closed, err = closedPeriods(ctx, tx, userID, p, zone); err != nil {
			return err
		}
		if at.Children, at.Education, err = education(ctx, tx, userID, p); err != nil {
			return err
		}
		out = &ladder{Emergency: *fund, Attribution: "Ternak Uang (Timothy Ronald, Kalimasada)"}
		out.Steps, out.CurrentStep = analysis.Ladder(at)
		return nil
	})
	return out, err
}

// education tells whether the user has or plans children, null until they said
// so, and whether a goal for them is reached or was paid into in this period or
// the two before it.
func education(ctx context.Context, q querier, userID string, current period.Period) (children *bool, saving bool, err error) {
	since := current.Previous().Previous().Start.Format(time.DateOnly)
	err = q.QueryRowContext(ctx, `
		SELECT CASE WHEN has_children OR plans_children THEN true
				WHEN coalesce(has_children, plans_children) IS NOT NULL THEN false END,
			EXISTS (
				SELECT 1 FROM goals g
				LEFT JOIN (goal_entries e LEFT JOIN transactions t ON t.user_id = e.user_id AND t.id = e.transaction_id)
					ON e.user_id = g.user_id AND e.goal_id = g.id AND e.deleted_at IS NULL AND t.deleted_at IS NULL
				WHERE g.user_id = users.id AND g.kind = 'education' AND g.status IN ('active', 'achieved')
				GROUP BY g.user_id, g.id
				HAVING g.status = 'achieved' OR coalesce(sum(e.amount), 0) >= g.target_amount
					OR coalesce(bool_or(e.amount > 0 AND e.occurred_on >= $2), false))
		FROM users WHERE id = $1`, userID, since).Scan(&children, &saving)
	return children, saving, err
}
