//go:build integration

package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"

	"arta-api/internal/httpx"
	"arta-api/internal/mail"
	"arta-api/migrations"
)

const (
	adminEmail = "admin@example.com"
	password   = "rahasia sekali"
)

type outbox struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (o *outbox) Send(_ context.Context, msg mail.Message) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sent = append(o.sent, msg)
	return nil
}

type env struct {
	*testing.T
	db     *sql.DB
	svc    *Service
	router *gin.Engine
	outbox *outbox
}

// setup gives every test its own database, because the migration test of
// cmd/migrate rolls back TEST_DATABASE_URL while this package runs.
func setup(t *testing.T) *env {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Fatal("TEST_DATABASE_URL is required")
	}
	server, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	name := "arta_auth_" + strings.ToLower(rand.Text())
	if _, err := server.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	box := &outbox{}
	svc := NewService(Config{
		AccessSecret: []byte("0123456789abcdef0123456789abcdef"), AccessTTL: 15 * time.Minute, RefreshTTL: 720 * time.Hour,
		AdminEmail: adminEmail, WebBaseURL: "https://web.example", VerificationsPerDay: 30,
	}, db, box, log)
	t.Cleanup(func() {
		svc.Wait()
		_ = db.Close()
		if _, err := server.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		_ = server.Close()
	})

	files, err := fs.Glob(migrations.FS, "*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		script, err := migrations.FS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(script)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}

	gin.SetMode(gin.TestMode)
	router, err := httpx.NewRouter(log, nil, nil, db.PingContext)
	if err != nil {
		t.Fatal(err)
	}
	svc.Register(router.Group("/api/v1"))
	return &env{T: t, db: db, svc: svc, router: router, outbox: box}
}

type reply struct {
	status int
	raw    string
	header http.Header
	body   struct {
		AccountStatus string `json:"account_status"`
		AccessToken   string `json:"access_token"`
		RefreshToken  string `json:"refresh_token"`
		User          user   `json:"user"`
		Error         struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
}

func (e *env) post(path string, in map[string]string) reply {
	e.Helper()
	return e.postFrom("192.0.2.1", path, in)
}

func (e *env) postFrom(ip, path string, in map[string]string) reply {
	e.Helper()
	raw, _ := json.Marshal(in)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/"+path, strings.NewReader(string(raw)))
	req.RemoteAddr = ip + ":1234"
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	e.svc.Wait()
	out := reply{status: w.Code, raw: w.Body.String(), header: w.Header()}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out.body); err != nil {
			e.Fatalf("%s answered %q", path, out.raw)
		}
	}
	return out
}

func (e *env) want(r reply, status int, code string) reply {
	e.Helper()
	if r.status != status || r.body.Error.Code != code {
		e.Fatalf("got %d %s, want %d %q", r.status, r.raw, status, code)
	}
	return r
}

func (e *env) exec(query string, args ...any) {
	e.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		e.Fatal(err)
	}
}

func (e *env) register(email string) {
	e.Helper()
	e.want(e.post("register", map[string]string{"email": email, "password": password, "display_name": "Budi"}), 202, "")
}

var linkPattern = regexp.MustCompile(`https://web\.example/#/(verifikasi|atur-ulang)\?token=(\S+)`)

// lastLink returns the page and token of the newest mail, which must be to email.
func (e *env) lastLink(email string) (page, token string) {
	e.Helper()
	if len(e.outbox.sent) == 0 {
		e.Fatal("no mail sent")
	}
	msg := e.outbox.sent[len(e.outbox.sent)-1]
	match := linkPattern.FindStringSubmatch(msg.Text)
	if msg.To != email || match == nil {
		e.Fatalf("last mail = %+v", msg)
	}
	return match[1], match[2]
}

func (e *env) login(email, pass string) reply {
	e.Helper()
	return e.post("login", map[string]string{"email": email, "password": pass})
}

func (e *env) refresh(token string) reply {
	e.Helper()
	return e.post("refresh", map[string]string{"refresh_token": token})
}

// activeUser registers, verifies and signs in an approved account.
func (e *env) activeUser(email string) reply {
	e.Helper()
	e.register(email)
	_, token := e.lastLink(email)
	e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 200, "")
	e.exec(`UPDATE users SET status = 'active' WHERE email = $1`, email)
	return e.want(e.login(email, password), 200, "")
}

func TestRegisterVerifyThenPending(t *testing.T) {
	e := setup(t)
	e.register("Budi@Example.com")
	if strings.Contains(e.outbox.sent[0].Text, "Budi") {
		t.Fatal("mail repeats the display name")
	}
	e.want(e.login("budi@example.com", password), 403, "email_unverified")

	page, token := e.lastLink("budi@example.com")
	if page != "verifikasi" {
		t.Fatalf("page = %s", page)
	}
	// The mailbox alone is not enough, and a typo does not burn the link.
	r := e.want(e.post("verify-email", map[string]string{"token": token, "password": "bukan passwordnya"}), 401, "invalid_credentials")
	if r.body.Error.Fields["password"] == "" {
		t.Fatal("no field message")
	}
	e.want(e.post("reset-password", map[string]string{"token": token, "password": "password baru saya"}), 400, "invalid_token")
	r = e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 200, "")
	if r.body.AccountStatus != "pending" {
		t.Fatalf("status = %s", r.raw)
	}
	e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 400, "invalid_token")

	r = e.want(e.login("BUDI@example.com", password), 403, "account_pending")
	if strings.Contains(r.raw, "token") {
		t.Fatal("pending account got a token")
	}
	e.want(e.login("budi@example.com", "salah sekali"), 401, "invalid_credentials")
	e.exec(`UPDATE users SET status = 'rejected'`)
	e.want(e.login("budi@example.com", password), 403, "account_rejected")

	var sessions int
	if err := e.db.QueryRow(`SELECT count(*) FROM refresh_tokens`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions = %d, %v", sessions, err)
	}
}

func TestAdminNeedsNoApproval(t *testing.T) {
	e := setup(t)
	e.register(adminEmail)
	e.want(e.login(adminEmail, password), 403, "email_unverified")
	_, token := e.lastLink(adminEmail)
	r := e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 200, "")
	if r.body.AccountStatus != "active" {
		t.Fatalf("status = %s", r.raw)
	}
	r = e.want(e.login(adminEmail, password), 200, "")
	if r.body.AccessToken == "" || r.body.RefreshToken == "" || r.body.User.Email != adminEmail || r.body.User.DisplayName != "Budi" {
		t.Fatalf("session = %s", r.raw)
	}
	if r.header.Get("Cache-Control") != "no-store" {
		t.Fatal("session may be cached")
	}

	// ADMIN_EMAIL filled in after the account was verified.
	e.exec(`UPDATE users SET status = 'pending', decided_at = NULL`)
	e.want(e.login(adminEmail, password), 200, "")
}

// Registering, resending and forgetting must not reveal who has an account.
func TestSameAnswerForKnownAndUnknown(t *testing.T) {
	e := setup(t)
	e.activeUser("ada@example.com")
	e.register("belum@example.com")
	mails := len(e.outbox.sent)

	same := func(path string, extra map[string]string, emails ...string) {
		t.Helper()
		var first *reply
		for _, email := range emails {
			in := map[string]string{"email": email}
			for k, v := range extra {
				in[k] = v
			}
			r := e.post(path, in)
			if first == nil {
				first = &r
			}
			if r.status != first.status || r.raw != first.raw {
				t.Errorf("%s: %s got %d %s, others %d %s", path, email, r.status, r.raw, first.status, first.raw)
			}
		}
	}
	same("register", map[string]string{"password": "password lain lagi", "display_name": "X"}, "ada@example.com", "belum@example.com", "baru@example.com")
	same("resend-verification", nil, "ada@example.com", "belum@example.com", "tidak@example.com")
	same("forgot-password", nil, "ada@example.com", "belum@example.com", "tidak@example.com")
	same("login", map[string]string{"password": "salah sekali"}, "ada@example.com", "belum@example.com", "tidak@example.com")

	// register mails all three, resend only the unverified one, forgot the two accounts.
	if got := len(e.outbox.sent) - mails; got != 6 {
		t.Errorf("mails = %d, want 6", got)
	}
	// Registering again changed nobody's password.
	e.want(e.login("ada@example.com", password), 200, "")
	e.want(e.login("belum@example.com", password), 403, "email_unverified")
}

func TestRefreshRotationAndReuse(t *testing.T) {
	e := setup(t)
	first := e.activeUser("budi@example.com").body.RefreshToken
	other := e.want(e.login("budi@example.com", password), 200, "").body.RefreshToken

	r := e.want(e.refresh(first), 200, "")
	second := r.body.RefreshToken
	if second == first || r.body.AccessToken == "" || r.body.User.Email != "budi@example.com" {
		t.Fatalf("rotation = %s", r.raw)
	}
	// Another tab that lost the race: refused, but the session survives.
	e.want(e.refresh(first), 409, "refresh_conflict")
	third := e.want(e.refresh(second), 200, "").body.RefreshToken

	// Later the old token can only be a copy: the whole family ends.
	e.exec(`UPDATE refresh_tokens SET revoked_at = revoked_at - interval '1 minute' WHERE revoked_at IS NOT NULL`)
	e.want(e.refresh(first), 401, "invalid_session")
	e.want(e.refresh(third), 401, "invalid_session")
	e.want(e.refresh("bukan token"), 401, "invalid_session")
	// The login on another device is a different family.
	other = e.want(e.refresh(other), 200, "").body.RefreshToken

	e.want(e.post("logout", map[string]string{"refresh_token": other}), 204, "")
	e.want(e.refresh(other), 401, "invalid_session")
	e.want(e.post("logout", map[string]string{"refresh_token": other}), 204, "")
}

func TestRefreshNeedsActiveAccountAndUnexpiredToken(t *testing.T) {
	e := setup(t)
	token := e.activeUser("budi@example.com").body.RefreshToken
	e.exec(`UPDATE users SET status = 'rejected'`)
	e.want(e.refresh(token), 401, "invalid_session")
	e.exec(`UPDATE users SET status = 'active'`)
	e.want(e.refresh(token), 401, "invalid_session")

	token = e.want(e.login("budi@example.com", password), 200, "").body.RefreshToken
	e.exec(`UPDATE refresh_tokens SET expires_at = now()`)
	e.want(e.refresh(token), 401, "invalid_session")
}

func TestConcurrentRefreshRotatesOnce(t *testing.T) {
	e := setup(t)
	token := e.activeUser("budi@example.com").body.RefreshToken
	codes := make(chan error, 6)
	for range cap(codes) {
		go func() {
			_, err := e.svc.refresh(context.Background(), "", token)
			codes <- err
		}()
	}
	won := 0
	for range cap(codes) {
		switch err := <-codes; err {
		case nil:
			won++
		case errRefreshConflict:
		default:
			t.Errorf("err = %v", err)
		}
	}
	var live int
	if err := e.db.QueryRow(`SELECT count(*) FROM refresh_tokens WHERE revoked_at IS NULL`).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if won != 1 || live != 1 {
		t.Fatalf("winners = %d, live tokens = %d", won, live)
	}
}

func TestResetPassword(t *testing.T) {
	e := setup(t)
	const newPassword = "password baru saya"
	session := e.activeUser("budi@example.com").body.RefreshToken
	e.want(e.post("forgot-password", map[string]string{"email": "budi@example.com"}), 202, "")
	page, token := e.lastLink("budi@example.com")
	if page != "atur-ulang" {
		t.Fatalf("page = %s", page)
	}
	e.want(e.post("reset-password", map[string]string{"token": token, "password": "pendek"}), 422, "validation_failed")
	e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 400, "invalid_token")
	r := e.want(e.post("reset-password", map[string]string{"token": token, "password": newPassword}), 200, "")
	if r.body.AccountStatus != "active" {
		t.Fatalf("status = %s", r.raw)
	}
	e.want(e.refresh(session), 401, "invalid_session")
	e.want(e.login("budi@example.com", password), 401, "invalid_credentials")
	e.want(e.login("budi@example.com", newPassword), 200, "")
	e.want(e.post("reset-password", map[string]string{"token": token, "password": newPassword}), 400, "invalid_token")

	// The owner of an address that someone else registered gets it back, and
	// the reset counts as verification.
	e.register("sari@example.com")
	_, planted := e.lastLink("sari@example.com")
	e.want(e.post("forgot-password", map[string]string{"email": "sari@example.com"}), 202, "")
	_, token = e.lastLink("sari@example.com")
	r = e.want(e.post("reset-password", map[string]string{"token": token, "password": newPassword}), 200, "")
	if r.body.AccountStatus != "pending" {
		t.Fatalf("status = %s", r.raw)
	}
	e.want(e.post("verify-email", map[string]string{"token": planted, "password": newPassword}), 400, "invalid_token")

	e.want(e.post("forgot-password", map[string]string{"email": "sari@example.com"}), 202, "")
	_, token = e.lastLink("sari@example.com")
	e.exec(`UPDATE email_tokens SET expires_at = now()`)
	e.want(e.post("reset-password", map[string]string{"token": token, "password": newPassword}), 400, "invalid_token")
}

func TestLimits(t *testing.T) {
	e := setup(t)
	e.svc.cfg.VerificationsPerDay = 2
	e.register("a@example.com")
	e.register("b@example.com")
	in := map[string]string{"password": password, "display_name": "X"}
	for _, email := range []string{"a@example.com", "c@example.com"} {
		in["email"] = email
		e.want(e.post("register", in), 429, "registration_quota")
	}
	e.want(e.post("resend-verification", map[string]string{"email": "a@example.com"}), 429, "registration_quota")

	// a@ has used three of its five mails.
	for range 2 {
		e.want(e.post("forgot-password", map[string]string{"email": "a@example.com"}), 202, "")
	}
	r := e.want(e.post("forgot-password", map[string]string{"email": "a@example.com"}), 429, "rate_limited")
	if r.header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}

	for range 10 {
		e.want(e.login("a@example.com", "salah sekali"), 401, "invalid_credentials")
	}
	e.want(e.login("a@example.com", password), 429, "rate_limited")
	e.want(e.login("b@example.com", password), 403, "email_unverified")
}

func TestLimitsPerIP(t *testing.T) {
	for _, tt := range []struct {
		path   string
		max    int
		status int
		code   string
	}{
		{"forgot-password", 20, 202, ""},
		{"login", 30, 401, "invalid_credentials"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			e := setup(t)
			try := func(ip string, n int) reply {
				return e.postFrom(ip, tt.path, map[string]string{"email": fmt.Sprintf("u%d@example.com", n), "password": password})
			}
			for n := range tt.max {
				e.want(try("192.0.2.1", n), tt.status, tt.code)
			}
			e.want(try("192.0.2.1", tt.max), 429, "rate_limited")
			e.want(try("192.0.2.2", tt.max), tt.status, tt.code)
		})
	}
}

func TestValidation(t *testing.T) {
	e := setup(t)
	r := e.want(e.post("register", map[string]string{"email": "budi", "password": "pendek", "display_name": " "}), 422, "validation_failed")
	if len(r.body.Error.Fields) != 3 {
		t.Fatalf("fields = %v", r.body.Error.Fields)
	}
	e.want(e.post("register", map[string]string{"email": "a@example.com", "password": password, "display_name": strings.Repeat("x", maxBody)}), 400, "invalid_json")
	if len(e.outbox.sent) != 0 {
		t.Fatal("mail sent for invalid input")
	}
}

func TestCleanup(t *testing.T) {
	e := setup(t)
	e.activeUser("aktif@example.com")
	e.register("lama@example.com")
	e.register("baru@example.com")
	e.exec(`UPDATE users SET created_at = now() - interval '8 days' WHERE email <> 'baru@example.com'`)
	e.exec(`INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at, revoked_at)
		SELECT id, gen_random_uuid(), '\x01'::bytea, now() - interval '1 day', NULL FROM users WHERE email = 'aktif@example.com'
		UNION ALL
		SELECT id, gen_random_uuid(), '\x02'::bytea, now() + interval '1 day', now() FROM users WHERE email = 'aktif@example.com'`)
	if err := e.svc.Cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	var users string
	var tokens int
	if err := e.db.QueryRow(`SELECT string_agg(email::text, ',' ORDER BY email), (SELECT count(*) FROM refresh_tokens) FROM users`).Scan(&users, &tokens); err != nil {
		t.Fatal(err)
	}
	if users != "aktif@example.com,baru@example.com" || tokens != 2 {
		t.Fatalf("users = %s, refresh tokens = %d", users, tokens)
	}
}
