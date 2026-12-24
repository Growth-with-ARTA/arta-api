// Package insight has the language model explain a period that ended. The
// figures come from package ledger, and what the model writes about them is
// checked before anybody sees it (docs/06-ai-rag.md).
package insight

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/ai"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/ledger"
	"arta-api/internal/period"
)

const (
	// For all tries together. The app waits a little longer.
	writeTimeout = 90 * time.Second
	// How often ARTA tries by itself for one period, an hour apart.
	maxAttempts = 3
)

var (
	errPeriod = httpx.Invalid(map[string]string{"period_start": "Pilih periode yang sudah berakhir dan ada catatannya."})
	errFailed = &httpx.Error{Status: http.StatusBadGateway, Code: "ai_failed",
		Message: "ARTA belum berhasil menulis insight yang cocok dengan data Anda. Coba lagi."}
)

// Service implements /insights.
type Service struct {
	db    *sql.DB
	log   *slog.Logger
	ai    *ai.Service
	books *ledger.Service
	// shortcut: forgotten at a restart, which costs a few calls more; store it
	// when there are many users.
	attempts map[string]int // by user and period, only used by Work
}

// NewService builds a Service on db.
func NewService(db *sql.DB, log *slog.Logger, model *ai.Service, books *ledger.Service) *Service {
	return &Service{db: db, log: log, ai: model, books: books, attempts: map[string]int{}}
}

// Register adds the endpoints; authenticate runs before each of them. Reading
// works without consent too.
func (s *Service) Register(api *gin.RouterGroup, authenticate gin.HandlerFunc) {
	g := api.Group("/insights", authenticate)
	g.GET("", s.list)
	g.GET("/:id", s.read)
	g.POST("", httpx.Handle(s.log, s.create))
}

// stored is a row of the table.
type stored struct {
	id        string
	period    period.Period
	facts     ledger.Facts
	content   content
	createdAt time.Time
}

type finding struct {
	Text string `json:"text"`
	// What it is about, in the words of the server.
	Name   string `json:"name"`
	Figure string `json:"figure"`
}

type insight struct {
	ID             string        `json:"id"`
	Period         period.Period `json:"period"`
	Outdated       bool          `json:"outdated"` // the records say something else now
	CreatedAt      time.Time     `json:"created_at"`
	Findings       []finding     `json:"findings"`
	Interpretation string        `json:"interpretation"`
	Suggestions    []string      `json:"suggestions"`
	Limits         []string      `json:"limits"`
}

// entry is a period that has an insight, or can get one.
type entry struct {
	Period  period.Period `json:"period"`
	Insight *insight      `json:"insight"`
}

func (s *Service) list(c *gin.Context) {
	items, err := s.entries(c.Request.Context(), auth.UserID(c))
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

func (s *Service) entries(ctx context.Context, userID string) ([]entry, error) {
	closed, _, err := s.books.ClosedPeriods(ctx, userID)
	if err != nil {
		return nil, err
	}
	// shortcut: all at once, with the figures of each worked out again; add a
	// cursor when someone has years of them.
	have, err := s.find(ctx, userID, "ORDER BY period_start DESC")
	if err != nil {
		return nil, err
	}
	items := []entry{}
	for _, v := range have {
		out, err := s.render(ctx, userID, v)
		if err != nil {
			return nil, err
		}
		items = append(items, entry{v.period, out})
	}
	for _, p := range closed {
		if !slices.ContainsFunc(have, func(v stored) bool { return v.period == p }) {
			items = append(items, entry{p, nil})
		}
	}
	slices.SortStableFunc(items, func(a, b entry) int { return b.Period.Start.Compare(a.Period.Start) })
	return items, nil
}

func (s *Service) read(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Answer(c, s.log, 0, nil, httpx.ErrNotFound)
		return
	}
	ctx, userID := c.Request.Context(), auth.UserID(c)
	var out *insight
	found, err := s.find(ctx, userID, "AND id = $2", id)
	if err == nil && len(found) == 0 {
		err = httpx.ErrNotFound
	}
	if err == nil {
		out, err = s.render(ctx, userID, found[0])
	}
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

func (s *Service) find(ctx context.Context, userID, where string, args ...any) ([]stored, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, period_start, period_end, data, content, created_at
		FROM insights WHERE user_id = $1 `+where, append([]any{userID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []stored
	for rows.Next() {
		var v stored
		var data, text []byte
		if err := rows.Scan(&v.id, &v.period.Start, &v.period.End, &data, &text, &v.createdAt); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal(data, &v.facts), json.Unmarshal(text, &v.content)); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) render(ctx context.Context, userID string, v stored) (*insight, error) {
	now, err := s.books.FactsOf(ctx, userID, v.period)
	if err != nil {
		return nil, err
	}
	out := &insight{ID: v.id, Period: v.period, Outdated: !same(v.facts, now), CreatedAt: v.createdAt,
		Findings: []finding{}, Interpretation: v.content.Interpretation, Suggestions: v.content.Suggestions, Limits: v.facts.Limits}
	for _, f := range v.content.Findings {
		i := slices.IndexFunc(v.facts.Items, func(fact ledger.Fact) bool { return fact.Key == f.Fact })
		if i < 0 {
			return nil, errors.New("an insight points at nothing")
		}
		out.Findings = append(out.Findings, finding{f.Text, v.facts.Items[i].Name, v.facts.Items[i].Text})
	}
	return out, nil
}

// same compares the figures. A category with a new name is still the same.
func same(a, b ledger.Facts) bool {
	return slices.Equal(a.Limits, b.Limits) &&
		slices.EqualFunc(a.Items, b.Items, func(x, y ledger.Fact) bool { return x.Text == y.Text })
}

// create writes the insight of a period. One that is there and still right is
// the answer too, and costs nothing.
func (s *Service) create(c *gin.Context, in struct {
	PeriodStart string `json:"period_start"`
}) (int, any, error) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	start, err := time.Parse(time.DateOnly, in.PeriodStart)
	if err != nil {
		return 0, nil, errPeriod
	}
	// Also a period from before the user chose another day to start on.
	items, err := s.entries(ctx, userID)
	if err != nil {
		return 0, nil, err
	}
	i := slices.IndexFunc(items, func(e entry) bool { return e.Period.Start.Equal(start) })
	if i < 0 {
		return 0, nil, errPeriod
	}
	p := items[i].Period
	if have := items[i].Insight; have != nil && !have.Outdated {
		return http.StatusOK, have, nil
	}
	facts, err := s.books.FactsOf(ctx, userID, p)
	if err != nil {
		return 0, nil, err
	}
	if len(facts.Items) == 0 {
		return 0, nil, errPeriod
	}
	allowed, err := s.ai.BeginInsight(ctx, userID)
	if err != nil {
		return 0, nil, err
	}
	// It is paid for, so whoever loses the connection finds it in the list.
	ctx = context.WithoutCancel(ctx)
	id, err := s.make(ctx, allowed, userID, p, facts)
	if errors.Is(err, errRejected) || errors.Is(err, context.DeadlineExceeded) {
		s.log.Warn("no insight", "reason", err)
		err = errFailed
	}
	if err != nil {
		return 0, nil, err
	}
	found, err := s.find(ctx, userID, "AND id = $2", id)
	if err == nil && len(found) == 0 {
		err = httpx.ErrNotFound // The account was deleted meanwhile.
	}
	if err != nil {
		return 0, nil, err
	}
	out, err := s.render(ctx, userID, found[0])
	return http.StatusCreated, out, err
}

// make has the model write, and stores the result in place of an older one.
func (s *Service) make(ctx context.Context, allowed *ai.Question, userID string, p period.Period, facts ledger.Facts) (id string, err error) {
	short, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	text, reply, err := write(short, allowed, p, facts)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(facts)
	if err != nil {
		return "", err
	}
	written, err := json.Marshal(text)
	if err != nil {
		return "", err
	}
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO insights (user_id, period_start, period_end, data, content, model, provider, tokens_in, tokens_out, cost_usd)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id, period_start, period_end) DO UPDATE SET data = excluded.data, content = excluded.content,
			model = excluded.model, provider = excluded.provider, tokens_in = excluded.tokens_in,
			tokens_out = excluded.tokens_out, cost_usd = excluded.cost_usd, created_at = now()
		RETURNING id`,
		userID, p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly), string(data), string(written),
		reply.Model, reply.Provider, reply.TokensIn, reply.TokensOut, reply.CostUSD).Scan(&id)
	return id, err
}

// Work writes the insight of the period that ended last, for everyone who
// agreed to AI and has none yet. An outdated one waits for the user.
func (s *Service) Work(ctx context.Context) {
	users, err := s.agreed(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("insights not checked", "error", httpx.SafeError(err))
		}
		return
	}
	for _, userID := range users {
		if err := s.closePeriod(ctx, userID); err != nil && ctx.Err() == nil {
			s.log.Warn("no insight", "error", reason(err))
		}
	}
}

func (s *Service) agreed(ctx context.Context) (out []string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id::text FROM users WHERE status = 'active' AND ai_enabled ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) closePeriod(ctx context.Context, userID string) error {
	closed, today, err := s.books.ClosedPeriods(ctx, userID)
	if err != nil || len(closed) == 0 || !due(closed[0], today) {
		return err
	}
	p := closed[0]
	key := userID + " " + p.Start.Format(time.DateOnly)
	if s.attempts[key] >= maxAttempts {
		return nil
	}
	have, err := s.find(ctx, userID, "AND period_start = $2 AND period_end = $3",
		p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly))
	if err != nil || len(have) > 0 {
		return err
	}
	facts, err := s.books.FactsOf(ctx, userID, p)
	if err != nil || len(facts.Items) == 0 {
		return err
	}
	allowed, err := s.ai.BeginUnasked(ctx, userID)
	if err != nil {
		return err
	}
	if _, err = s.make(ctx, allowed, userID, p, facts); err != nil && !ai.NotNow(err) {
		s.attempts[key]++
	}
	return err
}

// due tells whether p ended last, with a day in between: what happened on its
// last evening is often written down the next morning.
func due(p period.Period, today time.Time) bool {
	next := period.Containing(p.End.AddDate(0, 0, 1), p.Start.Day())
	return today.After(next.Start) && !today.After(next.End)
}

func reason(err error) string {
	var known *httpx.Error
	switch {
	case errors.As(err, &known):
		return known.Code
	case errors.Is(err, errRejected):
		return "rejected"
	}
	return httpx.SafeError(err)
}
