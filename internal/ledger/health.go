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

type health struct {
	Period period.Period `json:"period"` // of the surplus and the completeness
	analysis.Health
}

func (s *Service) health(c *gin.Context) {
	out, err := s.healthAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) healthAt(ctx context.Context, userID string, now time.Time) (*health, error) {
	var out *health
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		o, err := s.overviewIn(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		closed, err := closedPeriods(ctx, tx, userID, o.Period, o.zone)
		if err != nil {
			return err
		}
		fixed, err := obligations(ctx, tx, userID)
		if err != nil {
			return err
		}
		toReconcile := 0
		for _, a := range o.Attention {
			if a.Type == "reconcile" {
				toReconcile++
			}
		}
		saved := analysis.EmergencyFund(o.perRole["emergency"], o.perRole["buffer"])
		out = &health{o.Period, analysis.NewHealth(o.Summary, o.Unrecorded, toReconcile, closed, saved, fixed)}
		return nil
	})
	return out, err
}

// obligations adds up the recurring needs and debt payments per period. A card
// that is always paid in full only repeats spending that was counted already.
func obligations(ctx context.Context, q querier, userID string) (int64, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT r.amount + r.fee, r.unit, r.every
		FROM recurring r
		LEFT JOIN categories c ON c.user_id = r.user_id AND c.id = r.category_id
		LEFT JOIN accounts a ON a.user_id = r.user_id AND a.id = r.to_account_id
		WHERE r.user_id = $1 AND r.deleted_at IS NULL
			AND (c.bucket = 'needs' OR (a.kind = 'debt' AND NOT a.paid_in_full))`, userID)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var sum int64
	for rows.Next() {
		var amount int64
		var unit string
		var every int
		if err := rows.Scan(&amount, &unit, &every); err != nil {
			return 0, err
		}
		sum += analysis.PerPeriod(amount, unit, every)
	}
	return sum, rows.Err()
}
