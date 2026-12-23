//go:build integration

package main

import (
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"

	"arta-api/internal/httpx"
)

// Needs TEST_DATABASE_URL pointing at a throwaway database: it migrates up,
// down and up again.
func TestMigrationsAndReadiness(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is required")
	}

	for _, command := range []string{"up", "up", "down", "down", "up", "version"} {
		if err := run(url, []string{command}); err != nil {
			t.Fatalf("migrate %s: %v", command, err)
		}
	}

	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	var extensions int
	err = db.QueryRow(`SELECT count(*) FROM pg_extension WHERE extname IN ('citext', 'vector')`).Scan(&extensions)
	if err != nil || extensions != 2 {
		t.Fatalf("extensions = %d, %v", extensions, err)
	}

	gin.SetMode(gin.TestMode)
	router, err := httpx.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil, db.PingContext)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ready = %d %s", w.Code, w.Body)
	}
}
