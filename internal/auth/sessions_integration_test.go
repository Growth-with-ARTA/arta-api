//go:build integration

package auth

import (
	"testing"
)

type devices struct {
	Items []device `json:"items"`
}

func (e *env) devices(token string) []device {
	e.Helper()
	var out devices
	e.call("GET", "/auth/sessions", token, 200, "", &out)
	return out.Items
}

func TestSessions(t *testing.T) {
	e := setup(t)
	phone := e.activeUser("budi@example.com")
	laptop := e.want(e.login("budi@example.com", password), 200, "")
	e.activeUser("ada@example.com")

	// Renewing a session keeps it the same one, and still the current one.
	phone = e.want(e.refresh(phone.body.RefreshToken), 200, "")
	list := e.devices(phone.body.AccessToken)
	if len(list) != 2 || !list[0].Current || list[1].Current || list[0].LastActiveAt.IsZero() {
		t.Fatalf("sessions = %+v", list)
	}
	other := list[1].ID
	if mine := e.devices(laptop.body.AccessToken); mine[0].ID != other {
		t.Fatalf("the laptop is %s, want %s", mine[0].ID, other)
	}

	e.call("DELETE", "/auth/sessions/"+other, phone.body.AccessToken, 204, "", nil)
	e.want(e.refresh(laptop.body.RefreshToken), 401, "invalid_session")
	if list := e.devices(phone.body.AccessToken); len(list) != 1 || !list[0].Current {
		t.Fatalf("sessions = %+v", list)
	}
	// It is gone, and so is anything that never was an id.
	e.call("DELETE", "/auth/sessions/"+other, phone.body.AccessToken, 404, "not_found", nil)
	e.call("DELETE", "/auth/sessions/x", phone.body.AccessToken, 404, "not_found", nil)
	e.want(e.refresh(phone.body.RefreshToken), 200, "")
}

func TestDeleteAccount(t *testing.T) {
	e := setup(t)
	budi := e.activeUser("budi@example.com")
	token := budi.body.AccessToken
	remove := func(body string, status int, code string) string {
		t.Helper()
		return e.send("DELETE", "/me", token, body, status, code, nil)
	}
	remove("", 400, "invalid_json")
	remove(`{}`, 422, "validation_failed")
	remove(`{"password":"bukan yang ini"}`, 422, "validation_failed")
	e.want(e.login("budi@example.com", password), 200, "")

	remove(`{"password":"`+password+`"}`, 204, "")
	e.want(e.login("budi@example.com", password), 401, "invalid_credentials")
	e.want(e.refresh(budi.body.RefreshToken), 401, "invalid_session")
	remove(`{"password":"`+password+`"}`, 401, "invalid_session")
	// The address is free again.
	e.activeUser("budi@example.com")
}

func TestDeleteAccountLimits(t *testing.T) {
	e := setup(t)
	token := e.activeUser("budi@example.com").body.AccessToken
	for range 10 {
		e.send("DELETE", "/me", token, `{"password":"bukan yang ini"}`, 422, "validation_failed", nil)
	}
	e.send("DELETE", "/me", token, `{"password":"`+password+`"}`, 429, "rate_limited", nil)
	e.want(e.login("budi@example.com", password), 429, "rate_limited")
}

func TestAdminCannotDeleteThemselves(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	e.send("DELETE", "/me", admin, `{"password":"`+password+`"}`, 409, "admin_account", nil)
	e.call("GET", "/me", admin, 200, "", nil)
}
