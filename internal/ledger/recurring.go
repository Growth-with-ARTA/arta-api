package ledger

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

type recurringInput struct {
	transactionInput
	Unit    *string `json:"unit"`
	Every   *int    `json:"every"`
	NextDue *string `json:"next_due"`
}

// recurring is a transaction that comes back. Its OccurredAt stays empty.
type recurring struct {
	transaction
	Unit      string
	Every     int
	AnchorDay int
	NextDue   string
}

var recurrings = table[recurringInput, recurring]{
	name:     "recurring",
	unsorted: true,
	columns: `type, account_id, coalesce(to_account_id::text, ''), amount, fee, coalesce(category_id::text, ''),
		merchant, note, unit, every, anchor_day, to_char(next_due, 'YYYY-MM-DD'), deleted_at IS NOT NULL`,
	scan: func(r *recurring) []any {
		return []any{&r.Type, &r.AccountID, &r.ToAccountID, &r.Amount, &r.Fee, &r.CategoryID,
			&r.Merchant, &r.Note, &r.Unit, &r.Every, &r.AnchorDay, &r.NextDue, &r.Deleted}
	},
	apply: func(in recurringInput, r *recurring, isNew bool) {
		in.OccurredAt, in.CountsOn = nil, nil
		transactions.apply(in.transactionInput, &r.transaction, isNew)
		put(&r.Unit, in.Unit)
		put(&r.Every, in.Every)
		// Only a new date moves the anchor: the 28th of February may stand for the 31st.
		if in.NextDue != nil && *in.NextDue != r.NextDue {
			r.NextDue = *in.NextDue
			if due, err := time.Parse(time.DateOnly, r.NextDue); err == nil {
				r.AnchorDay = due.Day()
			}
		}
	},
	check: checkRecurring,
	link: func(ctx context.Context, tx *sql.Tx, userID, _ string, r recurring, _ *recurring) error {
		if r.Deleted {
			return nil
		}
		due, err := time.Parse(time.DateOnly, r.NextDue)
		if err != nil {
			return err
		}
		fields, err := checkReferences(ctx, tx, userID, r.transaction, due)
		if message, early := fields["occurred_at"]; early {
			delete(fields, "occurred_at")
			fields["next_due"] = message
		}
		if err == nil && len(fields) > 0 {
			err = httpx.Invalid(fields)
		}
		return err
	},
	values: func(r recurring) ([]string, []any) {
		return []string{"type", "account_id", "to_account_id", "amount", "fee", "category_id", "merchant", "note",
				"unit", "every", "anchor_day", "next_due", "deleted_at"},
			[]any{r.Type, r.AccountID, orNull(r.ToAccountID), r.Amount, r.Fee, orNull(r.CategoryID), r.Merchant, r.Note,
				r.Unit, r.Every, r.AnchorDay, r.NextDue, nowIf(r.Deleted)}
	},
	render: func(r row[recurring]) any {
		f := r.Fields
		return map[string]any{
			"id": r.ID, "version": r.Version,
			"type": f.Type, "account_id": f.AccountID, "to_account_id": orNull(f.ToAccountID),
			"amount": f.Amount, "fee": f.Fee, "category_id": orNull(f.CategoryID),
			"merchant": f.Merchant, "note": f.Note,
			"unit": f.Unit, "every": f.Every, "next_due": f.NextDue, "deleted": f.Deleted,
		}
	},
}

func checkRecurring(r recurring, before *recurring) map[string]string {
	if before != nil && r.Deleted {
		same := r
		same.Deleted = before.Deleted
		if same == *before {
			return nil
		}
	}
	if before != nil && before.Type != r.Type {
		return map[string]string{"type": "Jenisnya tidak bisa diubah. Hapus, lalu buat yang baru."}
	}
	content := r.transaction
	content.OccurredAt = time.Now().UTC().Format(time.RFC3339)
	fields := checkTransaction(content, nil)
	if r.Type == adjustment {
		fields["type"] = "Pilih pemasukan, pengeluaran, atau transfer."
	}
	switch r.Unit {
	case "day", "week", "month":
	default:
		fields["unit"] = "Pilih hari, minggu, atau bulan."
	}
	if r.Every < 1 || r.Every > 365 {
		fields["every"] = "Isi 1 sampai 365."
	}
	if due, err := time.Parse(time.DateOnly, r.NextDue); err != nil || due.Year() < 2000 || due.Year() > 2100 {
		fields["next_due"] = "Tulis tanggal seperti 2026-12-25."
	}
	return fields
}

// today is the date the user has now.
func today(ctx context.Context, q querier, userID string, now time.Time) (day time.Time, zone string, err error) {
	if err = q.QueryRowContext(ctx, `SELECT timezone FROM users WHERE id = $1`, userID).Scan(&zone); err != nil {
		return day, zone, err
	}
	day, err = period.DateIn(now, zone)
	return day, zone, err
}

// dueOn lists what waits for the user on a day, the oldest first.
func dueOn(ctx context.Context, q querier, userID string, day time.Time) ([]row[recurring], error) {
	return recurrings.query(ctx, q, "AND deleted_at IS NULL AND next_due <= $2 ORDER BY next_due, created_at, id",
		userID, day.Format(time.DateOnly))
}

func (s *Service) listRecurring(c *gin.Context) {
	rows, err := recurrings.query(c.Request.Context(), s.db,
		"AND deleted_at IS NULL ORDER BY next_due, created_at, id", auth.UserID(c))
	s.answerRecurring(c, rows, err)
}

func (s *Service) listDue(c *gin.Context) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	var rows []row[recurring]
	day, _, err := today(ctx, s.db, userID, time.Now())
	if err == nil {
		rows, err = dueOn(ctx, s.db, userID, day)
	}
	s.answerRecurring(c, rows, err)
}

// maxCalendar is six weeks and some room: all that one page of a calendar shows.
const maxCalendar = 62

type occurrence struct {
	RecurringID string `json:"recurring_id"`
	Date        string `json:"date"`
}

// calendar lists on which days the rules come round, as they stand now.
func (s *Service) calendar(c *gin.Context) {
	from, errFrom := time.Parse(time.DateOnly, c.Query("from"))
	to, errTo := time.Parse(time.DateOnly, c.Query("to"))
	if errFrom != nil || errTo != nil || from.Year() < 2000 || to.Year() > 2100 || to.Before(from) ||
		(period.Period{Start: from, End: to}).Days() > maxCalendar {
		httpx.Answer(c, s.log, 0, nil, httpx.Invalid(map[string]string{"to": "Pilih paling lama 62 hari."}))
		return
	}
	rows, err := recurrings.query(c.Request.Context(), s.db,
		"AND deleted_at IS NULL AND next_due <= $2 ORDER BY next_due, created_at, id", auth.UserID(c), to.Format(time.DateOnly))
	items := []occurrence{}
	for _, r := range rows {
		var due time.Time
		if due, err = time.Parse(time.DateOnly, r.Fields.NextDue); err != nil {
			break
		}
		for ; !due.After(to); due = period.Next(due, r.Fields.Unit, r.Fields.Every, r.Fields.AnchorDay) {
			if !due.Before(from) {
				items = append(items, occurrence{r.ID, due.Format(time.DateOnly)})
			}
		}
	}
	slices.SortStableFunc(items, func(a, b occurrence) int { return strings.Compare(a.Date, b.Date) })
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

func (s *Service) answerRecurring(c *gin.Context, rows []row[recurring], err error) {
	items := make([]any, len(rows))
	for i, r := range rows {
		items[i] = recurrings.render(r)
	}
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

type occurrenceInput struct {
	ID     string `json:"id"`  // of the transaction to make
	Due    string `json:"due"` // the date the user is looking at
	Amount *int64 `json:"amount"`
}

// confirm records the occurrence the user was looking at, and moves on to the
// next one.
func (s *Service) confirm(c *gin.Context, in occurrenceInput) (int, any, error) {
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return 0, nil, httpx.Invalid(map[string]string{"id": "Isi dengan UUID."})
	}
	status := http.StatusCreated
	var made, rule any
	ctx, userID := c.Request.Context(), auth.UserID(c)
	err = s.occurrence(ctx, userID, c.Param("id"), in.Due, func(tx *sql.Tx, r row[recurring]) (bool, error) {
		earlier, err := transactions.read(tx.QueryRowContext(ctx, transactions.selectFrom("AND id = $2"), userID, id.String()))
		if err == nil {
			// The same request again, after an answer that got lost.
			if earlier.Fields.RecurringID != r.ID {
				return false, conflict(transactions.render(earlier))
			}
			status, made = http.StatusOK, transactions.render(earlier)
			return true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if in.Due != r.Fields.NextDue {
			return false, conflict(recurrings.render(r))
		}
		t := r.Fields.transaction
		t.RecurringID = r.ID
		put(&t.Amount, in.Amount)
		if t.OccurredAt, err = momentOn(ctx, tx, userID, in.Due); err != nil {
			return false, err
		}
		if fields := checkTransaction(t, nil); len(fields) > 0 {
			return false, httpx.Invalid(fields)
		}
		if err := linkTransaction(ctx, tx, userID, id.String(), t, nil); err != nil {
			return false, err
		}
		made, err = transactions.insert(ctx, tx, userID, row[transaction]{ID: id.String(), Version: 1, Fields: t})
		return false, err
	}, &rule)
	return status, gin.H{"transaction": made, "recurring": rule}, err
}

// skip moves on without recording anything.
func (s *Service) skip(c *gin.Context, in occurrenceInput) (int, any, error) {
	var rule any
	err := s.occurrence(c.Request.Context(), auth.UserID(c), c.Param("id"), in.Due, func(_ *sql.Tx, r row[recurring]) (bool, error) {
		if in.Due < r.Fields.NextDue {
			return true, nil // It is behind us already, which is all that was asked.
		}
		if in.Due != r.Fields.NextDue {
			return false, conflict(recurrings.render(r))
		}
		return false, nil
	}, &rule)
	return http.StatusOK, rule, err
}

// occurrence runs work on a rule and then moves it to its next date, unless
// work says that this was done before. It leaves the rule in out.
func (s *Service) occurrence(ctx context.Context, userID, ruleID, dueText string,
	work func(*sql.Tx, row[recurring]) (done bool, err error), out *any) error {
	rule, err := uuid.Parse(ruleID)
	if err != nil {
		return httpx.ErrNotFound
	}
	due, err := time.Parse(time.DateOnly, dueText)
	if err != nil {
		return httpx.Invalid(map[string]string{"due": "Tulis tanggal seperti 2026-12-25."})
	}
	return s.write(ctx, userID, func(tx *sql.Tx) error {
		r, err := recurrings.read(tx.QueryRowContext(ctx, recurrings.selectFrom("AND id = $2 AND deleted_at IS NULL"), userID, rule.String()))
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		day, _, err := today(ctx, tx, userID, time.Now())
		if err != nil {
			return err
		}
		if due.After(day) {
			return httpx.Invalid(map[string]string{"due": "Tanggal ini belum tiba."})
		}
		done, err := work(tx, r)
		if err != nil {
			return err
		}
		if !done {
			f := &r.Fields
			f.NextDue = period.Next(due, f.Unit, f.Every, f.AnchorDay).Format(time.DateOnly)
			r.Version++
			seq, err := nextSeq(ctx, tx, userID)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE recurring SET next_due = $3, version = $4, change_seq = $5, updated_at = now()
				WHERE user_id = $1 AND id = $2`, userID, r.ID, f.NextDue, r.Version, seq); err != nil {
				return err
			}
		}
		*out = recurrings.render(r)
		return nil
	})
}

// momentOn is now for today, and noon for an earlier day.
func momentOn(ctx context.Context, q querier, userID, day string) (string, error) {
	now := time.Now()
	current, zone, err := today(ctx, q, userID, now)
	if err != nil {
		return "", err
	}
	if day != current.Format(time.DateOnly) {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			return "", err
		}
		if now, err = time.ParseInLocation(time.DateOnly+" 15", day+" 12", loc); err != nil {
			return "", err
		}
	}
	return now.UTC().Format(time.RFC3339), nil
}
