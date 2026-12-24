package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

const accountKey = "auth.account"

type account struct {
	user
	IsAdmin        bool `json:"is_admin"`
	PeriodStartDay int  `json:"period_start_day"`
	// Period is the one that today belongs to, where the user lives.
	Period period.Period `json:"period"`
}

const accountColumns = `id, email, display_name, period_start_day, timezone`

func (s *Service) scanAccount(row *sql.Row) (account, error) {
	var acc account
	var zone string
	if err := row.Scan(&acc.ID, &acc.Email, &acc.DisplayName, &acc.PeriodStartDay, &zone); err != nil {
		return account{}, err
	}
	today, err := period.DateIn(time.Now(), zone)
	if err != nil {
		return account{}, err
	}
	acc.IsAdmin = s.cfg.AdminEmail != "" && acc.Email == s.cfg.AdminEmail
	acc.Period = period.Containing(today, acc.PeriodStartDay)
	return acc, nil
}

// Authenticate lets a request pass only with a valid access token of an
// account that is active right now, so revoked access ends immediately and not
// when the token expires.
func (s *Service) Authenticate(c *gin.Context) {
	acc, err := s.authenticate(c.Request.Context(), c.GetHeader("Authorization"))
	if err != nil {
		httpx.Answer(c, s.log, 0, nil, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Set(accountKey, acc)
}

func (s *Service) authenticate(ctx context.Context, header string) (account, error) {
	scheme, token, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return account{}, errSession
	}
	userID, err := parseAccessToken(s.cfg.AccessSecret, token)
	if err != nil {
		return account{}, errSession
	}
	acc, err := s.scanAccount(s.db.QueryRowContext(ctx,
		`SELECT `+accountColumns+` FROM users WHERE id = $1 AND status = 'active'`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return account{}, errSession
	}
	return acc, err
}

// requireAdmin answers everyone else as if the path did not exist.
func (s *Service) requireAdmin(c *gin.Context) {
	if !current(c).IsAdmin {
		httpx.Answer(c, s.log, 0, nil, httpx.ErrNotFound)
	}
}

// current is the account of a request that passed Authenticate.
func current(c *gin.Context) account { return c.MustGet(accountKey).(account) }

// UserID is the owner of a request that passed Authenticate. Every query for
// user data takes its user_id from here.
func UserID(c *gin.Context) string { return current(c).ID }

// Me is what GET /me answers, for other endpoints that include it.
func Me(c *gin.Context) any { return current(c) }

func me(c *gin.Context) { c.JSON(http.StatusOK, current(c)) }

// profile holds the fields to change; the others stay as they are.
type profile struct {
	DisplayName    *string `json:"display_name"`
	PeriodStartDay *int    `json:"period_start_day"`
}

func (s *Service) updateProfile(ctx context.Context, userID string, in profile) (account, error) {
	fields := map[string]string{}
	if in.DisplayName != nil {
		*in.DisplayName = checkName(*in.DisplayName, fields)
	}
	if day := in.PeriodStartDay; day != nil && (*day < 1 || *day > period.MaxStartDay) {
		fields["period_start_day"] = "Pilih tanggal 1 sampai 28."
	}
	if len(fields) > 0 {
		return account{}, httpx.Invalid(fields)
	}
	return s.scanAccount(s.db.QueryRowContext(ctx, `
		UPDATE users SET display_name = coalesce($2, display_name),
			period_start_day = coalesce($3, period_start_day), updated_at = now()
		WHERE id = $1 RETURNING `+accountColumns, userID, in.DisplayName, in.PeriodStartDay))
}

func parseAccessToken(secret []byte, token string) (userID string, err error) {
	var claims jwt.RegisteredClaims
	_, err = jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired())
	return claims.Subject, err
}
