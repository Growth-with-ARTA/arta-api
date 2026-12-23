package httpx

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"arta-api/internal/apidocs"
)

func typeName(v any) string { return fmt.Sprintf("%T", v) }

// NewRouter builds the whole HTTP surface. ping reports whether the database
// answers.
func NewRouter(log *slog.Logger, webOrigins []string, ping func(context.Context) error) (*gin.Engine, error) {
	r := gin.New()
	// shortcut: no proxy is trusted, so ClientIP is Caddy's address in
	// production. Trust the proxy network when per-IP limits arrive (F1.2).
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	r.HandleMethodNotAllowed = true
	r.Use(logRequests(log), recoverPanics(log), cors(webOrigins))

	r.NoRoute(func(c *gin.Context) {
		Fail(c, http.StatusNotFound, "not_found", "Alamat tidak ditemukan.", nil)
	})
	r.NoMethod(func(c *gin.Context) {
		Fail(c, http.StatusMethodNotAllowed, "method_not_allowed", "Metode tidak didukung.", nil)
	})

	r.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/health/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			log.Warn("database not ready", "error", err)
			Fail(c, http.StatusServiceUnavailable, "not_ready", "Database belum siap.", nil)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	apidocs.Register(r)
	return r, nil
}
