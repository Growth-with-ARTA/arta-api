package ledger

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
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
	Periods int                  `json:"periods"` // how many the average income is of, at most 3
	Summary analysis.Summary     `json:"summary"` // what was recorded so far; the plan is for the whole period
	Plan    *analysis.Allocation `json:"plan"`    // null while the needs are not known or without any income
}

func (s *Service) allocation(c *gin.Context) {
	out, err := s.allocationAt(c.Request.Context(), auth.UserID(c), time.Now())
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) allocationAt(ctx context.Context, userID string, now time.Time) (*allocation, error) {
	var out *allocation
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		m, err := meansAt(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		out = &allocation{m.period, len(m.base.incomes), m.Now, analysis.Allocate(m.at, m.Means)}
		return nil
	})
	return out, err
}

// means is what a plan divides, with where it came from.
type means struct {
	analysis.Means
	period  period.Period
	today   time.Time
	zone    string
	base    baseline
	at      analysis.Standing
	wallets []row[account]
	daily   int64 // in the wallets for every day, all of it
	ahead   int64 // the part of daily that is for a later period
}

func meansAt(ctx context.Context, tx *sql.Tx, userID string, now time.Time) (*means, error) {
	m := &means{}
	var err error
	if m.period, m.today, m.zone, err = periodAt(ctx, tx, userID, now); err != nil {
		return nil, err
	}
	recorded, err := within(ctx, tx, userID, m.period, m.zone)
	if err != nil {
		return nil, err
	}
	if m.wallets, err = accounts.query(ctx, tx, "AND archived_at IS NULL", userID); err != nil {
		return nil, err
	}
	m.Now, _ = analysis.Summarize(recorded)
	if m.base, err = baselineAt(ctx, tx, userID, m.period, m.zone, m.Now, m.wallets); err != nil {
		return nil, err
	}
	m.Income, m.Needs = m.base.income, m.base.needs
	if m.at, _, err = standing(ctx, tx, userID, m.period, m.base, m.wallets); err != nil {
		return nil, err
	}
	moved, err := movedOnDebts(ctx, tx, userID, m.period, m.zone)
	if err != nil {
		return nil, err
	}
	for _, w := range m.wallets {
		a := w.Fields
		if a.Role == analysis.RoleDaily {
			m.daily += a.balance()
		}
		if !a.isDebt() {
			continue
		}
		d := analysis.Debt{ID: w.ID, Owed: a.owed(), Installment: m.base.payments[w.ID],
			CountsAsNeed: a.CountsAsNeed, Mortgage: a.DebtType == "mortgage",
			Paid: moved[w.ID].paid, Bought: moved[w.ID].bought}
		if d.Installment == 0 && !a.CountsAsNeed && !a.PaidInFull && slices.Contains(billed, a.DebtType) {
			d.Bill = max(0, d.Paid-d.Bought-a.balance())
		}
		if a.PaidInFull {
			m.Cash -= a.owed()
		} else {
			m.Debts = append(m.Debts, d)
		}
		switch {
		case a.CountsAsNeed:
		case a.PaidInFull:
			// Its spending counted already, so paying it is no saving either.
			m.Charged += d.Bought - d.Paid
		default:
			m.Charged += d.Charged()
		}
	}
	if m.ahead, err = incomeAhead(ctx, tx, userID, m.period, m.zone); err != nil {
		return nil, err
	}
	m.Cash += m.daily - m.ahead
	listed, _, err := goalsAt(ctx, tx, userID, m.today, m.period, m.base, m.at.Emergency, m.at.Buffer)
	if err != nil {
		return nil, err
	}
	for _, g := range listed {
		if g.fields.Status == "active" && g.fields.Kind != goalEmergency {
			m.Goals = append(m.Goals, analysis.Goal{ID: g.GoalID, Priority: g.fields.Priority,
				Left: max(0, *g.Target-g.Saved), PerPeriod: g.PerPeriod})
		}
	}
	return m, nil
}

// billed are the kinds of debt that ask for everything at once, unless the user
// has a recurring transaction for an installment.
var billed = []string{"credit_card", "paylater", "online_loan"}

// moves is what went to a debt and what was bought on it.
type moves struct{ paid, bought int64 }

// movedOnDebts is what happened on each debt since p began. An adjustment does
// not count: it corrects what was owed already.
func movedOnDebts(ctx context.Context, q querier, userID string, p period.Period, zone string) (map[string]moves, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id,
			coalesce(sum(t.amount) FILTER (WHERE t.to_account_id = a.id OR t.type = 'income'), 0)::bigint,
			coalesce(sum(t.amount + t.fee) FILTER (WHERE t.account_id = a.id AND t.type <> 'income'), 0)::bigint
		FROM accounts a
		JOIN transactions t ON t.user_id = a.user_id AND a.id IN (t.account_id, t.to_account_id)
		WHERE a.user_id = $1 AND a.kind = 'debt' AND t.deleted_at IS NULL AND NOT t.skip_balance
			AND t.type <> 'adjustment' AND t.occurred_at >= $3::date::timestamp AT TIME ZONE $2
		GROUP BY a.id`, userID, zone, p.Start.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]moves{}
	for rows.Next() {
		var id string
		var m moves
		if err := rows.Scan(&id, &m.paid, &m.bought); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

// incomeAhead is the daily money that arrived already but is for a period after p.
func incomeAhead(ctx context.Context, q querier, userID string, p period.Period, zone string) (ahead int64, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT coalesce(sum(t.amount), 0)::bigint
		FROM transactions t
		JOIN accounts a ON a.user_id = t.user_id AND a.id = t.account_id
		WHERE t.user_id = $1 AND t.deleted_at IS NULL AND NOT t.skip_balance AND t.counts_on > $3::date
			AND a.role = 'daily' AND a.archived_at IS NULL
			AND t.occurred_at >= ($3::date - $4::int)::timestamp AT TIME ZONE $2`,
		userID, zone, p.End.Format(time.DateOnly), maxAhead).Scan(&ahead)
	return ahead, err
}
