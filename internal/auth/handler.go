package auth

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"arta-api/internal/httpx"
)

const maxBody = 16 << 10

// Register adds the /auth, /me and /admin endpoints.
func (s *Service) Register(api *gin.RouterGroup) {
	g := api.Group("/auth", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	})
	g.POST("/register", handle(s, func(c *gin.Context, in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}) (int, any, error) {
		return mailSent(s.register(c.Request.Context(), c.ClientIP(), in.Email, in.Password, in.DisplayName))
	}))
	g.POST("/resend-verification", handle(s, func(c *gin.Context, in struct {
		Email string `json:"email"`
	}) (int, any, error) {
		return mailSent(s.resendVerification(c.Request.Context(), c.ClientIP(), in.Email))
	}))
	g.POST("/forgot-password", handle(s, func(c *gin.Context, in struct {
		Email string `json:"email"`
	}) (int, any, error) {
		return mailSent(s.forgotPassword(c.ClientIP(), in.Email))
	}))
	g.POST("/verify-email", handle(s, func(c *gin.Context, in tokenAndPassword) (int, any, error) {
		return accountStatus(s.verifyEmail(c.Request.Context(), c.ClientIP(), in.Token, in.Password))
	}))
	g.POST("/reset-password", handle(s, func(c *gin.Context, in tokenAndPassword) (int, any, error) {
		return accountStatus(s.resetPassword(c.Request.Context(), c.ClientIP(), in.Token, in.Password))
	}))
	g.POST("/login", handle(s, func(c *gin.Context, in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}) (int, any, error) {
		out, err := s.login(c.Request.Context(), c.ClientIP(), c.Request.UserAgent(), in.Email, in.Password)
		return http.StatusOK, out, err
	}))
	g.POST("/refresh", handle(s, func(c *gin.Context, in refreshToken) (int, any, error) {
		out, err := s.refresh(c.Request.Context(), c.Request.UserAgent(), in.RefreshToken)
		return http.StatusOK, out, err
	}))
	g.POST("/logout", handle(s, func(c *gin.Context, in refreshToken) (int, any, error) {
		return http.StatusNoContent, nil, s.logout(c.Request.Context(), in.RefreshToken)
	}))

	signedIn := api.Group("", s.Authenticate)
	signedIn.GET("/me", me)
	admin := signedIn.Group("/admin", s.requireAdmin)
	admin.GET("/registrations", s.listRegistrations)
	admin.POST("/registrations/:id/approve", s.decide("active"))
	admin.POST("/registrations/:id/reject", s.decide("rejected"))
}

type tokenAndPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type refreshToken struct {
	RefreshToken string `json:"refresh_token"`
}

// mailSent is the one answer for registered and unknown addresses.
func mailSent(err error) (int, any, error) {
	return http.StatusAccepted, gin.H{"status": "email_sent"}, err
}

func accountStatus(status string, err error) (int, any, error) {
	return http.StatusOK, gin.H{"account_status": status}, err
}

func handle[In any](s *Service, work func(*gin.Context, In) (int, any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in In
		if err := json.NewDecoder(c.Request.Body).Decode(&in); err != nil {
			httpx.Fail(c, http.StatusBadRequest, "invalid_json", "Permintaan tidak bisa dibaca.", nil)
			return
		}
		status, out, err := work(c, in)
		s.answer(c, status, out, err)
	}
}

// answer writes out, or the error in the API format.
func (s *Service) answer(c *gin.Context, status int, out any, err error) {
	var failure *apiError
	switch {
	case err == nil && out == nil:
		c.Status(status)
	case err == nil:
		c.JSON(status, out)
	case errors.As(err, &failure):
		if failure.retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(failure.retryAfter.Seconds()))))
		}
		httpx.Fail(c, failure.status, failure.code, failure.message, failure.fields)
	default:
		s.log.Error("request failed", "route", c.FullPath(), "error", safeError(err))
		httpx.Fail(c, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan di server.", nil)
	}
}
