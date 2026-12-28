//go:build integration

package ledger

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/market"
	"arta-api/internal/testdb"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

type env struct {
	*testing.T
	db     *sql.DB
	router *gin.Engine
}

type object = map[string]any

func prices() *market.Prices { return &market.Prices{Date: "2026-12-24", USD: 18433} }

func setup(t *testing.T) *env {
	t.Helper()
	db := testdb.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	gin.SetMode(gin.TestMode)
	router, err := httpx.NewRouter(log, nil, nil, db.PingContext)
	if err != nil {
		t.Fatal(err)
	}
	accounts := auth.NewService(auth.Config{AccessSecret: secret}, db, nil, log)
	api := router.Group("/api/v1")
	accounts.Register(api)
	NewService(db, log, prices).Register(api, accounts.Authenticate)
	return &env{T: t, db: db, router: router}
}

// user makes an active account and returns its access token.
func (e *env) user(name string) string {
	e.Helper()
	var id string
	if err := e.db.QueryRow(`INSERT INTO users (email, password_hash, display_name, status, email_verified_at)
		VALUES ($1, 'x', $2, 'active', now()) RETURNING id`, name+"@example.com", name).Scan(&id); err != nil {
		e.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: id, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(secret)
	if err != nil {
		e.Fatal(err)
	}
	return token
}

func (e *env) try(method, path, token string, body any) (int, object) {
	raw, err := json.Marshal(body)
	if err != nil {
		e.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(string(raw)))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	out := object{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) do(status int, method, path, token string, body any) object {
	e.Helper()
	got, out := e.try(method, path, token, body)
	if got != status {
		e.Fatalf("%s %s %v = %d %v, want %d", method, path, body, got, out, status)
	}
	return out
}

func (e *env) sync(token, cursor string) object {
	e.Helper()
	return e.do(200, "GET", "/sync?cursor="+cursor, token, nil)
}

func rows(page object, name string) []any { return page[name].([]any) }

func fieldErrors(answer object) object {
	fields, _ := answer["error"].(object)["fields"].(object)
	return fields
}

func with(base object, changes object) object {
	out := object{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range changes {
		out[k] = v
	}
	return out
}

func bank(id string) object {
	return object{"id": id, "name": "Bank Contoh", "kind": "bank", "role": "daily",
		"opening_balance": 1500000, "opening_date": "2026-12-01"}
}

func card(id string) object {
	return object{"id": id, "name": "Kartu Contoh", "kind": "debt", "role": "debt", "debt_type": "credit_card",
		"opening_balance": -250000, "opening_date": "2026-12-01"}
}

func TestAccountLifecycle(t *testing.T) {
	e := setup(t)
	budi := e.user("budi")
	id := uuid.NewString()

	made := e.do(201, "POST", "/accounts", budi, bank(id))
	if made["version"] != 1.0 || made["sort_order"] != 1.0 || made["balance"] != 1500000.0 || made["debt_type"] != nil || made["archived"] != false {
		t.Fatalf("made = %v", made)
	}
	// The answer got lost: the same request again makes nothing new.
	again := e.do(200, "POST", "/accounts", budi, bank(id))
	if again["version"] != 1.0 {
		t.Fatalf("again = %v", again)
	}
	if n := len(e.do(200, "GET", "/accounts", budi, nil)["items"].([]any)); n != 1 {
		t.Fatalf("%d accounts", n)
	}

	// Two changes in a row, and the first one again after a lost answer.
	first := object{"version": 1, "name": "Bank Utama"}
	if out := e.do(200, "PATCH", "/accounts/"+id, budi, first); out["version"] != 2.0 {
		t.Fatalf("first change = %v", out)
	}
	if out := e.do(200, "PATCH", "/accounts/"+id, budi, first); out["version"] != 2.0 {
		t.Fatalf("first change again = %v", out)
	}
	out := e.do(200, "PATCH", "/accounts/"+id, budi, object{"version": 2, "opening_balance": 2000000})
	if out["version"] != 3.0 || out["name"] != "Bank Utama" || out["balance"] != 2000000.0 {
		t.Fatalf("second change = %v", out)
	}

	// A change based on an old version shows what is there now and keeps it.
	stale := e.do(409, "PATCH", "/accounts/"+id, budi, object{"version": 1, "name": "Lama"})
	current := stale["current"].(object)
	if stale["error"].(object)["code"] != "conflict" || current["version"] != 3.0 || current["name"] != "Bank Utama" {
		t.Fatalf("stale = %v", stale)
	}
	// So does making it again with other content.
	if out := e.do(409, "POST", "/accounts", budi, bank(id)); out["current"].(object)["version"] != 3.0 {
		t.Fatalf("made again = %v", out)
	}

	if out := e.do(200, "PATCH", "/accounts/"+id, budi, object{"version": 3, "archived": true}); out["archived"] != true {
		t.Fatalf("archived = %v", out)
	}
	if out := e.do(200, "PATCH", "/accounts/"+id, budi, object{"version": 4, "archived": false}); out["archived"] != false {
		t.Fatalf("back = %v", out)
	}
	e.do(422, "PATCH", "/accounts/"+id, budi, object{"name": "Tanpa versi"})
	e.do(404, "PATCH", "/accounts/"+uuid.NewString(), budi, object{"version": 1, "name": "x"})
	e.do(404, "GET", "/accounts/bukan-uuid", budi, nil)
}

func TestAccountRules(t *testing.T) {
	e := setup(t)
	budi := e.user("budi")
	id := uuid.NewString
	tomorrow := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	for _, tt := range []struct {
		field string
		body  object
	}{
		{"id", with(bank(""), object{"id": "1"})},
		{"name", with(bank(id()), object{"name": "  "})},
		{"name", with(bank(id()), object{"name": strings.Repeat("a", 41)})},
		{"name", with(bank(id()), object{"name": "a\nb"})},
		{"kind", with(bank(id()), object{"kind": "koin"})},
		{"role", with(bank(id()), object{"role": "debt"})},
		{"role", with(card(id()), object{"role": "daily"})},
		{"debt_type", with(card(id()), object{"debt_type": nil})},
		{"debt_type", with(bank(id()), object{"debt_type": "loan"})},
		{"opening_balance", with(card(id()), object{"opening_balance": 1})},
		{"opening_balance", with(bank(id()), object{"opening_balance": 1_000_000_000_000_000})},
		{"counts_as_need", with(bank(id()), object{"counts_as_need": true})},
		{"paid_in_full", with(card(id()), object{"debt_type": "mortgage", "paid_in_full": true})},
		{"paid_in_full", with(bank(id()), object{"paid_in_full": true})},
		{"opening_date", with(bank(id()), object{"opening_date": "24-12-2026"})},
		{"opening_date", with(bank(id()), object{"opening_date": tomorrow})},
	} {
		if out := e.do(422, "POST", "/accounts", budi, tt.body); fieldErrors(out)[tt.field] == nil {
			t.Errorf("%v: %v, want a message for %s", tt.body, out, tt.field)
		}
	}
	e.do(400, "POST", "/accounts", budi, with(bank(id()), object{"opening_balance": 10.5}))

	// Repayments count as needs only where the purchase was never recorded.
	for debt, want := range map[string]bool{
		"installment": true, "mortgage": true, "credit_card": false, "paylater": false, "loan": false, "online_loan": false,
	} {
		out := e.do(201, "POST", "/accounts", budi, with(card(id()), object{"debt_type": debt}))
		if out["counts_as_need"] != want || out["paid_in_full"] != false {
			t.Errorf("%s = %v", debt, out)
		}
	}
	out := e.do(201, "POST", "/accounts", budi, with(card(id()), object{"debt_type": "mortgage", "counts_as_need": false}))
	if out["counts_as_need"] != false {
		t.Errorf("the choice of the user was ignored: %v", out)
	}
	// Money cannot turn into debt.
	made := e.do(201, "POST", "/accounts", budi, bank(id()))
	e.do(422, "PATCH", "/accounts/"+made["id"].(string), budi,
		object{"version": 1, "kind": "debt", "role": "debt", "debt_type": "loan", "opening_balance": 0})
}

func TestCategories(t *testing.T) {
	e := setup(t)
	budi := e.user("budi") // Made without any category, like the accounts from before.
	list := func() []any { return e.do(200, "GET", "/categories", budi, nil)["items"].([]any) }
	items := list()
	if len(items) != 20 || len(list()) != 20 {
		t.Fatalf("%d default categories", len(items))
	}
	food := items[0].(object)
	if food["name"] != "Makan dan Minum" || food["type"] != "expense" || food["bucket"] != "needs" {
		t.Fatalf("first = %v", food)
	}
	if salary := items[16].(object); salary["name"] != "Gaji" || salary["bucket"] != nil {
		t.Fatalf("salary = %v", salary)
	}
	path := "/categories/" + food["id"].(string)

	coffee := object{"id": uuid.NewString(), "name": "Kopi", "type": "expense", "bucket": "wants"}
	e.do(201, "POST", "/categories", budi, coffee)
	twin := with(coffee, object{"id": uuid.NewString(), "name": " kopi "})
	if out := e.do(422, "POST", "/categories", budi, twin); fieldErrors(out)["name"] == nil {
		t.Fatalf("twin = %v", out)
	}
	e.do(201, "POST", "/categories", budi, object{"id": uuid.NewString(), "name": "Kopi", "type": "income"})
	e.do(422, "PATCH", path, budi, object{"version": 1, "name": "KOPI"})
	e.do(422, "PATCH", path, budi, object{"version": 1, "type": "income", "bucket": ""})
	e.do(422, "POST", "/categories", budi, object{"id": uuid.NewString(), "name": "X", "type": "expense"})
	e.do(422, "POST", "/categories", budi, object{"id": uuid.NewString(), "name": "X", "type": "income", "bucket": "needs"})

	e.do(200, "PATCH", path, budi, object{"version": 1, "bucket": "wants"})
	// An archived name is free again, until the old one comes back.
	e.do(200, "PATCH", "/categories/"+coffee["id"].(string), budi, object{"version": 1, "archived": true})
	e.do(201, "POST", "/categories", budi, twin)
	e.do(422, "PATCH", "/categories/"+coffee["id"].(string), budi, object{"version": 2, "archived": false})

	// Archiving everything does not bring the defaults back.
	if _, err := e.db.Exec(`UPDATE categories SET archived_at = now()`); err != nil {
		t.Fatal(err)
	}
	if n := len(list()); n != 23 {
		t.Fatalf("%d categories after archiving all", n)
	}
}

func TestSync(t *testing.T) {
	e := setup(t)
	budi := e.user("budi")

	first := e.sync(budi, "0")
	if len(rows(first, "categories")) != 20 || len(rows(first, "accounts")) != 0 || first["has_more"] != false ||
		first["reset"] != false || first["me"].(object)["display_name"] != "budi" {
		t.Fatalf("first = %v", first)
	}
	cursor := first["cursor"].(string)
	if idle := e.sync(budi, cursor); len(rows(idle, "categories")) != 0 || idle["cursor"] != cursor {
		t.Fatalf("idle = %v", idle)
	}

	id := uuid.NewString()
	e.do(201, "POST", "/accounts", budi, bank(id))
	e.do(200, "PATCH", "/accounts/"+id, budi, object{"version": 1, "archived": true})
	next := e.sync(budi, cursor)
	if got := rows(next, "accounts"); len(got) != 1 || got[0].(object)["archived"] != true || len(rows(next, "categories")) != 0 {
		t.Fatalf("next = %v", next)
	}
	// Refused and repeated writes are no news.
	e.do(409, "PATCH", "/accounts/"+id, budi, object{"version": 1, "name": "Lama"})
	e.do(200, "PATCH", "/accounts/"+id, budi, object{"version": 1, "archived": true})
	if idle := e.sync(budi, next["cursor"].(string)); idle["cursor"] != next["cursor"] {
		t.Fatalf("after refused writes = %v", idle)
	}

	// Small pages bring every row exactly once.
	for _, limit := range []int{1, 3, 20, 21} {
		seen, cursor, more := map[string]int{}, "0", true
		for more {
			page := e.do(200, "GET", fmt.Sprintf("/sync?cursor=%s&limit=%d", cursor, limit), budi, nil)
			for _, name := range []string{"accounts", "categories"} {
				for _, r := range rows(page, name) {
					seen[r.(object)["id"].(string)]++
				}
			}
			cursor, more = page["cursor"].(string), page["has_more"].(bool)
		}
		for id, n := range seen {
			if n != 1 {
				t.Errorf("limit %d brought %s %d times", limit, id, n)
			}
		}
		if len(seen) != 21 || cursor != next["cursor"] {
			t.Errorf("limit %d: %d rows, cursor %s", limit, len(seen), cursor)
		}
	}

	// A device that is ahead of a restored database starts over.
	if ahead := e.sync(budi, "9999"); ahead["reset"] != true || len(rows(ahead, "categories")) != 20 {
		t.Fatalf("ahead = %v", ahead)
	}
	for _, query := range []string{"cursor=-1", "cursor=x", "limit=0", "limit=1001"} {
		e.do(422, "GET", "/sync?"+query, budi, nil)
	}
}

// A device that syncs while others write must end up with every row.
func TestSyncDuringWrites(t *testing.T) {
	e := setup(t)
	budi := e.user("budi")
	const writers, each = 4, 15
	var writing sync.WaitGroup
	for w := range writers {
		writing.Go(func() {
			for i := range each {
				body, path := bank(uuid.NewString()), "/accounts"
				if (w+i)%2 == 0 {
					body, path = object{"id": uuid.NewString(), "name": fmt.Sprintf("K%d-%d", w, i), "type": "income"}, "/categories"
				}
				if status, out := e.try("POST", path, budi, body); status != 201 {
					t.Errorf("write = %d %v", status, out)
				}
			}
		})
	}
	done := make(chan struct{})
	go func() { writing.Wait(); close(done) }()

	seen, cursor := map[string]bool{}, "0"
	pull := func() {
		page := e.sync(budi, cursor)
		for _, name := range []string{"accounts", "categories"} {
			for _, r := range rows(page, name) {
				seen[r.(object)["id"].(string)] = true
			}
		}
		cursor = page["cursor"].(string)
	}
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		pull()
	}
	if want := writers*each + 20; len(seen) != want {
		t.Fatalf("the device has %d of %d rows", len(seen), want)
	}
}

func TestOthersStayOut(t *testing.T) {
	e := setup(t)
	budi, ada := e.user("budi"), e.user("ada")
	id := uuid.NewString()
	e.do(201, "POST", "/accounts", budi, bank(id))
	category := e.do(200, "GET", "/categories", budi, nil)["items"].([]any)[0].(object)["id"].(string)

	for _, path := range []string{"/accounts/" + id, "/categories/" + category} {
		e.do(404, "GET", path, ada, nil)
		e.do(404, "PATCH", path, ada, object{"version": 1, "name": "Punya Ada"})
		if out := e.do(200, "GET", path, budi, nil); out["version"] != 1.0 {
			t.Fatalf("changed by someone else: %v", out)
		}
	}
	if n := len(e.do(200, "GET", "/accounts", ada, nil)["items"].([]any)); n != 0 {
		t.Fatalf("ada sees %d accounts", n)
	}
	if n := len(rows(e.sync(ada, "0"), "accounts")); n != 0 {
		t.Fatalf("ada syncs %d accounts", n)
	}
	// The same id is free for someone else, and a user_id in the body is ignored.
	mine := e.do(201, "POST", "/accounts", ada, with(bank(id), object{"name": "Milik Ada", "user_id": "x"}))
	if mine["name"] != "Milik Ada" || e.do(200, "GET", "/accounts/"+id, budi, nil)["name"] != "Bank Contoh" {
		t.Fatal("the accounts of two users got mixed up")
	}
	for _, path := range []string{"/accounts", "/categories", "/sync", "/accounts/" + id} {
		e.do(401, "GET", path, "", nil)
	}
	e.do(401, "POST", "/accounts", "", bank(id))
	e.do(401, "PATCH", "/accounts/"+id, "", object{"version": 1})
}
