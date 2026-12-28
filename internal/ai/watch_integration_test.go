//go:build integration

package ai

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"arta-api/internal/testdb"
)

func TestWatch(t *testing.T) {
	db := testdb.New(t)
	at := func(left string) string {
		return `status 200 {"data": {"limit": 0.5, "limit_remaining": ` + left + `, "limit_reset": "weekly"}}`
	}
	f := newFake(t, at("0.4"), at("0.1"), at("0.05"), at("0.05"), "status 429", at("0.5"), at("0"),
		`status 200 {"data": {"limit": null, "limit_remaining": null, "limit_reset": null}}`)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := NewService(f.AI, db, log)
	user := addUser(t, db, "budi", true)

	var sent []string
	var down error
	look := func(name string, fails bool, want ...string) {
		t.Helper()
		sent = nil
		err := s.Watch(context.Background(), func(_ context.Context, subject, _ string) error {
			if down == nil {
				sent = append(sent, subject)
			}
			return down
		})
		if (err != nil) != fails || !slices.Equal(sent, want) {
			t.Errorf("%s: sent %q, err %v, want %q", name, sent, err, want)
		}
	}
	const keyMail, budgetMail, stopMail = "Jatah kunci AI ARTA hampir habis", "Anggaran AI ARTA hampir habis", "AI ARTA berhenti karena kredit habis"
	look("plenty", false)
	down = errors.New("the relay is down")
	look("low, but the mail fails", true)
	down = nil
	look("tried again", false, keyMail)
	s = NewService(f.AI, db, log) // a restart
	look("told already", false)
	look("no answer about the key", false)
	look("a new week", false)
	look("low again", false, keyMail)
	exec(t, db, `INSERT INTO ai_usage (user_id, day, cost_usd) VALUES ($1, current_date, 4)`, user)
	look("no limit on the key, four of five dollars spent", false, budgetMail)
	_ = s.refusal(context.Background(), errSpent)
	look("refused", false, stopMail)
	look("still refused", false)
	s = NewService(f.AI, db, log)
	look("a restart, nothing asked yet", false)
	_ = s.refusal(context.Background(), errSpent)
	look("refused after the restart", false)

	vector := `{"data": [{"index": 0, "embedding": [1` + strings.Repeat(",0", dimensions-1) + `]}]}`
	s.client = newClient(newFake(t, "status 200 "+vector).AI)
	if _, err := s.EmbedShared(context.Background(), []string{"satu"}); err != nil {
		t.Fatal(err)
	}
	noted := func() (n int) {
		if err := db.QueryRow(`SELECT count(*) FROM alerts WHERE name = 'ai_refused'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if noted() != 1 {
		t.Error("a vector cleared the refusal")
	}
	s.client = newClient(newFake(t, delta("Halo", "stop")+usage+done).AI)
	if _, err := ask(s, user); err != nil || noted() != 0 {
		t.Errorf("an answer did not clear the refusal: %v", err)
	}
}
