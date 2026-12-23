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

// NewRouter builds the HTTP surface that every feature shares; features add
// their routes under /api/v1. Only trustedProxies may tell the client address
// through X-Forwarded-For. ping reports whether the database answers.
func NewRouter(log *slog.Logger, webOrigins, trustedProxies []string, ping func(context.Context) error) (*gin.Engine, error) {
	r := gin.New()
	if err := r.SetTrustedProxies(trustedProxies); err != nil {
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
