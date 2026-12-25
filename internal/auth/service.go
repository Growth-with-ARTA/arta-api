// Package auth handles registration, approval, sign-in and sessions (docs/adr/0004).
package auth

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"arta-api/internal/httpx"
	"arta-api/internal/mail"
)

const (
	verifyTTL = 24 * time.Hour
	resetTTL  = time.Hour
	// Two browser tabs share one refresh token. A token that was rotated this
	// recently is answered with refresh_conflict instead of ending the session.
	rotationGrace = 10 * time.Second
	mailTimeout   = time.Minute
	maxUserAgent  = 200
)

// Config holds the settings of a Service.
type Config struct {
	AccessSecret []byte
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	// AdminEmail is normalized with NormalizeEmail; empty means no admin.
	AdminEmail string
	// WebBaseURL is where the links in emails point, without a trailing slash.
	WebBaseURL string
	// VerificationsPerDay caps verification mails for all addresses together.
	VerificationsPerDay int
}

// Mailer sends one message.
type Mailer interface {
	Send(ctx context.Context, msg mail.Message) error
}

// Service implements the /auth, /me and /admin endpoints.
type Service struct {
	cfg    Config
	db     *sql.DB
	mailer Mailer
	log    *slog.Logger
	hasher *hasher

	// Attempts that check a password or a link, and requests that send mail.
	triesPerIP, triesPerAccount, mailsPerIP, mailsPerEmail *limiter

	mailSlots  chan struct{}
	background sync.WaitGroup
}

// NewService builds a Service. Call Wait before closing db.
func NewService(cfg Config, db *sql.DB, mailer Mailer, log *slog.Logger) *Service {
	limit := func(name string, n int, window time.Duration) *limiter {
		return &limiter{db: db, secret: cfg.AccessSecret, name: name, max: n, window: window}
	}
	return &Service{
		cfg: cfg, db: db, mailer: mailer, log: log, hasher: newHasher(),
		triesPerIP:      limit("tries ip", 30, 15*time.Minute),
		triesPerAccount: limit("tries account", 10, 15*time.Minute),
		mailsPerIP:      limit("mails ip", 20, time.Hour),
		mailsPerEmail:   limit("mails email", 5, time.Hour),
		mailSlots:       make(chan struct{}, 4),
	}
}

// Wait blocks until the mails that were being sent are done.
func (s *Service) Wait() { s.background.Wait() }

type user struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type session struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	User         user   `json:"user"`
}

func (s *Service) register(ctx context.Context, ip, email, password, name string) error {
	fields := map[string]string{}
	email = checkEmail(email, fields)
	checkNewPassword(password, fields)
	name = checkName(name, fields)
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	// Every check that can refuse comes before the account is looked up, so a
	// refusal says nothing about whether the address is registered.
	if err := s.allowVerificationMail(ctx, ip, email); err != nil {
		return err
	}
	hash, err := s.hasher.hash(ctx, password)
	if err != nil {
		return err
	}
	// An existing account keeps its password: whoever calls this has not
	// proven anything yet. The real owner recovers it with forgot-password.
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, display_name) VALUES ($1, $2, $3) ON CONFLICT (email) DO NOTHING`,
		email, hash, name); err != nil {
		return err
	}
	s.inBackground("registration mail", func(ctx context.Context) error {
		return s.sendVerification(ctx, email, true)
	})
	return nil
}

func (s *Service) resendVerification(ctx context.Context, ip, email string) error {
	fields := map[string]string{}
	email = checkEmail(email, fields)
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	if err := s.allowVerificationMail(ctx, ip, email); err != nil {
		return err
	}
	s.inBackground("verification mail", func(ctx context.Context) error {
		return s.sendVerification(ctx, email, false)
	})
	return nil
}

func (s *Service) forgotPassword(ctx context.Context, ip, email string) error {
	fields := map[string]string{}
	email = checkEmail(email, fields)
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	if err := take(ctx, s.mailsPerIP, ipKey(ip), s.mailsPerEmail, email); err != nil {
		return err
	}
	s.inBackground("reset mail", func(ctx context.Context) error {
		var userID string
		err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		link, err := s.newLink(ctx, userID, "reset", resetTTL)
		if err != nil {
			return err
		}
		return s.mailer.Send(ctx, resetMail(email, link))
	})
	return nil
}

func (s *Service) allowVerificationMail(ctx context.Context, ip, email string) error {
	if err := take(ctx, s.mailsPerIP, ipKey(ip), s.mailsPerEmail, email); err != nil {
		return err
	}
	var sent int
	if err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM email_tokens WHERE purpose = 'verify' AND created_at > now() - interval '24 hours'`,
	).Scan(&sent); err != nil {
		return err
	}
	// shortcut: requests at the same moment can pass this together and exceed
	// the cap by a few mails. Take an advisory lock if the cap must be exact.
	if sent >= s.cfg.VerificationsPerDay {
		return errDailyCap
	}
	return nil
}

func (s *Service) sendVerification(ctx context.Context, email string, registering bool) error {
	var userID string
	var verified bool
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email_verified_at IS NOT NULL FROM users WHERE email = $1`, email).Scan(&userID, &verified)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if verified {
		if !registering {
			return nil
		}
		return s.mailer.Send(ctx, alreadyRegisteredMail(email, s.cfg.WebBaseURL))
	}
	link, err := s.newLink(ctx, userID, "verify", verifyTTL)
	if err != nil {
		return err
	}
	return s.mailer.Send(ctx, verificationMail(email, link))
}

// newLink stores a one-time token. The token sits behind the "#", so browsers
// never send it to the web host.
func (s *Service) newLink(ctx context.Context, userID, purpose string, ttl time.Duration) (string, error) {
	token, hash := newToken()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO email_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		userID, purpose, hash, time.Now().Add(ttl)); err != nil {
		return "", err
	}
	path := map[string]string{"verify": "verifikasi", "reset": "atur-ulang"}[purpose]
	return s.cfg.WebBaseURL + "/#/" + path + "?token=" + token, nil
}

// inBackground keeps mail out of the response time, which would otherwise tell
// a registered address from an unknown one.
func (s *Service) inBackground(what string, work func(context.Context) error) {
	s.background.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		select {
		case s.mailSlots <- struct{}{}:
			defer func() { <-s.mailSlots }()
		case <-ctx.Done():
			s.log.Error("mail dropped, too many waiting", "what", what)
			return
		}
		if err := work(ctx); err != nil {
			s.log.Error("mail failed", "what", what, "error", httpx.SafeError(err))
		}
	})
}

// verifyEmail confirms an address and returns the resulting account status.
// The password proves that the reader of the mail is who registered.
func (s *Service) verifyEmail(ctx context.Context, ip, token, password string) (string, error) {
	fields := map[string]string{}
	checkPassword(password, fields)
	if len(fields) > 0 {
		return "", httpx.Invalid(fields)
	}
	if err := s.triesPerIP.allow(ctx, ipKey(ip)); err != nil {
		return "", err
	}
	var userID, hash string
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.password_hash FROM email_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1 AND t.purpose = 'verify' AND t.used_at IS NULL AND t.expires_at > now()`,
		hashToken(token)).Scan(&userID, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errLink
	}
	if err != nil {
		return "", err
	}
	if err := s.triesPerAccount.allow(ctx, userID); err != nil {
		return "", err
	}
	ok, err := s.hasher.verify(ctx, password, hash)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errWrongPassword
	}

	var status string
	var queued bool
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		// The hash condition catches a reset that finished in the meantime.
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM users WHERE id = $1 AND password_hash = $2 FOR UPDATE`, userID, hash).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			return errLink
		}
		if err != nil {
			return err
		}
		if err := useTokens(ctx, tx, userID); err != nil {
			return err
		}
		status, queued, err = s.confirmEmail(ctx, tx, userID)
		return err
	})
	if err == nil && queued {
		s.tellAdmin()
	}
	return status, err
}

// resetPassword sets a new password, which also confirms the address and ends
// every session.
func (s *Service) resetPassword(ctx context.Context, ip, token, password string) (string, error) {
	fields := map[string]string{}
	checkNewPassword(password, fields)
	if len(fields) > 0 {
		return "", httpx.Invalid(fields)
	}
	if err := s.triesPerIP.allow(ctx, ipKey(ip)); err != nil {
		return "", err
	}
	hash, err := s.hasher.hash(ctx, password)
	if err != nil {
		return "", err
	}

	var status string
	var queued bool
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		tokenHash := hashToken(token)
		var userID string
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM users WHERE id = (SELECT user_id FROM email_tokens WHERE token_hash = $1) FOR UPDATE`,
			tokenHash).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			return errLink
		}
		if err != nil {
			return err
		}
		// Read again now that the account is locked: a second request with the
		// same link sees it used.
		var usable bool
		if err := tx.QueryRowContext(ctx, `
			SELECT purpose = 'reset' AND used_at IS NULL AND expires_at > now()
			FROM email_tokens WHERE token_hash = $1`, tokenHash).Scan(&usable); err != nil {
			return err
		}
		if !usable {
			return errLink
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash); err != nil {
			return err
		}
		if err := useTokens(ctx, tx, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
			return err
		}
		status, queued, err = s.confirmEmail(ctx, tx, userID)
		return err
	})
	if err == nil && queued {
		s.tellAdmin()
	}
	return status, err
}

// useTokens retires every outstanding email link of the account.
func useTokens(ctx context.Context, tx *sql.Tx, userID string) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE email_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, userID)
	return err
}

type execQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// confirmEmail marks the address verified. The admin needs no approval; anyone
// else is queued when this was the moment the address got verified.
func (s *Service) confirmEmail(ctx context.Context, q execQuerier, userID string) (status string, queued bool, err error) {
	var first bool
	err = q.QueryRowContext(ctx, `
		WITH before AS (SELECT email_verified_at IS NULL AS unverified FROM users WHERE id = $1)
		UPDATE users SET
			email_verified_at = coalesce(email_verified_at, now()),
			decided_at = CASE WHEN email = $2 AND status <> 'active' THEN now() ELSE decided_at END,
			status = CASE WHEN email = $2 THEN 'active' ELSE status END,
			updated_at = now()
		WHERE id = $1 RETURNING status, (SELECT unverified FROM before)`,
		userID, s.cfg.AdminEmail).Scan(&status, &first)
	return status, first && status == "pending", err
}

func (s *Service) login(ctx context.Context, ip, userAgent, email, password string) (session, error) {
	fields := map[string]string{}
	email = checkEmail(email, fields)
	checkPassword(password, fields)
	if len(fields) > 0 {
		return session{}, httpx.Invalid(fields)
	}
	if err := take(ctx, s.triesPerIP, ipKey(ip), s.triesPerAccount, email); err != nil {
		return session{}, err
	}

	u := user{Email: email}
	hash, status, verified := s.hasher.dummy, "", false
	err := s.db.QueryRowContext(ctx, `
		SELECT id, display_name, password_hash, status, email_verified_at IS NOT NULL FROM users WHERE email = $1`,
		email).Scan(&u.ID, &u.DisplayName, &hash, &status, &verified)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return session{}, err
	}
	ok, err := s.hasher.verify(ctx, password, hash)
	if err != nil {
		return session{}, err
	}
	if !ok || u.ID == "" {
		return session{}, errCredentials
	}
	if err := s.triesPerAccount.forget(ctx, email); err != nil {
		return session{}, err
	}

	// ADMIN_EMAIL may have been set after this account was verified.
	if verified && status != "active" && email == s.cfg.AdminEmail {
		if status, _, err = s.confirmEmail(ctx, s.db, u.ID); err != nil {
			return session{}, err
		}
	}
	switch {
	case !verified:
		return session{}, errUnverified
	case status == "pending":
		return session{}, errPending
	case status != "active":
		return session{}, errRejected
	}

	token, tokenHash := newToken()
	// The conditions hold off a login that raced with a password reset or a
	// revoked approval.
	var family string
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO refresh_tokens (user_id, family_id, token_hash, user_agent, expires_at)
		SELECT id, gen_random_uuid(), $3, $4, $5 FROM users
		WHERE id = $1 AND password_hash = $2 AND status = 'active' FOR SHARE
		RETURNING family_id`,
		u.ID, hash, tokenHash, trimUserAgent(userAgent), time.Now().Add(s.cfg.RefreshTTL)).Scan(&family)
	if errors.Is(err, sql.ErrNoRows) {
		return session{}, errCredentials
	}
	if err != nil {
		return session{}, err
	}
	return s.newSession(u, family, token)
}

// refresh exchanges a refresh token for a new pair. Using a token twice means
// it was copied, so that ends the whole family.
func (s *Service) refresh(ctx context.Context, userAgent, token string) (session, error) {
	var (
		u        user
		family   string
		newRaw   string
		rejected error
	)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		tokenHash := hashToken(token)
		var status string
		// Locking the account makes refresh, logout and reset take turns.
		err := tx.QueryRowContext(ctx, `
			SELECT id, email, display_name, status FROM users
			WHERE id = (SELECT user_id FROM refresh_tokens WHERE token_hash = $1) FOR UPDATE`,
			tokenHash).Scan(&u.ID, &u.Email, &u.DisplayName, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return errSession
		}
		if err != nil {
			return err
		}
		var revoked, expired, justRotated bool
		if err := tx.QueryRowContext(ctx, `
			SELECT t.family_id, t.revoked_at IS NOT NULL, t.expires_at <= now(),
				coalesce(t.revoked_at > now() - make_interval(secs => $2), false) AND EXISTS (
					SELECT 1 FROM refresh_tokens live WHERE live.family_id = t.family_id AND live.revoked_at IS NULL)
			FROM refresh_tokens t WHERE t.token_hash = $1`,
			tokenHash, rotationGrace.Seconds()).Scan(&family, &revoked, &expired, &justRotated); err != nil {
			return err
		}
		if justRotated {
			return errRefreshConflict
		}
		if revoked || expired || status != "active" {
			// Reported after the commit; returning it here would undo this.
			rejected = errSession
			return revokeFamily(ctx, tx, family)
		}

		if _, err := tx.ExecContext(ctx,
			`UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1`, tokenHash); err != nil {
			return err
		}
		var newHash []byte
		newRaw, newHash = newToken()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO refresh_tokens (user_id, family_id, token_hash, user_agent, expires_at)
			VALUES ($1, $2, $3, $4, $5)`,
			u.ID, family, newHash, trimUserAgent(userAgent), time.Now().Add(s.cfg.RefreshTTL))
		return err
	})
	if err == nil {
		err = rejected
	}
	if err != nil {
		return session{}, err
	}
	return s.newSession(u, family, newRaw)
}

// logout ends the session of the token. An unknown token is already logged out.
func (s *Service) logout(ctx context.Context, token string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		tokenHash := hashToken(token)
		var family string
		err := tx.QueryRowContext(ctx, `
			SELECT t.family_id FROM refresh_tokens t JOIN users u ON u.id = t.user_id
			WHERE t.token_hash = $1 FOR UPDATE OF u`, tokenHash).Scan(&family)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return revokeFamily(ctx, tx, family)
	})
}

func revokeFamily(ctx context.Context, tx *sql.Tx, family string) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL`, family)
	return err
}

func (s *Service) newSession(u user, sessionID, refreshToken string) (session, error) {
	access, err := signAccessToken(s.cfg.AccessSecret, u.ID, sessionID, time.Now(), s.cfg.AccessTTL)
	if err != nil {
		return session{}, err
	}
	return session{
		AccessToken: access, ExpiresIn: int(s.cfg.AccessTTL.Seconds()), RefreshToken: refreshToken, User: u,
	}, nil
}

// Cleanup removes expired tokens and accounts that stayed unverified for a
// week, and windows of attempts that ended. Revoked refresh tokens stay until they expire: they detect reuse.
func (s *Service) Cleanup(ctx context.Context) error {
	for _, query := range []string{
		`DELETE FROM rate_limits WHERE reset_at < now()`,
		`DELETE FROM email_tokens WHERE expires_at < now()`,
		`DELETE FROM refresh_tokens WHERE expires_at < now()`,
		`DELETE FROM users WHERE email_verified_at IS NULL AND created_at < now() - interval '7 days'`,
	} {
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) inTx(ctx context.Context, work func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := work(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// take spends one event of both limits, the address first.
func take(ctx context.Context, perIP *limiter, ip string, perAccount *limiter, account string) error {
	if err := perIP.allow(ctx, ip); err != nil {
		return err
	}
	return perAccount.allow(ctx, account)
}

func trimUserAgent(ua string) string {
	return strings.ToValidUTF8(ua[:min(len(ua), maxUserAgent)], "")
}
