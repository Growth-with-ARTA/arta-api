// Package ai is the only way from ARTA to a language model. Nothing leaves
// without the consent of the user and a budget for the month (docs/06-ai-rag.md).
package ai

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"time"

	"arta-api/internal/config"
	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

var (
	errOff = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "ai_unavailable",
		Message: "Tanya ARTA belum tersedia."}
	errConsent = &httpx.Error{Status: http.StatusForbidden, Code: "ai_consent_required",
		Message: "Setujui dulu pemakaian AI di Akun, Privasi dan AI."}
	errBudget = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "ai_budget_spent",
		Message: "Jatah AI bulan ini sudah habis untuk semua pengguna. Coba lagi bulan depan."}
	// The credit of the key can run out before the budget does, and comes back
	// on a day that ARTA does not choose.
	errCredit = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "ai_budget_spent",
		Message: "Jatah AI sedang habis untuk semua pengguna. Coba lagi beberapa hari lagi. Fitur lain tetap bisa dipakai."}
	errProvider = &httpx.Error{Status: http.StatusBadGateway, Code: "ai_failed",
		Message: "Penyedia AI sedang tidak bisa menjawab. Coba lagi sebentar lagi."}
)

// dailyInsights is how many insights a user can ask for in a day. The ones
// that ARTA makes by itself do not count.
const dailyInsights = 3

func errQuota(what string, wait time.Duration) error {
	return &httpx.Error{Status: http.StatusTooManyRequests, Code: "quota_exceeded",
		Message: "Jatah " + what + " Anda hari ini sudah habis. Coba lagi besok.", RetryAfter: wait}
}

// Service guards the language model.
type Service struct {
	db     *sql.DB
	log    *slog.Logger
	cfg    config.AI
	client *client
	now    func() time.Time
}

// NewService works without a key too; then every question is refused.
func NewService(cfg config.AI, db *sql.DB, log *slog.Logger) *Service {
	return &Service{db: db, log: log, cfg: cfg, client: newClient(cfg), now: time.Now}
}

// Question is one thing to write for a user, which can take several calls.
type Question struct {
	service *Service
	userID  string
	day     string
}

// Begin counts a message. There is no limit per user: the budget of the month
// and the credit of the key hold for all of them together.
func (s *Service) Begin(ctx context.Context, userID string) (*Question, error) {
	return s.begin(ctx, userID, "requests", math.MaxInt32, "pertanyaan")
}

// BeginInsight counts an insight that the user asks for against its own quota.
func (s *Service) BeginInsight(ctx context.Context, userID string) (*Question, error) {
	return s.begin(ctx, userID, "insights", dailyInsights, "insight")
}

// BeginUnasked is for what ARTA writes by itself. It takes nothing from a
// quota; consent and budget hold as always.
func (s *Service) BeginUnasked(ctx context.Context, userID string) (*Question, error) {
	zone, err := s.allow(ctx, userID)
	if err != nil {
		return nil, err
	}
	today, err := period.DateIn(s.now(), zone)
	if err != nil {
		return nil, err
	}
	return &Question{service: s, userID: userID, day: today.Format(time.DateOnly)}, nil
}

func (s *Service) begin(ctx context.Context, userID, counter string, limit int, what string) (*Question, error) {
	zone, err := s.allow(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	today, err := period.DateIn(now, zone)
	if err != nil {
		return nil, err
	}
	day := today.Format(time.DateOnly)
	// One statement, so two questions at once cannot both take the last place.
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO ai_usage (user_id, day, `+counter+`) VALUES ($1, $2, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET `+counter+` = ai_usage.`+counter+` + 1
			WHERE ai_usage.`+counter+` < $3
		RETURNING day::text`, userID, day, limit).Scan(&day)
	if errors.Is(err, sql.ErrNoRows) {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			return nil, err
		}
		tomorrow := time.Date(today.Year(), today.Month(), today.Day()+1, 0, 0, 0, 0, loc)
		return nil, errQuota(what, tomorrow.Sub(now))
	}
	if err != nil {
		return nil, err
	}
	return &Question{service: s, userID: userID, day: day}, nil
}

// Ask sends p to the model. onText, which may be nil, gets the answer piece by
// piece. Consent and budget are checked again, because the user can
// withdraw between two calls.
func (q *Question) Ask(ctx context.Context, p Prompt, onText func(string)) (Reply, error) {
	s := q.service
	if _, err := s.allow(ctx, q.userID); err != nil {
		return Reply{}, err
	}
	start := time.Now()
	reply, failed := s.client.complete(ctx, p, onText)
	s.log.Info("ai call", "provider", reply.Provider, "model", reply.Model, "ok", failed == nil,
		"duration_ms", time.Since(start).Milliseconds())
	// The call costs money even when the user has already left. What nobody asked
	// for may be the first of the day.
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), `
		INSERT INTO ai_usage (user_id, day, tokens_in, tokens_out, cost_usd) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, day) DO UPDATE SET tokens_in = ai_usage.tokens_in + excluded.tokens_in,
			tokens_out = ai_usage.tokens_out + excluded.tokens_out, cost_usd = ai_usage.cost_usd + excluded.cost_usd`,
		q.userID, q.day, reply.TokensIn, reply.TokensOut, reply.CostUSD); err != nil {
		return Reply{}, err
	}
	if failed != nil {
		if ctx.Err() != nil {
			return Reply{}, ctx.Err()
		}
		s.log.Warn("ai call failed", "error", failed)
		return Reply{}, s.refusal(ctx, failed)
	}
	// Only an answer to a question clears it: a vector costs so little that it can
	// still go through.
	s.remember(ctx, `DELETE FROM alerts WHERE name = 'ai_refused'`)
	return reply, nil
}

// refusal is what the user hears about a call that failed.
func (s *Service) refusal(ctx context.Context, failed error) error {
	if errors.Is(failed, errSpent) {
		// For Watch, which may run in another process.
		s.remember(ctx, `INSERT INTO alerts (name, sent_at) VALUES ('ai_refused', NULL) ON CONFLICT DO NOTHING`)
		return errCredit
	}
	return errProvider
}

// remember changes what Watch looks at. An answer does not wait for it to work.
func (s *Service) remember(ctx context.Context, change string) {
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), change); err != nil {
		s.log.Warn("could not note how the AI call went", "error", httpx.SafeError(err))
	}
}

// allow returns the time zone of a user whose question may go out now.
func (s *Service) allow(ctx context.Context, userID string) (zone string, err error) {
	if s.cfg.Key == "" {
		return "", errOff
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT timezone FROM users WHERE id = $1 AND status = 'active' AND ai_enabled`, userID).Scan(&zone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errConsent
	}
	if err != nil {
		return "", err
	}
	return zone, s.withinBudget(ctx)
}

// withinBudget refuses when the calls of this month already cost the budget.
func (s *Service) withinBudget(ctx context.Context) error {
	// shortcut: deleted accounts leave the sum, shared material is not counted in
	// it, and calls that run at the same time can go over by their own cost; the
	// credit limit of the key holds then.
	spent, err := s.spentThisMonth(ctx)
	if err == nil && spent >= s.cfg.MonthlyBudget {
		err = errBudget
	}
	return err
}

// spentThisMonth is in US dollars, for all users together.
func (s *Service) spentThisMonth(ctx context.Context) (spent float64, err error) {
	month := s.now().UTC()
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(sum(cost_usd), 0)::float8 FROM ai_usage WHERE day >= $1`,
		time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)).Scan(&spent)
	return spent, err
}
