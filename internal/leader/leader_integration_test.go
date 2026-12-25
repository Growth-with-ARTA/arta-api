//go:build integration

package leader

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"arta-api/internal/testdb"
)

func TestOneLeads(t *testing.T) {
	db, url := testdb.NewURL(t)
	// The other one looks more often than the leader checks, so it gets the lock
	// while the leader still works.
	check, retry, grace = 200*time.Millisecond, 20*time.Millisecond, 600*time.Millisecond
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var working, most, started atomic.Int32
	work := func(ctx context.Context) {
		started.Add(1)
		most.Store(max(most.Load(), working.Add(1)))
		<-ctx.Done()
		working.Add(-1)
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 100 {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s: %d working, %d started", what, working.Load(), started.Load())
	}

	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{}, 2)
	for range 2 {
		go func() { Run(ctx, url, log, work); ended <- struct{}{} }()
	}
	until("one starts", func() bool { return started.Load() == 1 })
	time.Sleep(time.Second)
	if working.Load() != 1 || started.Load() != 1 {
		t.Fatalf("%d working, %d started", working.Load(), started.Load())
	}
	// As when the process or its network dies.
	if _, err := db.Exec(`SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory' AND granted
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`); err != nil {
		t.Fatal(err)
	}
	until("another takes over", func() bool { return started.Load() == 2 && working.Load() == 1 })
	cancel()
	<-ended
	<-ended
	if most.Load() != 1 || working.Load() != 0 {
		t.Fatalf("%d at once, %d still working", most.Load(), working.Load())
	}
}
