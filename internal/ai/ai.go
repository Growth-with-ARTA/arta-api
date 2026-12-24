// Package ai is the only way from ARTA to a language model. Nothing leaves
// without the consent of the user, a quota for the day and a budget for the
// month (docs/06-ai-rag.md).
package ai

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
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
	errProvider = &httpx.Error{Status: http.StatusBadGateway, Code: "ai_failed",
		Message: "Penyedia AI sedang tidak bisa menjawab. Coba lagi sebentar lagi."}
)

func errQuota(wait time.Duration) error {
	return &httpx.Error{Status: http.StatusTooManyRequests, Code: "quota_exceeded",
		Message: "Jatah pertanyaan Anda hari ini sudah habis. Coba lagi besok.", RetryAfter: wait}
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

// Question is one message of a user, which can take several calls to answer.
type Question struct {
	service *Service
	userID  string
	day     string
}

// Begin counts a message against the quota of today.
func (s *Service) Begin(ctx context.Context, userID string) (*Question, error) {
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
		INSERT INTO ai_usage (user_id, day, requests) VALUES ($1, $2, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET requests = ai_usage.requests + 1
			WHERE ai_usage.requests < $3
		RETURNING day::text`, userID, day, s.cfg.UserDailyMessages).Scan(&day)
	if errors.Is(err, sql.ErrNoRows) {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			return nil, err
		}
		tomorrow := time.Date(today.Year(), today.Month(), today.Day()+1, 0, 0, 0, 0, loc)
		return nil, errQuota(tomorrow.Sub(now))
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
	// The call costs money even when the user has already left.
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), `
		UPDATE ai_usage SET tokens_in = tokens_in + $3, tokens_out = tokens_out + $4, cost_usd = cost_usd + $5
		WHERE user_id = $1 AND day = $2`,
		q.userID, q.day, reply.TokensIn, reply.TokensOut, reply.CostUSD); err != nil {
		return Reply{}, err
	}
	if failed != nil {
		if ctx.Err() != nil {
			return Reply{}, ctx.Err()
		}
		s.log.Warn("ai call failed", "error", failed)
		return Reply{}, errProvider
	}
	return reply, nil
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
	month := s.now().UTC()
	var spent bool
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(cost_usd), 0) >= $2 FROM ai_usage WHERE day >= $1`,
		time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC), s.cfg.MonthlyBudget).Scan(&spent)
	if err == nil && spent {
		err = errBudget
	}
	return err
}
