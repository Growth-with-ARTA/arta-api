//go:build integration

package ledger

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

// Every table with a user_id is in the export, or listed here with the reason.
var notExported = map[string]string{
	"refresh_tokens":   "keys to the account; GET /auth/sessions shows the devices",
	"email_tokens":     "keys to the account",
	"embedding_jobs":   "bookkeeping of the search index; holds nothing the user wrote",
	"insight_attempts": "how often ARTA tried to write an insight; holds nothing the user wrote",
}

// Every column of users is in the profile of the export, or listed here.
var notInProfile = []string{"id", "password_hash", "status", "decided_at", "change_seq", "updated_at"}

func (e *env) strings(query string, args ...any) []string {
	e.Helper()
	rows, err := e.db.Query(query, args...)
	if err != nil {
		e.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (e *env) userTables() []string {
	e.Helper()
	tables := e.strings(`SELECT table_name FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'user_id' ORDER BY table_name`)
	if len(tables) < 6 {
		e.Fatalf("tables = %v", tables)
	}
	return tables
}

// fill gives a user one of everything, and the password "rahasia sekali".
func fill(e *env, name string) *books {
	e.Helper()
	b := open(e, name)
	b.post(b.transfer(b.bri, b.gopay, 100000, 1000))
	gone := b.post(b.expense(25000))
	b.patch(gone["id"], object{"version": 1, "deleted": true})
	e.do(201, "POST", "/recurring", b.token, b.internet("2026-12-20"))
	e.do(201, "POST", "/budgets", b.token, b.budget(b.food, 500000))
	e.do(201, "POST", "/wishes", b.token, b.wish(nil))
	laptop := e.do(201, "POST", "/goals", b.token, b.goal(nil))
	e.do(201, "POST", "/goal-entries", b.token, b.entry(laptop["id"], 50000, nil))
	e.do(201, "POST", "/accounts/"+b.bri+"/reconcile", b.token,
		object{"id": uuid.NewString(), "actual_balance": 890000, "recorded_balance": 899000})

	if _, err := e.db.Exec(`INSERT INTO ai_usage (user_id, day, requests)
		SELECT id, '2026-12-24', 2 FROM users WHERE email = $1`, name+"@example.com"); err != nil {
		e.Fatal(err)
	}

	for _, query := range []string{
		`INSERT INTO rag_chunks (user_id, source_type, source_id, title, content, content_hash, embedding_model, embedding, meaning_hash)
			SELECT id, 'note', gen_random_uuid()::text, 'Catatan', 'kopi', '', 'test', array_fill(0, ARRAY[1024])::vector, ''
			FROM users WHERE email = $1`,
		`INSERT INTO memories (user_id, id, content) SELECT id, gen_random_uuid(), 'Anda ngekos.' FROM users WHERE email = $1`,
		`INSERT INTO embedding_jobs (user_id) SELECT id FROM users WHERE email = $1`,
		`INSERT INTO insight_attempts (user_id, kind, period_start, attempts) SELECT id, 'month', '2026-11-01', 1 FROM users WHERE email = $1`,
		`INSERT INTO insights (user_id, period_start, period_end, data, content, model, provider, tokens_in, tokens_out, cost_usd)
			SELECT id, '2026-11-01', '2026-11-30', '{}', '{}', 'test', 'test', 1, 1, 0 FROM users WHERE email = $1`,
		`INSERT INTO conversations (user_id, id, title) SELECT id, gen_random_uuid(), 'Pengeluaran' FROM users WHERE email = $1`,
		`INSERT INTO messages (user_id, id, conversation_id, role, content)
			SELECT user_id, gen_random_uuid(), c.id, 'user', 'Berapa pengeluaran saya?'
			FROM conversations c JOIN users u ON u.id = c.user_id WHERE u.email = $1`,
	} {
		if _, err := e.db.Exec(query, name+"@example.com"); err != nil {
			e.Fatal(err)
		}
	}

	salt := make([]byte, 16)
	b64 := base64.RawStdEncoding.EncodeToString
	hash := fmt.Sprintf("$argon2id$v=19$m=64,t=1,p=1$%s$%s", b64(salt), b64(argon2.IDKey([]byte("rahasia sekali"), salt, 1, 64, 1, 32)))
	for _, query := range []string{
		`UPDATE users SET password_hash = $2 WHERE email = $1`,
		`INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at)
			SELECT id, gen_random_uuid(), $2::text::bytea, now() + interval '1 day' FROM users WHERE email = $1`,
		`INSERT INTO email_tokens (user_id, purpose, token_hash, expires_at)
			SELECT id, 'reset', $2::text::bytea, now() + interval '1 hour' FROM users WHERE email = $1`,
	} {
		value := hash
		if strings.HasPrefix(query, "INSERT") {
			value = name
		}
		if _, err := e.db.Exec(query, name+"@example.com", value); err != nil {
			e.Fatal(err)
		}
	}
	return b
}

func TestExport(t *testing.T) {
	e := setup(t)
	b := fill(e, "budi")
	fill(e, "ada")
	out := e.do(200, "GET", "/me/export", b.token, nil)

	for _, table := range e.userTables() {
		if _, excluded := notExported[table]; excluded == (out[table] != nil) {
			t.Errorf("%s: exported %v, excluded %v", table, out[table] != nil, excluded)
		}
	}
	profile := out["profile"].(object)
	columns := e.strings(`SELECT column_name FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'users'`)
	for _, column := range columns {
		name := strings.Replace(column, "created_at", "registered_at", 1)
		if _, exported := profile[name]; exported == slices.Contains(notInProfile, column) {
			t.Errorf("users.%s: exported %v", column, exported)
		}
	}

	if profile["email"] != "budi@example.com" || len(rows(out, "accounts")) != 3 || len(rows(out, "reconciliations")) != 1 {
		t.Fatalf("export = %v", out)
	}
	// The transfer, the deleted expense and the adjustment.
	list := rows(out, "transactions")
	if len(list) != 3 || !slices.ContainsFunc(list, func(r any) bool { return r.(object)["deleted"] == true }) {
		t.Fatalf("transactions = %v", list)
	}
	if text := fmt.Sprint(out); strings.Contains(text, "argon2") || strings.Contains(text, "ada@") {
		t.Fatalf("export holds what it must not: %s", text)
	}
}

func TestDeleteLeavesNothing(t *testing.T) {
	e := setup(t)
	budi, ada := fill(e, "budi"), fill(e, "ada")
	id := e.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]
	for _, table := range e.userTables() {
		if e.strings(`SELECT count(*) FROM `+table+` WHERE user_id = $1`, id)[0] == "0" {
			t.Fatalf("fill leaves %s empty, so this test would prove nothing about it", table)
		}
	}
	before := e.snapshot(ada.token)

	e.do(204, "DELETE", "/me", budi.token, object{"password": "rahasia sekali"})

	for _, table := range e.userTables() {
		if n := e.strings(`SELECT count(*) FROM `+table+` WHERE user_id = $1`, id)[0]; n != "0" {
			t.Errorf("%s still has %s rows", table, n)
		}
	}
	if len(e.strings(`SELECT id FROM users WHERE id = $1`, id)) != 0 {
		t.Error("the user is still there")
	}
	if !reflect.DeepEqual(e.snapshot(ada.token), before) {
		t.Error("the data of someone else changed")
	}
}

// snapshot is everything of a user that can be read, to see that it stays.
func (e *env) snapshot(token string) object {
	e.Helper()
	out := e.do(200, "GET", "/me/export", token, nil)
	delete(out, "exported_at")
	out["sessions"] = e.do(200, "GET", "/auth/sessions", token, nil)
	return out
}

// TestEveryRouteKeepsUsersApart goes through all routes that exist, so a new
// one without a case fails here. Ada tries each with what belongs to Budi.
func TestEveryRouteKeepsUsersApart(t *testing.T) {
	e := setup(t)
	budi, ada := fill(e, "budi"), fill(e, "ada")
	before := e.snapshot(budi.token)
	theirs := rows(before, "transactions")[0].(object)["id"].(string)
	rule := rows(before, "recurring")[0].(object)["id"].(string)
	budget := rows(before, "budgets")[0].(object)["id"].(string)
	wish := rows(before, "wishes")[0].(object)["id"].(string)
	laptop := rows(before, "goals")[0].(object)["id"].(string)
	entry := rows(before, "goal_entries")[0].(object)["id"].(string)
	session := before["sessions"].(object)["items"].([]any)[0].(object)["id"].(string)
	id := e.strings(`SELECT id FROM users WHERE email = 'budi@example.com'`)[0]

	type try struct {
		status int
		path   string // when it differs from the route
		body   object
	}
	mix := func(changes object) object { return with(ada.expense(1000), changes) }
	tries := map[string][]try{
		"GET /me":                    {{status: 200}},
		"PATCH /me":                  {{status: 200, body: object{"id": id, "user_id": id, "display_name": "Ada"}}},
		"DELETE /me":                 {{status: 422, body: object{"id": id, "user_id": id, "password": "bukan yang ini"}}},
		"PUT /me/ai-consent":         {{status: 200, body: object{"id": id, "user_id": id, "enabled": true}}},
		"GET /me/export":             {{status: 200}, {status: 200, path: "/me/export?user_id=" + id}},
		"GET /auth/sessions":         {{status: 200}},
		"GET /sync":                  {{status: 200}, {status: 200, path: "/sync?user_id=" + id}},
		"GET /overview":              {{status: 200}},
		"GET /analysis/health":       {{status: 200}},
		"GET /analysis/benchmark":    {{status: 200}},
		"GET /analysis/spending":     {{status: 200}},
		"GET /analysis/ladder":       {{status: 200}},
		"GET /analysis/allocation":   {{status: 200}},
		"POST /analysis/compounding": {{status: 200, body: object{"user_id": id}}},
		"GET /accounts":              {{status: 200}},
		"GET /categories":            {{status: 200}},
		"DELETE /auth/sessions/:id":  {{status: 404, path: "/auth/sessions/" + session}},
		"GET /accounts/:id":          {{status: 404, path: "/accounts/" + budi.bri}},
		"PATCH /accounts/:id":        {{status: 404, path: "/accounts/" + budi.bri, body: object{"version": 1, "name": "Punya Ada"}}},
		"POST /accounts":             {{status: 201, body: with(bank(uuid.NewString()), object{"user_id": id})}},
		"POST /accounts/:id/reconcile": {
			{status: 404, path: "/accounts/" + budi.bri + "/reconcile", body: object{"actual_balance": 1}},
			{status: 404, path: "/accounts/" + budi.bri + "/reconcile",
				body: object{"id": uuid.NewString(), "actual_balance": 1, "recorded_balance": 890000}},
		},
		"GET /categories/:id":   {{status: 404, path: "/categories/" + budi.food}},
		"PATCH /categories/:id": {{status: 404, path: "/categories/" + budi.food, body: object{"version": 1, "name": "Punya Ada"}}},
		"POST /categories": {{status: 201, body: object{"id": uuid.NewString(), "user_id": id, "name": "Berkebun",
			"type": "expense", "bucket": "wants"}}},
		"GET /transactions": {
			{status: 200},
			{status: 200, path: "/transactions?account_id=" + budi.bri},
			{status: 200, path: "/transactions?category_id=" + budi.food},
		},
		"GET /transactions/:id":   {{status: 404, path: "/transactions/" + theirs}},
		"PATCH /transactions/:id": {{status: 404, path: "/transactions/" + theirs, body: object{"version": 1, "deleted": true}}},
		"POST /transactions": {
			{status: 422, body: mix(object{"account_id": budi.bri})},
			{status: 422, body: mix(object{"category_id": budi.food})},
			{status: 422, body: with(ada.transfer(ada.bri, budi.gopay, 1000, 0), nil)},
			{status: 201, body: mix(object{"user_id": id})},
		},
		"GET /recurring":           {{status: 200}},
		"GET /recurring/due":       {{status: 200}},
		"GET /recurring/calendar":  {{status: 200, path: "/recurring/calendar?from=2026-12-01&to=2027-01-31"}},
		"GET /recurring/:id":       {{status: 404, path: "/recurring/" + rule}},
		"PATCH /recurring/:id":     {{status: 404, path: "/recurring/" + rule, body: object{"version": 1, "deleted": true}}},
		"POST /recurring/:id/skip": {{status: 404, path: "/recurring/" + rule + "/skip", body: object{"due": "2026-12-20"}}},
		"POST /recurring/:id/confirm": {{status: 404, path: "/recurring/" + rule + "/confirm",
			body: object{"id": uuid.NewString(), "due": "2026-12-20"}}},
		"POST /recurring": {
			{status: 422, body: with(ada.internet("2026-12-20"), object{"account_id": budi.bri})},
			{status: 422, body: with(ada.internet("2026-12-20"), object{"category_id": budi.food})},
			{status: 201, body: with(ada.internet("2026-12-20"), object{"user_id": id})},
		},
		"GET /budgets":       {{status: 200}},
		"GET /budgets/:id":   {{status: 404, path: "/budgets/" + budget}},
		"PATCH /budgets/:id": {{status: 404, path: "/budgets/" + budget, body: object{"version": 1, "deleted": true}}},
		"POST /budgets": {
			{status: 422, body: ada.budget(budi.food, 5)},
			{status: 201, body: with(ada.budget(nil, 5), object{"user_id": id})},
		},
		"GET /wishes":                           {{status: 200}},
		"GET /wishes/:id":                       {{status: 404, path: "/wishes/" + wish}},
		"PATCH /wishes/:id":                     {{status: 404, path: "/wishes/" + wish, body: object{"version": 1, "deleted": true}}},
		"POST /wishes":                          {{status: 201, body: with(ada.wish(nil), object{"user_id": id})}},
		"GET /goals":                            {{status: 200}},
		"GET /goals/:id":                        {{status: 404, path: "/goals/" + laptop}},
		"PATCH /goals/:id":                      {{status: 404, path: "/goals/" + laptop, body: object{"version": 1, "status": "archived"}}},
		"PUT /goals/order":                      {{status: 422, body: object{"ids": []string{laptop}}}},
		"POST /goals":                           {{status: 201, body: with(ada.goal(nil), object{"user_id": id})}},
		"GET /goal-entries/:id":                 {{status: 404, path: "/goal-entries/" + entry}},
		"PATCH /goal-entries/:id":               {{status: 404, path: "/goal-entries/" + entry, body: object{"version": 1, "deleted": true}}},
		"POST /goal-entries":                    {{status: 422, body: ada.entry(laptop, 5, nil)}},
		"GET /admin/registrations":              {{status: 404}},
		"POST /admin/registrations/:id/approve": {{status: 404, path: "/admin/registrations/" + id + "/approve"}},
		"POST /admin/registrations/:id/reject":  {{status: 404, path: "/admin/registrations/" + id + "/reject"}},
	}
	// These need no account; what they give away is tested in package auth.
	public := []string{"register", "resend-verification", "forgot-password", "verify-email", "reset-password", "login", "refresh", "logout"}

	for _, route := range e.router.Routes() {
		path, isAPI := strings.CutPrefix(route.Path, "/api/v1")
		if name, isAuth := strings.CutPrefix(path, "/auth/"); !isAPI || isAuth && slices.Contains(public, name) {
			continue
		}
		name := route.Method + " " + path
		if len(tries[name]) == 0 {
			t.Errorf("%s has no case here", name)
		}
		if got, _ := e.try(route.Method, strings.Replace(path, ":id", budi.bri, 1), "", object{}); got != 401 {
			t.Errorf("%s without a token = %d", name, got)
		}
		for _, try := range tries[name] {
			if try.path == "" {
				try.path = path
			}
			got, out := e.try(route.Method, try.path, ada.token, try.body)
			if got != try.status {
				t.Errorf("%s %s %v = %d %v, want %d", route.Method, try.path, try.body, got, out, try.status)
			}
			text := fmt.Sprint(out)
			for _, secret := range []string{id, budi.bri, budi.gopay, budi.food, theirs, rule, budget, wish, laptop, entry, session, "budi"} {
				if strings.Contains(text, secret) {
					t.Errorf("%s %s shows %s", route.Method, try.path, secret)
				}
			}
		}
		delete(tries, name)
	}
	for name := range tries {
		t.Errorf("%s does not exist any more", name)
	}
	if after := e.snapshot(budi.token); !reflect.DeepEqual(after, before) {
		t.Errorf("Budi's data changed:\n%v\n%v", before, after)
	}
}
