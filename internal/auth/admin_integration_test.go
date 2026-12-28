//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type profileReply struct {
	user
	IsAdmin bool `json:"is_admin"`
}

type listing struct {
	Items []registration `json:"items"`
}

// call sends a request without a body and decodes the answer into out.
func (e *env) call(method, path, token string, status int, code string, out any) string {
	e.Helper()
	return e.send(method, path, token, "", status, code, out)
}

func (e *env) send(method, path, token, body string, status int, code string, out any) string {
	e.Helper()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	e.svc.Wait()
	var failure struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &failure)
	if w.Code != status || failure.Error.Code != code {
		e.Fatalf("%s %s: got %d %s, want %d %q", method, path, w.Code, w.Body, status, code)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			e.Fatal(err)
		}
	}
	return w.Body.String()
}

func (e *env) admin() string {
	e.Helper()
	e.register(adminEmail)
	_, token := e.lastLink(adminEmail)
	e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 200, "")
	return e.want(e.login(adminEmail, password), 200, "").body.AccessToken
}

// waiting registers and verifies an account and returns its place in the queue.
func (e *env) waiting(admin, email string) registration {
	e.Helper()
	e.register(email)
	_, token := e.lastLink(email)
	e.want(e.post("verify-email", map[string]string{"token": token, "password": password}), 200, "")
	return e.find(admin, "pending", email)
}

func (e *env) list(admin, status string) []registration {
	e.Helper()
	var l listing
	e.call("GET", "/admin/registrations?status="+status, admin, 200, "", &l)
	return l.Items
}

func (e *env) find(admin, status, email string) registration {
	e.Helper()
	for _, r := range e.list(admin, status) {
		if r.Email == email {
			return r
		}
	}
	e.Fatalf("%s is not %s", email, status)
	return registration{}
}

func (e *env) mailsTo(email, subject string) int {
	n := 0
	for _, m := range e.outbox.sent {
		if m.To == email && m.Subject == subject {
			n++
		}
	}
	return n
}

const (
	queueSubject    = "Ada pendaftar baru di ARTA"
	approvedSubject = "Akun ARTA Anda sudah aktif"
)

func TestMe(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	budi := e.activeUser("budi@example.com").body.AccessToken

	var acc profileReply
	e.call("GET", "/me", admin, 200, "", &acc)
	if !acc.IsAdmin || acc.Email != adminEmail {
		t.Fatalf("admin = %+v", acc)
	}
	e.call("GET", "/me", budi, 200, "", &acc)
	if acc.IsAdmin || acc.Email != "budi@example.com" || acc.DisplayName != "Budi" || acc.ID == "" {
		t.Fatalf("budi = %+v", acc)
	}
}

func TestProfile(t *testing.T) {
	e := setup(t)
	budi := e.activeUser("budi@example.com").body.AccessToken
	ada := e.activeUser("ada@example.com").body.AccessToken

	var acc map[string]any
	e.call("GET", "/me", budi, 200, "", &acc)
	if acc["period_start_day"] != 1.0 {
		t.Fatalf("first day = %v", acc)
	}
	patch := func(body string, status int, code string) map[string]any {
		t.Helper()
		out := map[string]any{}
		e.send("PATCH", "/me", budi, body, status, code, &out)
		return out
	}
	acc = patch(`{"period_start_day": 25}`, 200, "")
	period := acc["period"].(map[string]any)
	if acc["period_start_day"] != 25.0 || acc["display_name"] != "Budi" ||
		!strings.HasSuffix(period["start"].(string), "-25") || !strings.HasSuffix(period["end"].(string), "-24") {
		t.Fatalf("after the day = %v", acc)
	}
	acc = patch(`{"display_name": "  Budi S  "}`, 200, "")
	if acc["period_start_day"] != 25.0 || acc["display_name"] != "Budi S" {
		t.Fatalf("after the name = %v", acc)
	}
	for _, day := range []string{"0", "29", "-1"} {
		patch(`{"period_start_day": `+day+`}`, 422, "validation_failed")
	}
	patch(`{"display_name": " "}`, 422, "validation_failed")
	acc = patch(`{"gender": "male", "birth_place": " Bandung ", "birth_date": "1998-02-28"}`, 200, "")
	if acc["gender"] != "male" || acc["birth_place"] != "Bandung" || acc["birth_date"] != "1998-02-28" || acc["age"].(float64) < 28 {
		t.Fatalf("after the person = %v", acc)
	}
	for _, bad := range []string{`"gender": "x"`, `"birth_date": "3000-01-01"`, `"birth_date": "1998-02-30"`, `"birth_place": "a\nb"`, `"employment": "x"`, `"income_note": "` + strings.Repeat("a", 301) + `"`} {
		patch(`{`+bad+`}`, 422, "validation_failed")
	}
	acc = patch(`{"gender": "", "birth_place": "", "birth_date": ""}`, 200, "")
	if acc["gender"] != nil || acc["birth_place"] != nil || acc["birth_date"] != nil || acc["age"] != nil {
		t.Fatalf("after clearing = %v", acc)
	}
	acc = patch(`{"employment": "freelance", "supports_others": false}`, 200, "")
	if acc["employment"] != "freelance" || acc["supports_others"] != false {
		t.Fatalf("after the situation = %v", acc)
	}
	if acc = patch(`{"employment": ""}`, 200, ""); acc["employment"] != nil || acc["supports_others"] != false {
		t.Fatalf("after clearing the employment = %v", acc)
	}
	patch(`{"period_start_day": "25"}`, 400, "invalid_json")
	e.send("PATCH", "/me", "", `{}`, 401, "invalid_session", nil)
	// Neither the email nor the rights can be changed this way.
	patch(`{"email": "admin@example.com", "is_admin": true, "status": "rejected"}`, 200, "")

	e.call("GET", "/me", budi, 200, "", &acc)
	if acc["display_name"] != "Budi S" || acc["email"] != "budi@example.com" || acc["is_admin"] != false {
		t.Fatalf("in the end = %v", acc)
	}
	e.call("GET", "/me", ada, 200, "", &acc)
	if acc["period_start_day"] != 1.0 {
		t.Fatalf("someone else changed too: %v", acc)
	}
}

func TestAccessTokenChecks(t *testing.T) {
	e := setup(t)
	r := e.activeUser("budi@example.com")
	secret, now := e.svc.cfg.AccessSecret, time.Now()
	id := r.body.User.ID
	sign := func(method jwt.SigningMethod, key any, claims jwt.RegisteredClaims) string {
		t.Helper()
		token, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	later := jwt.NewNumericDate(now.Add(time.Hour))
	expired, _ := signAccessToken(secret, id, "", now.Add(-time.Hour), time.Minute)
	unknown, _ := signAccessToken(secret, "00000000-0000-4000-8000-000000000000", "", now, time.Hour)
	for name, token := range map[string]string{
		"none":          "",
		"garbage":       "abc",
		"refresh token": r.body.RefreshToken,
		"expired":       expired,
		"unknown user":  unknown,
		"other secret":  sign(jwt.SigningMethodHS256, []byte("another secret"), jwt.RegisteredClaims{Subject: id, ExpiresAt: later}),
		"unsigned":      sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, jwt.RegisteredClaims{Subject: id, ExpiresAt: later}),
		"other method":  sign(jwt.SigningMethodHS512, secret, jwt.RegisteredClaims{Subject: id, ExpiresAt: later}),
		"no expiry":     sign(jwt.SigningMethodHS256, secret, jwt.RegisteredClaims{Subject: id}),
	} {
		t.Run(name, func(t *testing.T) {
			e := *e
			e.T = t
			e.call("GET", "/me", token, 401, "invalid_session", nil)
		})
	}
}

func TestApproveThenRevoke(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	r := e.waiting(admin, "budi@example.com")
	if r.DisplayName != "Budi" || r.Status != "pending" || r.DecidedAt != nil || r.CreatedAt.IsZero() {
		t.Fatalf("queue = %+v", r)
	}
	if n := e.mailsTo(adminEmail, queueSubject); n != 1 {
		t.Fatalf("queue mails = %d", n)
	}
	path := "/admin/registrations/" + r.ID

	e.call("POST", path+"/approve", admin, 200, "", &r)
	if r.Status != "active" || r.DecidedAt == nil || len(e.list(admin, "pending")) != 0 {
		t.Fatalf("approved = %+v", r)
	}
	e.call("POST", path+"/approve", admin, 200, "", nil)
	if n := e.mailsTo(r.Email, approvedSubject); n != 1 {
		t.Fatalf("approval mails = %d", n)
	}
	session := e.want(e.login(r.Email, password), 200, "").body
	e.call("GET", "/me", session.AccessToken, 200, "", nil)

	// Revoking ends the session at once, although the access token has not expired.
	e.call("POST", path+"/reject", admin, 200, "", &r)
	if r.Status != "rejected" {
		t.Fatalf("revoked = %+v", r)
	}
	e.call("GET", "/me", session.AccessToken, 401, "invalid_session", nil)
	e.want(e.refresh(session.RefreshToken), 401, "invalid_session")
	e.want(e.login(r.Email, password), 403, "account_rejected")

	// Giving access back does not revive the old session.
	e.call("POST", path+"/approve", admin, 200, "", nil)
	e.want(e.refresh(session.RefreshToken), 401, "invalid_session")
	e.want(e.login(r.Email, password), 200, "")
	if n := e.mailsTo(r.Email, approvedSubject); n != 2 {
		t.Fatalf("approval mails = %d", n)
	}
}

func TestQueueOnlyHoldsVerifiedAccounts(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	e.register("belum@example.com")
	if got := e.list(admin, "pending"); len(got) != 0 {
		t.Fatalf("queue = %+v", got)
	}
	var id string
	if err := e.db.QueryRow(`SELECT id FROM users WHERE email = 'belum@example.com'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.call("POST", "/admin/registrations/"+id+"/approve", admin, 404, "not_found", nil)
	if n := e.mailsTo(adminEmail, queueSubject); n != 0 {
		t.Fatalf("queue mails = %d", n)
	}

	// A reset verifies the address too, but only the first one joins the queue.
	for range 2 {
		e.want(e.post("forgot-password", map[string]string{"email": "belum@example.com"}), 202, "")
		_, token := e.lastLink("belum@example.com")
		e.want(e.post("reset-password", map[string]string{"token": token, "password": password}), 200, "")
	}
	e.find(admin, "pending", "belum@example.com")
	if n := e.mailsTo(adminEmail, queueSubject); n != 1 {
		t.Fatalf("queue mails = %d", n)
	}
}

func TestAdminEndpointsAreHidden(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	budi := e.activeUser("budi@example.com").body.AccessToken
	r := e.waiting(admin, "ada@example.com")
	path := "/admin/registrations/" + r.ID

	unknown := e.call("GET", "/tidak-ada", budi, 404, "not_found", nil)
	for _, request := range [][2]string{
		{"GET", "/admin/registrations"}, {"POST", path + "/approve"}, {"POST", path + "/reject"},
	} {
		if got := e.call(request[0], request[1], budi, 404, "not_found", nil); got != unknown {
			t.Errorf("%s differs from an unknown path: %s", request[1], got)
		}
		e.call(request[0], request[1], "", 401, "invalid_session", nil)
	}
	e.find(admin, "pending", "ada@example.com")

	e.call("POST", "/admin/registrations/bukan-uuid/approve", admin, 404, "not_found", nil)
	e.call("POST", "/admin/registrations/00000000-0000-4000-8000-000000000000/reject", admin, 404, "not_found", nil)
	e.call("GET", "/admin/registrations?status=semua", admin, 422, "validation_failed", nil)
	if strings.Contains(e.call("GET", "/admin/registrations", admin, 200, "", nil), "password") {
		t.Error("listing leaks the password hash")
	}
}

func TestAdminAccountCannotBeRejected(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	var acc profileReply
	e.call(http.MethodGet, "/me", admin, 200, "", &acc)
	e.call("POST", "/admin/registrations/"+acc.ID+"/reject", admin, 409, "admin_account", nil)
	e.call("GET", "/me", admin, 200, "", nil)
	if got := e.list(admin, "active"); len(got) != 0 {
		t.Fatalf("active = %+v", got)
	}
}

func TestAIConsent(t *testing.T) {
	e := setup(t)
	budi := e.activeUser("budi@example.com").body.AccessToken
	ada := e.activeUser("ada@example.com").body.AccessToken
	at := func() (at *time.Time) {
		t.Helper()
		if err := e.db.QueryRow(`SELECT ai_consent_at FROM users WHERE email = 'budi@example.com'`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	put := func(body string, status int, code string) map[string]any {
		t.Helper()
		out := map[string]any{}
		e.send("PUT", "/me/ai-consent", budi, body, status, code, &out)
		return out
	}
	var acc map[string]any
	e.call("GET", "/me", budi, 200, "", &acc)
	if acc["ai_enabled"] != false || at() != nil {
		t.Fatalf("before anyone agreed = %v", acc)
	}
	put(`{}`, 422, "validation_failed")
	put(`{"enabled": null}`, 422, "validation_failed")

	if acc = put(`{"enabled": true}`, 200, ""); acc["ai_enabled"] != true || at() == nil {
		t.Fatalf("after agreeing = %v", acc)
	}
	agreed := *at()
	// Searching the web is asked for apart, and ends with the rest.
	if acc["web_search_enabled"] != false {
		t.Fatalf("the web is on by itself: %v", acc)
	}
	if acc = put(`{"enabled": true, "web_search": true}`, 200, ""); acc["web_search_enabled"] != true {
		t.Fatalf("with the web = %v", acc)
	}
	if acc = put(`{"enabled": true}`, 200, ""); acc["web_search_enabled"] != true {
		t.Fatalf("an older app turned the web off: %v", acc)
	}
	put(`{"enabled": true}`, 200, "")
	if acc = put(`{"enabled": false}`, 200, ""); acc["ai_enabled"] != false || acc["web_search_enabled"] != false || !at().Equal(agreed) {
		t.Fatalf("after withdrawing = %v, agreed at %v, was %v", acc, at(), agreed)
	}
	e.call("GET", "/me", ada, 200, "", &acc)
	if acc["ai_enabled"] != false {
		t.Fatalf("someone else = %v", acc)
	}
	e.send("PUT", "/me/ai-consent", "", `{"enabled": true}`, 401, "invalid_session", nil)
}
