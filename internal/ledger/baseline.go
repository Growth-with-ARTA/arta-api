package ledger

import (
	"context"
	"database/sql"
	"time"

	"arta-api/internal/analysis"
	"arta-api/internal/period"
)

// baseline is what a period of the user brings in and needs, worked out once so
// that no two screens plan with different numbers.
type baseline struct {
	history
	income   analysis.IncomeEstimate
	needs    *analysis.NeedsEstimate // null until the user can be told
	fixed    int64                   // what comes back every period, without the payments of debts
	payments map[string]int64        // on each debt
}

// baselineAt works it out for the running period, whose summary is now.
func baselineAt(ctx context.Context, q querier, userID string, current period.Period, zone string, now analysis.Summary,
	wallets []row[account]) (b baseline, err error) {
	if b.history, err = historyAt(ctx, q, userID, current, zone); err != nil {
		return b, err
	}
	if b.fixed, b.payments, err = obligations(ctx, q, userID); err != nil {
		return b, err
	}
	recurring := b.fixed
	for _, w := range wallets {
		if a := w.Fields; a.isDebt() && a.CountsAsNeed && !a.PaidInFull {
			recurring += min(a.owed(), b.payments[w.ID])
		}
	}
	var living sql.Null[int64]
	if err = q.QueryRowContext(ctx, `SELECT living_cost FROM users WHERE id = $1`, userID).Scan(&living); err != nil {
		return b, err
	}
	var said *int64
	if living.Valid {
		said = &living.V
	}
	b.income = analysis.EstimateIncome(now, b.incomes)
	b.needs = analysis.EstimateNeeds(b.whole, recurring, said)
	return b, nil
}

// history is what the last three periods that ended say.
type history struct {
	closed  []analysis.Summary // none from before the first transaction
	whole   []analysis.Summary // those of closed that were recorded from their start
	incomes []int64            // of closed, and of earlier ones that had a salary
}

// historyAt does not take what was added for the past as the first transaction:
// the periods after it would look empty. A salary that was added for the past
// does say what the user earned.
func historyAt(ctx context.Context, q querier, userID string, current period.Period, zone string) (h history, err error) {
	first, err := firstRecorded(ctx, q, userID, zone)
	if err != nil {
		return h, err
	}
	p := current
	for range 3 {
		p = p.Previous()
		recorded, err := within(ctx, q, userID, p, zone)
		if err != nil {
			return h, err
		}
		s, _ := analysis.Summarize(recorded)
		counts := first != nil && !p.End.Before(*first)
		if counts {
			h.closed = append(h.closed, s)
			if !begunHalfway(*first, p) {
				h.whole = append(h.whole, s)
			}
		}
		if counts || s.Salary > 0 {
			h.incomes = append(h.incomes, s.Income)
		}
	}
	return h, nil
}

// firstRecorded is the day of the first transaction that was not added for the
// past, or null.
func firstRecorded(ctx context.Context, q querier, userID, zone string) (*time.Time, error) {
	var first sql.NullTime
	err := q.QueryRowContext(ctx, `SELECT min(`+countedDay+`) FROM transactions
		WHERE user_id = $1 AND deleted_at IS NULL AND NOT skip_balance`, userID, zone).Scan(&first)
	if err != nil || !first.Valid {
		return nil, err
	}
	return &first.Time, nil
}

// begunHalfway tells whether the first record came after the first tenth of p.
// What p adds up to is then less than what really happened.
func begunHalfway(first time.Time, p period.Period) bool {
	return first.After(p.Start.AddDate(0, 0, p.Days()/10))
}
