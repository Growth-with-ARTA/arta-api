//go:build integration

package auth

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"arta-api/internal/testdb"
)

func TestLimiter(t *testing.T) {
	db, ctx := testdb.New(t), context.Background()
	limit := func(name string) *limiter {
		return &limiter{db: db, secret: []byte("secret"), name: name, max: 5, window: time.Minute}
	}
	// Two processes with a count of their own would let ten through.
	copies := []*limiter{limit("a"), limit("a")}
	var passed atomic.Int32
	var wait sync.WaitGroup
	for i := range 40 {
		wait.Go(func() {
			if _, ok, err := copies[i%2].take(ctx, "budi@example.com"); err != nil {
				t.Error(err)
			} else if ok {
				passed.Add(1)
			}
		})
	}
	wait.Wait()
	if passed.Load() != 5 {
		t.Fatalf("%d passed", passed.Load())
	}
	take := func(l *limiter, key string) bool {
		t.Helper()
		wait, ok, err := l.take(ctx, key)
		if err != nil || wait <= 50*time.Second || wait > time.Minute {
			t.Fatalf("wait = %v, %v", wait, err)
		}
		return ok
	}
	if take(copies[0], "budi@example.com") || !take(copies[0], "ada@example.com") || !take(limit("b"), "budi@example.com") {
		t.Fatal("keys or limits share a window")
	}
	var plain bool
	if err := db.QueryRow(`SELECT bool_or(encode(key, 'escape') LIKE '%example%') FROM rate_limits`).Scan(&plain); err != nil || plain {
		t.Fatalf("an address is readable, %v", err)
	}
	if err := copies[0].forget(ctx, "budi@example.com"); err != nil || !take(copies[1], "budi@example.com") {
		t.Fatal("not forgotten")
	}
	if _, err := db.Exec(`UPDATE rate_limits SET count = 6, reset_at = now()`); err != nil {
		t.Fatal(err)
	}
	if !take(copies[0], "ada@example.com") {
		t.Fatal("the window did not end")
	}
	if err := (&Service{db: db}).Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow(`SELECT count(*) FROM rate_limits`).Scan(&left); err != nil || left != 1 {
		t.Fatalf("%d windows left, %v", left, err)
	}
}
