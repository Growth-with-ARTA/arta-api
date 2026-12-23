package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const origin = "http://localhost:8081"

func testRouter(t *testing.T, logs *bytes.Buffer, pingErr error) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewJSONHandler(logs, nil))
	r, err := NewRouter(log, []string{origin}, []string{"10.0.0.0/8"}, func(context.Context) error { return pingErr })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func do(r http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("not the error format: %q", w.Body.String())
	}
	return body.Error.Code
}

func TestHealth(t *testing.T) {
	var logs bytes.Buffer
	up := testRouter(t, &logs, nil)
	if w := do(up, "GET", "/health/live", nil); w.Code != http.StatusOK {
		t.Fatalf("live = %d", w.Code)
	}
	if w := do(up, "GET", "/health/ready", nil); w.Code != http.StatusOK {
		t.Fatalf("ready = %d", w.Code)
	}

	down := testRouter(t, &logs, errors.New("connection refused"))
	if w := do(down, "GET", "/health/live", nil); w.Code != http.StatusOK {
		t.Fatalf("live without database = %d", w.Code)
	}
	w := do(down, "GET", "/health/ready", nil)
	if w.Code != http.StatusServiceUnavailable || errorCode(t, w) != "not_ready" {
		t.Fatalf("ready without database = %d %s", w.Code, w.Body)
	}
}

func TestErrorFormat(t *testing.T) {
	var logs bytes.Buffer
	r := testRouter(t, &logs, nil)
	r.GET("/panic", func(*gin.Context) { panic("amount 1500000") })

	for _, tt := range []struct {
		method, path, code string
		status             int
	}{
		{"GET", "/nope", "not_found", 404},
		{"POST", "/health/live", "method_not_allowed", 405},
		{"GET", "/panic", "internal_error", 500},
	} {
		w := do(r, tt.method, tt.path, nil)
		if w.Code != tt.status || errorCode(t, w) != tt.code {
			t.Errorf("%s %s = %d %s", tt.method, tt.path, w.Code, w.Body)
		}
	}
	if strings.Contains(logs.String(), "1500000") {
		t.Error("panic value reached the log")
	}
}

func TestLogKeepsQueryAndTokenOut(t *testing.T) {
	var logs bytes.Buffer
	r := testRouter(t, &logs, nil)
	do(r, "GET", "/health/live?token=secretvalue", map[string]string{"Authorization": "Bearer secretvalue"})
	do(r, "GET", "/missing/secretvalue", nil)
	if strings.Contains(logs.String(), "secretvalue") {
		t.Fatalf("log leaks request data: %s", logs.String())
	}
	if !strings.Contains(logs.String(), `"route":"/health/live"`) {
		t.Fatalf("route missing from log: %s", logs.String())
	}
}

// Per-IP limits must not be avoidable by inventing an X-Forwarded-For.
func TestClientIPOnlyFromTrustedProxy(t *testing.T) {
	var logs bytes.Buffer
	r := testRouter(t, &logs, nil)
	r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
	for remote, want := range map[string]string{
		"10.0.0.5:1234":    "203.0.113.7",
		"198.51.100.9:123": "198.51.100.9",
	} {
		req := httptest.NewRequest("GET", "/ip", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Body.String() != want {
			t.Errorf("client of %s = %s, want %s", remote, w.Body, want)
		}
	}
}

func TestCORS(t *testing.T) {
	var logs bytes.Buffer
	r := testRouter(t, &logs, nil)
	preflight := map[string]string{"Origin": origin, "Access-Control-Request-Method": "POST"}

	w := do(r, "OPTIONS", "/health/live", preflight)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("preflight = %d %v", w.Code, w.Header())
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatal("Authorization not allowed")
	}

	w = do(r, "GET", "/health/live", map[string]string{"Origin": origin})
	if w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatal("allowed origin not echoed")
	}

	w = do(r, "GET", "/health/live", map[string]string{"Origin": "http://evil.example"})
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unknown origin allowed")
	}
}

func TestDocs(t *testing.T) {
	var logs bytes.Buffer
	r := testRouter(t, &logs, nil)
	for path, want := range map[string]string{
		"/docs":                             "/docs/openapi.yaml",
		"/docs/openapi.yaml":                "openapi:",
		"/docs/assets/swagger-ui-bundle.js": "SwaggerUIBundle",
		"/docs/assets/swagger-ui.css":       ".swagger-ui",
	} {
		w := do(r, "GET", path, nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s = %d, want body containing %q", path, w.Code, want)
		}
	}
}
