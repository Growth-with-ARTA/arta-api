package auth

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/httpx"
)

// device is one place where the user is signed in: a family of refresh tokens.
type device struct {
	ID        string `json:"id"`
	UserAgent string `json:"user_agent"`
	// LastActiveAt is when the session was last renewed, which happens at least
	// once per access token that is used.
	LastActiveAt time.Time `json:"last_active_at"`
	Current      bool      `json:"current"`
}

func (s *Service) listSessions(c *gin.Context) {
	items, err := s.sessions(c.Request.Context(), UserID(c), c.GetString(sessionKey))
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

// sessions relies on rotation leaving one live token in every family.
func (s *Service) sessions(ctx context.Context, userID, current string) ([]device, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT family_id, user_agent, created_at, family_id::text = $2 AS current FROM refresh_tokens
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()
		ORDER BY current DESC, created_at DESC, id`, userID, current)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []device{}
	for rows.Next() {
		var d device
		if err := rows.Scan(&d.ID, &d.UserAgent, &d.LastActiveAt, &d.Current); err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (s *Service) endSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Answer(c, s.log, 0, nil, httpx.ErrNotFound)
		return
	}
	err = s.revokeSession(c.Request.Context(), UserID(c), id.String())
	httpx.Answer(c, s.log, http.StatusNoContent, nil, err)
}

func (s *Service) revokeSession(ctx context.Context, userID, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		// Takes turns with refresh, which could otherwise add a token that this
		// does not see.
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE refresh_tokens SET revoked_at = now()
			WHERE user_id = $1 AND family_id = $2 AND revoked_at IS NULL`, userID, id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n > 0 {
			return err
		}
		return httpx.ErrNotFound
	})
}

// deleteAccount removes the user and, through ON DELETE CASCADE, everything
// that belongs to them. A stolen session is not enough: it asks the password.
func (s *Service) deleteAccount(ctx context.Context, ip string, acc account, password string) error {
	fields := map[string]string{}
	checkPassword(password, fields)
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	if acc.IsAdmin {
		return errAdminDelete
	}
	// Shares its limits with login, so this is no second place to guess.
	if err := take(ctx, s.triesPerIP, ipKey(ip), s.triesPerAccount, acc.Email); err != nil {
		return err
	}
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, acc.ID).Scan(&hash); err != nil {
		return err
	}
	ok, err := s.hasher.verify(ctx, password, hash)
	if err != nil {
		return err
	}
	if !ok {
		// Not a 401: that would tell the app to renew its session and try again.
		return httpx.Invalid(map[string]string{"password": "Password salah."})
	}
	// The hash condition catches a password reset that finished meanwhile.
	result, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = $1 AND password_hash = $2`, acc.ID, hash)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return err
		}
		return errSession
	}
	return s.triesPerAccount.forget(ctx, acc.Email)
}
