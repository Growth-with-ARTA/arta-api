package ledger

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
)

const (
	defaultPage = 500
	maxPage     = 1000
)

// change is one row of any table, on its way to a device.
type change struct {
	seq  int64
	kind string
	data any
}

func (s *Service) sync(c *gin.Context) {
	cursor, err := strconv.ParseInt(c.DefaultQuery("cursor", "0"), 10, 64)
	if err != nil || cursor < 0 {
		httpx.Answer(c, s.log, 0, nil, httpx.Invalid(map[string]string{"cursor": "Pakai cursor dari jawaban sebelumnya."}))
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultPage)))
	if err != nil || limit < 1 || limit > maxPage {
		httpx.Answer(c, s.log, 0, nil, httpx.Invalid(map[string]string{"limit": "Pakai 1 sampai 1000."}))
		return
	}
	out, err := s.changes(c.Request.Context(), auth.UserID(c), cursor, limit)
	if err == nil {
		out["me"] = auth.Me(c)
	}
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

// changes returns up to limit rows that changed after cursor, oldest change
// first.
func (s *Service) changes(ctx context.Context, userID string, cursor int64, limit int) (gin.H, error) {
	if err := s.seed(ctx, userID); err != nil {
		return nil, err
	}
	// One snapshot for all tables: a write between two queries would otherwise
	// be left out while the cursor moves past it.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT change_seq FROM users WHERE id = $1`, userID).Scan(&last); err != nil {
		return nil, err
	}
	// The device knows changes that the server does not: the database was put
	// back from a backup. The device has to start over.
	reset := cursor > last
	if reset {
		cursor = 0
	}
	found, err := changed(ctx, tx, accounts, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	more, err := changed(ctx, tx, categories, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	more, err = changed(ctx, tx, recurrings, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	more, err = changed(ctx, tx, transactions, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	more, err = changed(ctx, tx, budgets, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	more, err = changed(ctx, tx, wishes, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	more, err = changed(ctx, tx, goals, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	more, err = changed(ctx, tx, goalEntries, userID, cursor, limit)
	if err != nil {
		return nil, err
	}
	found = append(found, more...)
	slices.SortFunc(found, func(a, b change) int { return cmp.Compare(a.seq, b.seq) })
	hasMore := len(found) > limit
	if hasMore {
		found = found[:limit]
	}
	out := gin.H{accounts.name: []any{}, categories.name: []any{}, recurrings.name: []any{}, transactions.name: []any{},
		budgets.name: []any{}, wishes.name: []any{}, goals.name: []any{}, goalEntries.name: []any{}}
	for _, ch := range found {
		out[ch.kind] = append(out[ch.kind].([]any), ch.data)
		cursor = ch.seq
	}
	out["cursor"] = strconv.FormatInt(cursor, 10)
	out["has_more"] = hasMore
	out["reset"] = reset
	return out, nil
}

// changed reads one row more than limit, so the caller sees whether that was
// all.
func changed[In any, F comparable](ctx context.Context, tx *sql.Tx, t table[In, F], userID string, cursor int64, limit int) ([]change, error) {
	rows, err := t.query(ctx, tx, "AND change_seq > $2 ORDER BY change_seq LIMIT $3", userID, cursor, limit+1)
	out := make([]change, len(rows))
	for i, r := range rows {
		out[i] = change{seq: r.seq, kind: t.name, data: t.render(r)}
	}
	return out, err
}

// write runs work while no other write of this user can, so change numbers are
// committed in order and no device can miss one.
func (s *Service) write(ctx context.Context, userID string, work func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return err
	}
	if err := addDefaults(ctx, tx, userID); err != nil {
		return err
	}
	if err := work(tx); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			switch pg.ConstraintName {
			case "categories_name_idx":
				return httpx.Invalid(map[string]string{"name": "Kategori dengan nama ini sudah ada."})
			case "budgets_category_idx":
				return httpx.Invalid(map[string]string{"category_id": "Anggaran untuk ini sudah ada."})
			case "goals_emergency_idx":
				return httpx.Invalid(map[string]string{"kind": "Dana darurat sudah ada di daftar tujuan."})
			case "goal_entries_transaction_idx":
				return httpx.Invalid(map[string]string{"transaction_id": "Transaksi ini sudah dihitung untuk sebuah tujuan."})
			}
		}
		return err
	}
	return tx.Commit()
}

// seed gives a user the default categories before their first look at any data,
// also when the account is older than categories are.
func (s *Service) seed(ctx context.Context, userID string) error {
	var done bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE user_id = $1)`, userID).Scan(&done)
	if err != nil || done {
		return err
	}
	return s.write(ctx, userID, func(*sql.Tx) error { return nil })
}

// addDefaults does nothing once there is any category. They are archived, never
// deleted, so the defaults cannot come back.
func addDefaults(ctx context.Context, tx *sql.Tx, userID string) error {
	var done bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE user_id = $1)`, userID).Scan(&done)
	if err != nil || done {
		return err
	}
	for _, c := range defaultCategories {
		if _, err := categories.insert(ctx, tx, userID, row[category]{ID: uuid.NewString(), Version: 1, Fields: c}); err != nil {
			return err
		}
	}
	return nil
}

func nextSeq(ctx context.Context, tx *sql.Tx, userID string) (int64, error) {
	var seq int64
	err := tx.QueryRowContext(ctx,
		`UPDATE users SET change_seq = change_seq + 1 WHERE id = $1 RETURNING change_seq`, userID).Scan(&seq)
	return seq, err
}

// placeholders returns "$first, $first+1, ..." for n arguments.
func placeholders(first, n int) string {
	list := make([]string, n)
	for i := range list {
		list[i] = "$" + strconv.Itoa(first+i)
	}
	return strings.Join(list, ", ")
}
