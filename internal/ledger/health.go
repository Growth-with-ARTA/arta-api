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
		fixed, payments, err := obligations(ctx, tx, userID)
		if err != nil {
			return err
		}
		for _, amount := range payments {
			fixed += amount
		}
		toReconcile := 0
		for _, a := range o.Attention {
			if a.Type == "reconcile" {
				toReconcile++
			}
		}
		saved := analysis.EmergencyFund(o.perRole[analysis.RoleEmergency], o.perRole[analysis.RoleBuffer])
		out = &health{o.Period, analysis.NewHealth(o.Summary, o.Unrecorded, toReconcile, closed, saved, fixed)}
		return nil
	})
	return out, err
}

// obligations adds up what comes back every period: the needs, with every fee,
// and the payments on each debt. A card that is always paid in full only
// repeats spending that was counted already.
func obligations(ctx context.Context, q querier, userID string) (needs int64, payments map[string]int64, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT r.amount, r.fee, r.unit, r.every, coalesce(a.id::text, '')
		FROM recurring r
		LEFT JOIN categories c ON c.user_id = r.user_id AND c.id = r.category_id
		LEFT JOIN accounts a ON a.user_id = r.user_id AND a.id = r.to_account_id
		WHERE r.user_id = $1 AND r.deleted_at IS NULL
			AND (c.bucket = 'needs' OR (a.kind = 'debt' AND NOT a.paid_in_full))`, userID)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = rows.Close() }()
	payments = map[string]int64{}
	for rows.Next() {
		var amount, fee int64
		var unit, debt string
		var every int
		if err := rows.Scan(&amount, &fee, &unit, &every, &debt); err != nil {
			return 0, nil, err
		}
		all := analysis.PerPeriod(amount+fee, unit, every)
		if debt != "" {
			payment := analysis.PerPeriod(amount, unit, every)
			payments[debt] += payment
			all -= payment
		}
		needs += all
	}
	return needs, payments, rows.Err()
}
