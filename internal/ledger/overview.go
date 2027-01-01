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
	"arta-api/internal/market"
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
	Budgets    []budgetFigures     `json:"budgets"`
	Goals      []goalFigures       `json:"goals"`     // in the order to show
	Emergency  *emergencyFigures   `json:"emergency"` // null without that goal
	Wishes     *wishFigures        `json:"wishes"`
	Attention  []attention         `json:"attention"`
	Market     *market.Prices      `json:"market"` // null until the source answered

	zone    string
	base    baseline
	perRole map[string]int64 // the money in the active wallets
}

// attention is something the user may want to do.
type attention struct {
	Type        string `json:"type"` // "recurring", "budget", "reconcile" or "wish"
	RecurringID string `json:"recurring_id,omitempty"`
	BudgetID    string `json:"budget_id,omitempty"`
	AccountID   string `json:"account_id,omitempty"`
	WishID      string `json:"wish_id,omitempty"`
}

func (s *Service) overview(c *gin.Context) {
	out, err := s.overviewAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) overviewAt(ctx context.Context, userID string, now time.Time) (*overview, error) {
	var out *overview
	err := s.snapshot(ctx, func(tx *sql.Tx) (err error) {
		out, err = s.overviewIn(ctx, tx, userID, now)
		return err
	})
	return out, err
}

// snapshot lets everything that read asks for speak of the same moment.
func (s *Service) snapshot(ctx context.Context, read func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return read(tx)
}

// periodAt returns the running period of the user, and today in their time zone.
func periodAt(ctx context.Context, q querier, userID string, now time.Time) (p period.Period, today time.Time, zone string, err error) {
	var startDay int
	err = q.QueryRowContext(ctx, `SELECT period_start_day, timezone FROM users WHERE id = $1`, userID).Scan(&startDay, &zone)
	if err != nil {
		return p, today, zone, err
	}
	today, err = period.DateIn(now, zone)
	return period.Containing(today, startDay), today, zone, err
}

func (s *Service) overviewIn(ctx context.Context, tx *sql.Tx, userID string, now time.Time) (*overview, error) {
	current, today, zone, err := periodAt(ctx, tx, userID, now)
	if err != nil {
		return nil, err
	}
	out := &overview{Period: current, Attention: []attention{},
		Market: s.prices(), zone: zone, perRole: map[string]int64{}}

	due, err := dueOn(ctx, tx, userID, today)
	if err != nil {
		return nil, err
	}
	for _, r := range due {
		out.Attention = append(out.Attention, attention{Type: "recurring", RecurringID: r.ID})
	}

	recorded, err := within(ctx, tx, userID, out.Period, zone)
	if err != nil {
		return nil, err
	}
	out.Summary, out.Unrecorded = analysis.Summarize(recorded)
	if out.Budgets, err = budgetsIn(ctx, tx, userID, recorded, out.Summary); err != nil {
		return nil, err
	}
	for _, b := range out.Budgets {
		if b.Status == "over" {
			out.Attention = append(out.Attention, attention{Type: "budget", BudgetID: b.BudgetID})
		}
	}

	// What the user put away in the archive is not on the screen either.
	wallets, err := accounts.query(ctx, tx, "AND archived_at IS NULL ORDER BY sort_order, created_at, id", userID)
	if err != nil {
		return nil, err
	}
	if out.base, err = baselineAt(ctx, tx, userID, out.Period, zone, out.Summary, wallets); err != nil {
		return nil, err
	}
	if out.Wishes, err = wishesAt(ctx, tx, userID, today, out.base.income.Amount); err != nil {
		return nil, err
	}
	for _, w := range out.Wishes.Waiting {
		if w.due {
			out.Attention = append(out.Attention, attention{Type: "wish", WishID: w.WishID})
		}
	}

	for _, w := range wallets {
		if w.Fields.isDebt() {
			out.TotalDebt += w.Fields.owed()
			continue
		}
		out.TotalMoney += w.Fields.balance()
		out.perRole[w.Fields.Role] += w.Fields.balance()
		known, err := w.Fields.lastKnown(zone)
		if err != nil {
			return nil, err
		}
		if known.Before(out.Period.Start) {
			out.Attention = append(out.Attention, attention{Type: "reconcile", AccountID: w.ID})
		}
	}
	out.Net = out.TotalMoney - out.TotalDebt
	out.Goals, out.Emergency, err = goalsAt(ctx, tx, userID, today, out.Period, out.base, out.perRole[analysis.RoleEmergency], out.perRole[analysis.RoleBuffer])
	return out, err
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

// countedDay is the day on which a transaction counts, where the user lives.
// Everything about a period goes by it, and everything about a balance does not.
const countedDay = `coalesce(counts_on, (occurred_at AT TIME ZONE $2)::date)`

// within returns the transactions that count in a period, the newest first.
func within(ctx context.Context, q querier, userID string, p period.Period, zone string) ([]analysis.Transaction, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.type, t.amount, t.fee, coalesce(c.bucket, ''), coalesce(t.category_id::text, ''), t.merchant, a.role, a.counts_as_need,
			coalesce(b.role, ''), coalesce(b.counts_as_need, false), coalesce(c.type, ''), coalesce(c.name, ''), r.id IS NOT NULL
		FROM transactions t
		JOIN accounts a ON a.user_id = t.user_id AND a.id = t.account_id
		LEFT JOIN recurring r ON r.user_id = t.user_id AND r.id = t.recurring_id AND r.deleted_at IS NULL
		LEFT JOIN accounts b ON b.user_id = t.user_id AND b.id = t.to_account_id
		LEFT JOIN categories c ON c.user_id = t.user_id AND c.id = t.category_id
		WHERE t.user_id = $1 AND t.deleted_at IS NULL
			-- Wide enough for an income that counts later, and narrow for the index.
			AND t.occurred_at >= ($3::date - $5::int)::timestamp AT TIME ZONE $2
			AND t.occurred_at < ($4::date + 1)::timestamp AT TIME ZONE $2
			AND `+countedDay+` BETWEEN $3 AND $4
		ORDER BY t.occurred_at DESC, t.id`,
		userID, zone, p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly), maxAhead)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []analysis.Transaction
	for rows.Next() {
		var t analysis.Transaction
		var c category
		if err := rows.Scan(&t.Type, &t.Amount, &t.Fee, &t.Bucket, &t.CategoryID, &t.Merchant, &t.From.Role, &t.From.CountsAsNeed,
			&t.To.Role, &t.To.CountsAsNeed, &c.Type, &c.Name, &t.Recurring); err != nil {
			return nil, err
		}
		t.Salary, t.Daily = c.isSalary(), c.isDaily()
		out = append(out, t)
	}
	return out, rows.Err()
}
