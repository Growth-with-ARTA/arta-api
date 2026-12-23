package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const accountKey = "auth.account"

type account struct {
	user
	IsAdmin bool `json:"is_admin"`
}

// Authenticate lets a request pass only with a valid access token of an
// account that is active right now, so revoked access ends immediately and not
// when the token expires.
func (s *Service) Authenticate(c *gin.Context) {
	acc, err := s.authenticate(c.Request.Context(), c.GetHeader("Authorization"))
	if err != nil {
		s.answer(c, 0, nil, err)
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
	var acc account
	err = s.db.QueryRowContext(ctx,
		`SELECT id, email, display_name FROM users WHERE id = $1 AND status = 'active'`,
		userID).Scan(&acc.ID, &acc.Email, &acc.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		return account{}, errSession
	}
	acc.IsAdmin = s.cfg.AdminEmail != "" && acc.Email == s.cfg.AdminEmail
	return acc, err
}

// requireAdmin answers everyone else as if the path did not exist.
func (s *Service) requireAdmin(c *gin.Context) {
	if !current(c).IsAdmin {
		s.answer(c, 0, nil, errNotFound)
	}
}

// current is the account of a request that passed Authenticate.
func current(c *gin.Context) account { return c.MustGet(accountKey).(account) }

func me(c *gin.Context) { c.JSON(http.StatusOK, current(c)) }

func parseAccessToken(secret []byte, token string) (userID string, err error) {
	var claims jwt.RegisteredClaims
	_, err = jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired())
	return claims.Subject, err
}
