package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"arta-api/internal/httpx"
)

// Register adds the /auth, /me and /admin endpoints.
func (s *Service) Register(api *gin.RouterGroup) {
	g := api.Group("/auth", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
	})
	g.POST("/register", httpx.Handle(s.log, func(c *gin.Context, in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}) (int, any, error) {
		return mailSent(s.register(c.Request.Context(), c.ClientIP(), in.Email, in.Password, in.DisplayName))
	}))
	g.POST("/resend-verification", httpx.Handle(s.log, func(c *gin.Context, in struct {
		Email string `json:"email"`
	}) (int, any, error) {
		return mailSent(s.resendVerification(c.Request.Context(), c.ClientIP(), in.Email))
	}))
	g.POST("/forgot-password", httpx.Handle(s.log, func(c *gin.Context, in struct {
		Email string `json:"email"`
	}) (int, any, error) {
		return mailSent(s.forgotPassword(c.Request.Context(), c.ClientIP(), in.Email))
	}))
	g.POST("/verify-email", httpx.Handle(s.log, func(c *gin.Context, in tokenAndPassword) (int, any, error) {
		return accountStatus(s.verifyEmail(c.Request.Context(), c.ClientIP(), in.Token, in.Password))
	}))
	g.POST("/reset-password", httpx.Handle(s.log, func(c *gin.Context, in tokenAndPassword) (int, any, error) {
		return accountStatus(s.resetPassword(c.Request.Context(), c.ClientIP(), in.Token, in.Password))
	}))
	g.POST("/login", httpx.Handle(s.log, func(c *gin.Context, in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}) (int, any, error) {
		out, err := s.login(c.Request.Context(), c.ClientIP(), c.Request.UserAgent(), in.Email, in.Password)
		return http.StatusOK, out, err
	}))
	g.POST("/refresh", httpx.Handle(s.log, func(c *gin.Context, in refreshToken) (int, any, error) {
		out, err := s.refresh(c.Request.Context(), c.Request.UserAgent(), in.RefreshToken)
		return http.StatusOK, out, err
	}))
	g.POST("/logout", httpx.Handle(s.log, func(c *gin.Context, in refreshToken) (int, any, error) {
		return http.StatusNoContent, nil, s.logout(c.Request.Context(), in.RefreshToken)
	}))

	signedIn := api.Group("", s.Authenticate)
	signedIn.GET("/me", me)
	signedIn.PATCH("/me", httpx.Handle(s.log, func(c *gin.Context, in profile) (int, any, error) {
		out, err := s.updateProfile(c.Request.Context(), UserID(c), in)
		return http.StatusOK, out, err
	}))
	signedIn.PUT("/me/ai-consent", httpx.Handle(s.log, func(c *gin.Context, in struct {
		Enabled   *bool `json:"enabled"`
		WebSearch *bool `json:"web_search"` // left out: stays as it is
	}) (int, any, error) {
		out, err := s.setAIConsent(c.Request.Context(), UserID(c), in.Enabled, in.WebSearch)
		return http.StatusOK, out, err
	}))
	signedIn.DELETE("/me", httpx.Handle(s.log, func(c *gin.Context, in struct {
		Password string `json:"password"`
	}) (int, any, error) {
		return http.StatusNoContent, nil, s.deleteAccount(c.Request.Context(), c.ClientIP(), current(c), in.Password)
	}))
	signedIn.GET("/auth/sessions", s.listSessions)
	signedIn.DELETE("/auth/sessions/:id", s.endSession)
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
