// Package ledger keeps what a user records about money, and hands the changes
// to their devices (docs/adr/0009).
package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/market"
)

// Service implements /accounts, /categories, /transactions, /recurring,
// /budgets, /wishes, /goals, /goal-entries, /overview, /analysis, /sync and
// /me/export.
type Service struct {
	db     *sql.DB
	log    *slog.Logger
	prices func() *market.Prices
}

// NewService builds a Service on db. prices gives the latest ones, or null.
func NewService(db *sql.DB, log *slog.Logger, prices func() *market.Prices) *Service {
	return &Service{db: db, log: log, prices: prices}
}

// Register adds the endpoints; authenticate runs before each of them.
func (s *Service) Register(api *gin.RouterGroup, authenticate gin.HandlerFunc) {
	g := api.Group("", authenticate)
	g.GET("/sync", s.sync)
	g.GET("/overview", s.overview)
	g.GET("/analysis/health", s.health)
	g.GET("/analysis/benchmark", s.benchmark)
	g.GET("/analysis/spending", s.spending)
	g.GET("/analysis/ladder", s.ladder)
	g.GET("/analysis/allocation", s.allocation)
	g.POST("/analysis/compounding", httpx.Handle(s.log, s.compounding))
	g.GET("/me/export", s.export)
	g.GET("/accounts", listAll(s, accounts))
	register(g, s, "/accounts", accounts)
	g.POST("/accounts/:id/reconcile", httpx.Handle(s.log, s.reconcile))
	g.GET("/categories", listAll(s, categories))
	register(g, s, "/categories", categories)
	g.GET("/transactions", s.listTransactions)
	register(g, s, "/transactions", transactions)
	g.GET("/recurring", s.listRecurring)
	g.GET("/recurring/due", s.listDue)
	g.GET("/recurring/calendar", s.calendar)
	register(g, s, "/recurring", recurrings)
	g.POST("/recurring/:id/confirm", httpx.Handle(s.log, s.confirm))
	g.POST("/recurring/:id/skip", httpx.Handle(s.log, s.skip))
	g.GET("/budgets", s.listBudgets)
	register(g, s, "/budgets", budgets)
	g.GET("/wishes", s.listWishes)
	register(g, s, "/wishes", wishes)
	g.GET("/goals", s.listGoals)
	register(g, s, "/goals", goals)
	g.PUT("/goals/order", httpx.Handle(s.log, s.orderGoals))
	register(g, s, "/goal-entries", goalEntries)
}

// row is one record of a user. F holds the fields that the user can change; it
// is comparable, so two rows say the same when their fields are equal.
type row[F comparable] struct {
	ID        string
	Version   int
	SortOrder int // 0 when the table is unsorted
	Fields    F

	seq int64
}

// table is how one kind of row is checked and stored. In is the request body.
type table[In any, F comparable] struct {
	name     string
	unsorted bool   // without a sort_order
	columns  string // read by scan
	scan     func(*F) []any
	// apply puts the fields that were sent onto f. isNew asks for the defaults of
	// the others.
	apply func(in In, f *F, isNew bool)
	check func(f F, before *F) map[string]string
	// link checks f against other tables and updates them. Optional; it runs
	// after check and before f is stored.
	link func(ctx context.Context, tx *sql.Tx, userID, id string, f F, before *F) error
	// values are the columns to store.
	values func(F) (columns []string, args []any)
	render func(row[F]) any
}

// request is what both POST and PATCH can carry next to the fields.
type request struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

func listAll[In any, F comparable](s *Service, t table[In, F]) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := list(c.Request.Context(), s, t, auth.UserID(c))
		httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
	}
}

func register[In any, F comparable](g *gin.RouterGroup, s *Service, path string, t table[In, F]) {
	g.GET(path+"/:id", func(c *gin.Context) {
		out, err := get(c.Request.Context(), s, t, auth.UserID(c), c.Param("id"))
		httpx.Answer(c, s.log, http.StatusOK, out, err)
	})
	g.POST(path, httpx.Handle(s.log, func(c *gin.Context, body json.RawMessage) (int, any, error) {
		var in In
		var r request
		if err := decode(body, &in, &r); err != nil {
			return 0, nil, err
		}
		return create(c.Request.Context(), s, t, auth.UserID(c), r.ID, in)
	}))
	g.PATCH(path+"/:id", httpx.Handle(s.log, func(c *gin.Context, body json.RawMessage) (int, any, error) {
		var in In
		var r request
		if err := decode(body, &in, &r); err != nil {
			return 0, nil, err
		}
		out, err := update(c.Request.Context(), s, t, auth.UserID(c), c.Param("id"), r.Version, in)
		return http.StatusOK, out, err
	}))
}

func decode(body json.RawMessage, targets ...any) error {
	for _, target := range targets {
		if err := json.Unmarshal(body, target); err != nil {
			return &httpx.Error{Status: http.StatusBadRequest, Code: "invalid_json", Message: "Permintaan tidak bisa dibaca."}
		}
	}
	return nil
}

func conflict(current any) error {
	return &httpx.Error{Status: http.StatusConflict, Code: "conflict",
		Message: "Data ini sudah berubah di perangkat lain.", Current: current}
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (t table[In, F]) selectFrom(where string) string {
	order := "sort_order"
	if t.unsorted {
		order = "0"
	}
	return "SELECT " + t.columns + ", id, version, " + order + ", change_seq FROM " + t.name + " WHERE user_id = $1 " + where
}

func (t table[In, F]) read(from interface{ Scan(...any) error }) (row[F], error) {
	var r row[F]
	err := from.Scan(append(t.scan(&r.Fields), &r.ID, &r.Version, &r.SortOrder, &r.seq)...)
	return r, err
}

func (t table[In, F]) query(ctx context.Context, q querier, where string, args ...any) ([]row[F], error) {
	rows, err := q.QueryContext(ctx, t.selectFrom(where), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []row[F]
	for rows.Next() {
		r, err := t.read(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func list[In any, F comparable](ctx context.Context, s *Service, t table[In, F], userID string) ([]any, error) {
	if err := s.seed(ctx, userID); err != nil {
		return nil, err
	}
	return all(ctx, s.db, t, userID, "sort_order, created_at, id")
}

func get[In any, F comparable](ctx context.Context, s *Service, t table[In, F], userID, id string) (any, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	r, err := t.read(s.db.QueryRowContext(ctx, t.selectFrom("AND id = $2"), userID, parsed.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return t.render(r), err
}

// create stores a new row under the id that the client chose. The same request
// again, after an answer that got lost, returns the row it made.
func create[In any, F comparable](ctx context.Context, s *Service, t table[In, F], userID, id string, in In) (int, any, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return 0, nil, httpx.Invalid(map[string]string{"id": "Isi dengan UUID."})
	}
	id = parsed.String()
	status := http.StatusCreated
	var out any
	err = s.write(ctx, userID, func(tx *sql.Tx) error {
		existing, err := t.read(tx.QueryRowContext(ctx, t.selectFrom("AND id = $2"), userID, id))
		if err == nil {
			wanted := existing.Fields
			t.apply(in, &wanted, false)
			if wanted != existing.Fields {
				return conflict(t.render(existing))
			}
			status, out = http.StatusOK, t.render(existing)
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		r := row[F]{ID: id, Version: 1}
		t.apply(in, &r.Fields, true)
		if fields := t.check(r.Fields, nil); len(fields) > 0 {
			return httpx.Invalid(fields)
		}
		if t.link != nil {
			if err := t.link(ctx, tx, userID, r.ID, r.Fields, nil); err != nil {
				return err
			}
		}
		out, err = t.insert(ctx, tx, userID, r)
		return err
	})
	return status, out, err
}

func (t table[In, F]) insert(ctx context.Context, tx *sql.Tx, userID string, r row[F]) (any, error) {
	seq, err := nextSeq(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if !t.unsorted {
		err := tx.QueryRowContext(ctx,
			"SELECT coalesce(max(sort_order), 0) + 1 FROM "+t.name+" WHERE user_id = $1", userID).Scan(&r.SortOrder)
		if err != nil {
			return nil, err
		}
	}
	columns, args := t.values(r.Fields)
	if !t.unsorted {
		columns, args = append(columns, "sort_order"), append(args, r.SortOrder)
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO "+t.name+" (user_id, id, change_seq, "+strings.Join(columns, ", ")+
			") VALUES ($1, $2, $3, "+placeholders(4, len(args))+")",
		append([]any{userID, r.ID, seq}, args...)...)
	return t.render(r), err
}

// update changes the row only when the client had seen its latest version. A
// change that is already there succeeds with any version: it is the same request
// again, after an answer that got lost.
func update[In any, F comparable](ctx context.Context, s *Service, t table[In, F], userID, id string, version int, in In) (any, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	if version < 1 {
		return nil, httpx.Invalid(map[string]string{"version": "Isi dengan versi yang terakhir dibaca."})
	}
	var out any
	err = s.write(ctx, userID, func(tx *sql.Tx) error {
		r, err := t.read(tx.QueryRowContext(ctx, t.selectFrom("AND id = $2"), userID, parsed.String()))
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		before := r.Fields
		t.apply(in, &r.Fields, false)
		if r.Fields == before {
			out = t.render(r)
			return nil
		}
		if version != r.Version {
			r.Fields = before
			return conflict(t.render(r))
		}
		if fields := t.check(r.Fields, &before); len(fields) > 0 {
			return httpx.Invalid(fields)
		}
		if t.link != nil {
			if err := t.link(ctx, tx, userID, r.ID, r.Fields, &before); err != nil {
				return err
			}
		}
		seq, err := nextSeq(ctx, tx, userID)
		if err != nil {
			return err
		}
		r.Version++
		columns, args := t.values(r.Fields)
		_, err = tx.ExecContext(ctx,
			"UPDATE "+t.name+" SET version = $3, change_seq = $4, updated_at = now(), ("+strings.Join(columns, ", ")+
				") = ROW("+placeholders(5, len(args))+") WHERE user_id = $1 AND id = $2",
			append([]any{userID, r.ID, r.Version, seq}, args...)...)
		out = t.render(r)
		return err
	})
	return out, err
}

// checkName trims nothing: apply has done that. It reports why a name is no
// good, or "".
func checkName(name string) string {
	switch {
	case name == "":
		return "Isi namanya."
	case utf8.RuneCountInString(name) > 40:
		return "Nama maksimal 40 karakter."
	case strings.ContainsFunc(name, unicode.IsControl):
		return "Nama berisi karakter yang tidak didukung."
	}
	return ""
}

// put copies a field that was sent.
func put[T any](target *T, sent *T) {
	if sent != nil {
		*target = *sent
	}
}

func putTrimmed(target *string, sent *string) {
	if sent != nil {
		*target = strings.TrimSpace(*sent)
	}
}
