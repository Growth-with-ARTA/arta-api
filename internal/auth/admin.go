package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/httpx"
)

// registration is all that the admin sees of another account.
type registration struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"display_name"`
	Email       string     `json:"email"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	DecidedAt   *time.Time `json:"decided_at"`
}

const registrationColumns = `id, display_name, email, status, created_at, decided_at`

func (r *registration) scan(row interface{ Scan(...any) error }) error {
	return row.Scan(&r.ID, &r.DisplayName, &r.Email, &r.Status, &r.CreatedAt, &r.DecidedAt)
}

func (s *Service) listRegistrations(c *gin.Context) {
	items, err := s.registrations(c.Request.Context(), c.DefaultQuery("status", "pending"))
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

// decide returns the handler that moves an account to status.
func (s *Service) decide(status string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			httpx.Answer(c, s.log, 0, nil, httpx.ErrNotFound)
			return
		}
		out, err := s.setStatus(c.Request.Context(), id.String(), status)
		httpx.Answer(c, s.log, http.StatusOK, out, err)
	}
}

// registrations lists verified accounts, the longest waiting first and past
// decisions newest first. The admin's own account is left out: there is
// nothing to decide about it.
func (s *Service) registrations(ctx context.Context, status string) ([]registration, error) {
	if status != "pending" && status != "active" && status != "rejected" {
		return nil, httpx.Invalid(map[string]string{"status": "Pakai pending, active, atau rejected."})
	}
	// shortcut: no paging. Add a cursor before there are 500 accounts.
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+registrationColumns+` FROM users
		WHERE status = $1 AND email_verified_at IS NOT NULL AND email <> $2
		ORDER BY decided_at DESC NULLS FIRST, created_at, id LIMIT 500`, status, s.cfg.AdminEmail)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []registration{}
	for rows.Next() {
		var r registration
		if err := r.scan(rows); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// setStatus approves or rejects a verified account. Repeating a decision
// changes nothing and sends nothing.
func (s *Service) setStatus(ctx context.Context, id, status string) (registration, error) {
	var r registration
	changed := false
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		err := r.scan(tx.QueryRowContext(ctx, `
			SELECT `+registrationColumns+` FROM users
			WHERE id = $1 AND email_verified_at IS NOT NULL FOR UPDATE`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if r.Email == s.cfg.AdminEmail {
			return errAdminAccount
		}
		if r.Status == status {
			return nil
		}
		changed = true
		if err := r.scan(tx.QueryRowContext(ctx, `
			UPDATE users SET status = $2, decided_at = now(), updated_at = now()
			WHERE id = $1 RETURNING `+registrationColumns, id, status)); err != nil {
			return err
		}
		if status == "active" {
			return nil
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id)
		return err
	})
	if err == nil && changed && status == "active" {
		s.inBackground("approval mail", func(ctx context.Context) error {
			return s.mailer.Send(ctx, approvedMail(r.Email, s.cfg.WebBaseURL))
		})
	}
	return r, err
}

// tellAdmin reports that an account joined the queue.
func (s *Service) tellAdmin() {
	if s.cfg.AdminEmail == "" {
		return
	}
	s.inBackground("queue mail", func(ctx context.Context) error {
		return s.mailer.Send(ctx, queueMail(s.cfg.AdminEmail, s.cfg.WebBaseURL))
	})
}
