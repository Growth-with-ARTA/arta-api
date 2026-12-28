package ledger

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/analysis"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

// The kind of the one goal whose target is worked out.
const goalEmergency = "emergency"

type goalInput struct {
	Name         *string `json:"name"`
	Kind         *string `json:"kind"`
	TargetAmount *int64  `json:"target_amount"`
	Deadline     *string `json:"deadline"`
	Priority     *int    `json:"priority"`
	Status       *string `json:"status"`
	Purpose      *string `json:"purpose"`
	Current      *string `json:"current"`
}

type goal struct {
	Name, Kind   string
	TargetAmount int64  // 0 for the emergency fund, whose target is worked out
	Deadline     string // "" without one
	Priority     int
	Status       string
	SortOrder    int // 0 until the user ordered the goals; see orderGoals
	Purpose      string
	Current      string // what is used now
}

var goals = table[goalInput, goal]{
	name:     "goals",
	unsorted: true, // most have no order of their own
	columns: `name, kind, coalesce(target_amount, 0), coalesce(to_char(deadline, 'YYYY-MM-DD'), ''), priority, status,
		coalesce(goals.sort_order, 0), purpose, current`,
	scan: func(g *goal) []any {
		return []any{&g.Name, &g.Kind, &g.TargetAmount, &g.Deadline, &g.Priority, &g.Status, &g.SortOrder, &g.Purpose, &g.Current}
	},
	apply: func(in goalInput, g *goal, isNew bool) {
		if isNew {
			g.Kind, g.Priority, g.Status = "general", 2, "active"
			if in.Kind != nil && *in.Kind == goalEmergency {
				g.Priority = 1
			}
		}
		putTrimmed(&g.Name, in.Name)
		put(&g.Kind, in.Kind)
		put(&g.TargetAmount, in.TargetAmount)
		put(&g.Deadline, in.Deadline)
		put(&g.Priority, in.Priority)
		put(&g.Status, in.Status)
		putTrimmed(&g.Purpose, in.Purpose)
		putTrimmed(&g.Current, in.Current)
	},
	check: checkGoal,
	values: func(g goal) ([]string, []any) {
		var target any
		if g.TargetAmount != 0 {
			target = g.TargetAmount
		}
		return []string{"name", "kind", "target_amount", "deadline", "priority", "status", "purpose", "current"},
			[]any{g.Name, g.Kind, target, orNull(g.Deadline), g.Priority, g.Status, g.Purpose, g.Current}
	},
	render: func(r row[goal]) any {
		g := r.Fields
		out := map[string]any{
			"id": r.ID, "version": r.Version, "name": g.Name, "kind": g.Kind,
			"target_amount": nil, "deadline": orNull(g.Deadline),
			"priority": g.Priority, "status": g.Status, "sort_order": nil,
			"purpose": g.Purpose, "current": g.Current,
		}
		if g.TargetAmount != 0 {
			out["target_amount"] = g.TargetAmount
		}
		if g.SortOrder != 0 {
			out["sort_order"] = g.SortOrder
		}
		return out
	},
}

func checkGoal(g goal, before *goal) map[string]string {
	fields := map[string]string{}
	if message := checkName(g.Name); message != "" {
		fields["name"] = message
	}
	for field, text := range map[string]string{"purpose": g.Purpose, "current": g.Current} {
		if message := checkText(text, 200); message != "" {
			fields[field] = message
		}
	}
	switch g.Kind {
	case "general", "education":
		checkAmount(fields, "target_amount", g.TargetAmount)
	case goalEmergency:
		if g.TargetAmount != 0 {
			fields["target_amount"] = "Target dana darurat dihitung ARTA."
		}
	default:
		fields["kind"] = "Pilih jenis tujuannya."
	}
	if before != nil && before.Kind != g.Kind {
		fields["kind"] = "Jenis tujuan tidak bisa diubah. Buat tujuan baru."
	}
	if g.Deadline != "" {
		if day, err := time.Parse(time.DateOnly, g.Deadline); err != nil || day.Year() < 2000 || day.Year() > 2100 {
			fields["deadline"] = "Tulis tanggal seperti 2027-06-30."
		}
	}
	if g.Priority < 1 || g.Priority > 3 {
		fields["priority"] = "Pilih keamanan, penting, atau keinginan."
	} else if g.Kind == goalEmergency && g.Priority != 1 {
		fields["priority"] = "Dana darurat selalu di prioritas keamanan."
	}
	switch g.Status {
	case "active", "achieved", "paused", "archived":
	default:
		fields["status"] = "Pilih aktif, tercapai, ditunda, atau diarsipkan."
	}
	return fields
}

type goalEntryInput struct {
	GoalID        *string `json:"goal_id"`
	Amount        *int64  `json:"amount"`
	TransactionID *string `json:"transaction_id"`
	OccurredOn    *string `json:"occurred_on"`
	Note          *string `json:"note"`
	Deleted       *bool   `json:"deleted"`
}

type goalEntry struct {
	GoalID        string
	Amount        int64  // negative when it was taken out again
	TransactionID string // "" when no money moved
	OccurredOn    string
	Note          string
	Deleted       bool
}

var goalEntries = table[goalEntryInput, goalEntry]{
	name:     "goal_entries",
	unsorted: true,
	columns: `goal_id, amount, coalesce(transaction_id::text, ''), to_char(occurred_on, 'YYYY-MM-DD'), note,
		deleted_at IS NOT NULL`,
	scan: func(e *goalEntry) []any {
		return []any{&e.GoalID, &e.Amount, &e.TransactionID, &e.OccurredOn, &e.Note, &e.Deleted}
	},
	apply: func(in goalEntryInput, e *goalEntry, _ bool) {
		putID(&e.GoalID, in.GoalID)
		put(&e.Amount, in.Amount)
		putID(&e.TransactionID, in.TransactionID)
		put(&e.OccurredOn, in.OccurredOn)
		putTrimmed(&e.Note, in.Note)
		put(&e.Deleted, in.Deleted)
	},
	check: checkGoalEntry,
	link:  linkGoalEntry,
	values: func(e goalEntry) ([]string, []any) {
		return []string{"goal_id", "amount", "transaction_id", "occurred_on", "note", "deleted_at"},
			[]any{e.GoalID, e.Amount, orNull(e.TransactionID), e.OccurredOn, e.Note, nowIf(e.Deleted)}
	},
	render: func(r row[goalEntry]) any {
		e := r.Fields
		return map[string]any{
			"id": r.ID, "version": r.Version, "goal_id": e.GoalID, "amount": e.Amount,
			"transaction_id": orNull(e.TransactionID), "occurred_on": e.OccurredOn, "note": e.Note, "deleted": e.Deleted,
		}
	},
}

func checkGoalEntry(e goalEntry, before *goalEntry) map[string]string {
	fields := map[string]string{}
	if uuid.Validate(e.GoalID) != nil {
		fields["goal_id"] = "Pilih tujuannya."
	}
	if e.TransactionID != "" && uuid.Validate(e.TransactionID) != nil {
		fields["transaction_id"] = "Transaksinya tidak ditemukan."
	}
	if before != nil && (before.GoalID != e.GoalID || before.TransactionID != e.TransactionID) {
		fields["goal_id"] = "Tujuan dan transaksinya tidak bisa diubah. Hapus, lalu catat yang baru."
	}
	checkAmount(fields, "amount", max(e.Amount, -e.Amount))
	if message := checkText(e.Note, 500); message != "" {
		fields["note"] = message
	}
	day, err := time.Parse(time.DateOnly, e.OccurredOn)
	switch {
	case err != nil || day.Year() < 2000:
		fields["occurred_on"] = "Tulis tanggal seperti 2026-12-24."
	// One day of slack for a phone in another time zone.
	case day.After(time.Now().AddDate(0, 0, 1)):
		fields["occurred_on"] = "Tanggalnya tidak boleh di masa depan."
	}
	return fields
}

func linkGoalEntry(ctx context.Context, tx *sql.Tx, userID, _ string, e goalEntry, before *goalEntry) error {
	if e.Deleted && before != nil {
		return nil
	}
	var kind string
	err := tx.QueryRowContext(ctx, `SELECT kind FROM goals WHERE user_id = $1 AND id = $2`, userID, e.GoalID).Scan(&kind)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return httpx.Invalid(map[string]string{"goal_id": "Tujuan ini tidak ditemukan."})
	case err != nil:
		return err
	case kind == goalEmergency:
		return httpx.Invalid(map[string]string{"goal_id": "Dana darurat dihitung dari saldo dompetnya."})
	}
	if e.TransactionID == "" {
		return nil
	}
	var amount int64
	err = tx.QueryRowContext(ctx, `SELECT type, amount FROM transactions WHERE user_id = $1 AND id = $2`,
		userID, e.TransactionID).Scan(&kind, &amount)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && kind == adjustment:
		return httpx.Invalid(map[string]string{"transaction_id": "Transaksinya tidak ditemukan."})
	case err != nil:
		return err
	case amount != max(e.Amount, -e.Amount):
		return httpx.Invalid(map[string]string{"amount": "Nominalnya harus sama dengan transaksinya."})
	}
	return nil
}

// followTransaction gives the entry of a transaction its new amount. That is no
// edit of the entry, so the version stays.
func followTransaction(ctx context.Context, tx *sql.Tx, userID, id string, amount int64) error {
	entries, err := goalEntries.query(ctx, tx, "AND transaction_id = $2", userID, id)
	if err != nil {
		return err
	}
	for _, e := range entries {
		seq, err := nextSeq(ctx, tx, userID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE goal_entries SET amount = sign(amount) * $3, change_seq = $4
			WHERE user_id = $1 AND id = $2`, userID, e.ID, amount, seq); err != nil {
			return err
		}
	}
	return nil
}

// goalFigures is how far a goal is.
type goalFigures struct {
	GoalID string `json:"goal_id"`
	analysis.Progress

	fields goal
}

// emergencyFigures is where the target of the emergency fund comes from.
type emergencyFigures struct {
	Multiplier int    `json:"multiplier"`
	Basis      string `json:"basis"`   // "expense" or "income"
	Average    *int64 `json:"average"` // per period; null before anything is known
	Periods    int    `json:"periods"` // how many it is the average of, at most 3
}

// target is how large the fund should be; null before anything is known.
func (f emergencyFigures) target() *int64 {
	if f.Average == nil {
		return nil
	}
	total := int64(f.Multiplier) * *f.Average
	return &total
}

// goalsAt lists the goals in the order the user should see them. The two
// balances are those of the wallets with that role.
func goalsAt(ctx context.Context, q querier, userID string, today time.Time, current period.Period, zone string,
	emergencyBalance, bufferBalance int64) ([]goalFigures, *emergencyFigures, error) {
	rows, err := goals.query(ctx, q, `AND status <> 'archived'
		ORDER BY priority, sort_order NULLS LAST, deadline NULLS LAST, created_at, id`, userID)
	if err != nil {
		return nil, nil, err
	}
	saved, err := savedPerGoal(ctx, q, userID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]goalFigures, len(rows))
	var fund *emergencyFigures
	for i, r := range rows {
		g := r.Fields
		have, target := saved[r.ID], &g.TargetAmount
		if g.Kind == goalEmergency {
			if fund, err = emergencyTarget(ctx, q, userID, current, zone); err != nil {
				return nil, nil, err
			}
			have, target = analysis.EmergencyFund(emergencyBalance, bufferBalance), fund.target()
		}
		var left *int
		if g.Deadline != "" && g.Status == "active" {
			day, err := time.Parse(time.DateOnly, g.Deadline)
			if err != nil {
				return nil, nil, err
			}
			n := 0
			if !day.Before(today) {
				n = current.Until(day)
			}
			left = &n
		}
		out[i] = goalFigures{GoalID: r.ID, Progress: analysis.NewProgress(have, target, left), fields: g}
	}
	return out, fund, nil
}

// savedPerGoal leaves out what belongs to a deleted transaction; it counts
// again when the transaction comes back.
func savedPerGoal(ctx context.Context, q querier, userID string) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT e.goal_id, sum(e.amount)::bigint
		FROM goal_entries e
		LEFT JOIN transactions t ON t.user_id = e.user_id AND t.id = e.transaction_id
		WHERE e.user_id = $1 AND e.deleted_at IS NULL AND t.deleted_at IS NULL
		GROUP BY e.goal_id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var amount int64
		if err := rows.Scan(&id, &amount); err != nil {
			return nil, err
		}
		out[id] = amount
	}
	return out, rows.Err()
}

func emergencyTarget(ctx context.Context, q querier, userID string, current period.Period, zone string) (*emergencyFigures, error) {
	var out emergencyFigures
	var married, children, supports bool
	var employment string
	var chosen sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT coalesce(marital_status = 'married', false), coalesce(has_children, false),
			coalesce(supports_others, false), coalesce(employment, ''), emergency_multiplier, emergency_basis FROM users WHERE id = $1`, userID).
		Scan(&married, &children, &supports, &employment, &chosen, &out.Basis)
	if err != nil {
		return nil, err
	}
	out.Multiplier = analysis.EmergencyMultiplier(married, children, supports, employment)
	if chosen.Valid {
		out.Multiplier = int(chosen.Int64)
	}
	closed, err := closedPeriods(ctx, q, userID, current, zone)
	if err != nil {
		return nil, err
	}
	var sum int64
	for _, s := range closed {
		if out.Basis == "income" {
			sum += s.Income
		} else {
			sum += s.Needs.Amount
		}
	}
	out.Periods = len(closed)
	// An average of nothing says nothing about how much is needed.
	if n := int64(len(closed)); n > 0 && sum >= n {
		average := sum / n
		out.Average = &average
	}
	return &out, nil
}

// closedPeriods summarizes the last three periods that ended, but none from
// before the first transaction. What was added for the past does not count as
// the first: the periods after it would look empty.
func closedPeriods(ctx context.Context, q querier, userID string, current period.Period, zone string) ([]analysis.Summary, error) {
	var first sql.NullTime
	err := q.QueryRowContext(ctx, `SELECT (min(occurred_at) AT TIME ZONE $2)::date FROM transactions
		WHERE user_id = $1 AND deleted_at IS NULL AND NOT skip_balance`, userID, zone).Scan(&first)
	if err != nil || !first.Valid {
		return nil, err
	}
	var out []analysis.Summary
	for p := current.Previous(); len(out) < 3 && !p.End.Before(first.Time); p = p.Previous() {
		recorded, err := within(ctx, q, userID, p, zone)
		if err != nil {
			return nil, err
		}
		s, _ := analysis.Summarize(recorded)
		out = append(out, s)
	}
	return out, nil
}

func (s *Service) listGoals(c *gin.Context) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	items := []any{}
	now, err := s.overviewAt(ctx, userID, time.Now())
	if err == nil {
		for _, f := range now.Goals {
			var item any
			if item, err = get(ctx, s, goals, userID, f.GoalID); err != nil {
				break
			}
			out := item.(map[string]any)
			out["saved"], out["target"], out["percent"] = f.Saved, f.Target, f.Percent
			out["periods_left"], out["per_period"] = f.PeriodsLeft, f.PerPeriod
			items = append(items, out)
		}
	}
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

type orderInput struct {
	IDs []string `json:"ids"`
}

// orderGoals puts the goals in the order of the list; those left out come after
// them. An order is no edit of a goal, so the versions stay.
func (s *Service) orderGoals(c *gin.Context, in orderInput) (int, any, error) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	wanted := map[string]int{}
	for i, id := range in.IDs {
		parsed, err := uuid.Parse(id)
		if err != nil || wanted[parsed.String()] != 0 {
			return 0, nil, httpx.Invalid(map[string]string{"ids": "Isi dengan id tujuan, masing-masing sekali."})
		}
		wanted[parsed.String()] = i + 1
	}
	err := s.write(ctx, userID, func(tx *sql.Tx) error {
		rows, err := goals.query(ctx, tx, "ORDER BY id", userID)
		if err != nil {
			return err
		}
		found := 0
		for _, r := range rows {
			place := wanted[r.ID]
			if place != 0 {
				found++
			}
			if place == r.Fields.SortOrder {
				continue
			}
			seq, err := nextSeq(ctx, tx, userID)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE goals SET sort_order = nullif($3, 0), change_seq = $4
				WHERE user_id = $1 AND id = $2`, userID, r.ID, place, seq); err != nil {
				return err
			}
		}
		if found != len(wanted) {
			return httpx.Invalid(map[string]string{"ids": "Ada tujuan yang tidak ditemukan."})
		}
		return nil
	})
	return http.StatusNoContent, nil, err
}
