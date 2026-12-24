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

// overview is the answer to "where do I stand, and where did it go?".
type overview struct {
	Period     period.Period       `json:"period"`
	TotalMoney int64               `json:"total_money"`
	TotalDebt  int64               `json:"total_debt"` // what is owed, so not negative
	Net        int64               `json:"net"`
	Summary    analysis.Summary    `json:"summary"`
	Unrecorded analysis.Unrecorded `json:"unrecorded"`
	Attention  []attention         `json:"attention"`
}

// attention is something the user may want to do.
type attention struct {
	Type      string `json:"type"` // "reconcile"
	AccountID string `json:"account_id"`
}

func (s *Service) overview(c *gin.Context) {
	out, err := s.overviewAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) overviewAt(ctx context.Context, userID string, now time.Time) (*overview, error) {
	// One snapshot, so the totals and the summary speak of the same moment.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var startDay int
	var zone string
	err = tx.QueryRowContext(ctx, `SELECT period_start_day, timezone FROM users WHERE id = $1`, userID).Scan(&startDay, &zone)
	if err != nil {
		return nil, err
	}
	today, err := period.DateIn(now, zone)
	if err != nil {
		return nil, err
	}
	out := &overview{Period: period.Containing(today, startDay), Attention: []attention{}}

	// What the user put away in the archive is not on the screen either.
	wallets, err := accounts.query(ctx, tx, "AND archived_at IS NULL ORDER BY sort_order, created_at, id", userID)
	if err != nil {
		return nil, err
	}
	for _, w := range wallets {
		if w.Fields.isDebt() {
			out.TotalDebt += max(0, -w.Fields.balance())
			continue
		}
		out.TotalMoney += w.Fields.balance()
		known, err := w.Fields.lastKnown(zone)
		if err != nil {
			return nil, err
		}
		if known.Before(out.Period.Start) {
			out.Attention = append(out.Attention, attention{Type: "reconcile", AccountID: w.ID})
		}
	}
	out.Net = out.TotalMoney - out.TotalDebt

	recorded, err := within(ctx, tx, userID, out.Period, zone)
	if err != nil {
		return nil, err
	}
	out.Summary, out.Unrecorded = analysis.Summarize(recorded)
	return out, nil
}

// lastKnown is the last day on which the user filled in the real balance.
func (a account) lastKnown(zone string) (time.Time, error) {
	opened, err := time.Parse(time.DateOnly, a.OpeningDate)
	if err != nil || a.ReconciledAt == "" {
		return opened, err
	}
	at, err := time.Parse(time.RFC3339, a.ReconciledAt)
	if err != nil {
		return opened, err
	}
	compared, err := period.DateIn(at, zone)
	if compared.Before(opened) {
		return opened, err
	}
	return compared, err
}

func within(ctx context.Context, q querier, userID string, p period.Period, zone string) ([]analysis.Transaction, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.type, t.amount, t.fee, coalesce(c.bucket, ''), a.role, a.counts_as_need,
			coalesce(b.role, ''), coalesce(b.counts_as_need, false)
		FROM transactions t
		JOIN accounts a ON a.user_id = t.user_id AND a.id = t.account_id
		LEFT JOIN accounts b ON b.user_id = t.user_id AND b.id = t.to_account_id
		LEFT JOIN categories c ON c.user_id = t.user_id AND c.id = t.category_id
		WHERE t.user_id = $1 AND t.deleted_at IS NULL
			AND t.occurred_at >= $2::date::timestamp AT TIME ZONE $4
			AND t.occurred_at < ($3::date + 1)::timestamp AT TIME ZONE $4`,
		userID, p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly), zone)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []analysis.Transaction
	for rows.Next() {
		var t analysis.Transaction
		if err := rows.Scan(&t.Type, &t.Amount, &t.Fee, &t.Bucket, &t.From.Role, &t.From.CountsAsNeed,
			&t.To.Role, &t.To.CountsAsNeed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
