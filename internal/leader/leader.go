// Package leader lets one of several API processes do the work that must not be
// done twice.
package leader

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// lock is any number that nothing else in the database locks.
const lock = 4_270_018

// Whoever loses the connection notices within check and one ping, so at most
// twice check later. A new leader waits longer than that before it starts.
var (
	check = 5 * time.Second
	retry = 20 * time.Second
	grace = 3 * check
)

// Run calls work whenever this process is the one to do it, until ctx ends. The
// context of work ends when that is no longer so. The lock belongs to a
// connection of its own: when the process dies, Postgres gives it to another.
func Run(ctx context.Context, url string, log *slog.Logger, work func(context.Context)) {
	for ctx.Err() == nil {
		if err := lead(ctx, url, log, work); err != nil && ctx.Err() == nil {
			log.Warn("not leading", "error", "no connection to the database")
		}
		sleep(ctx, retry)
	}
}

func lead(ctx context.Context, url string, log *slog.Logger, work func(context.Context)) error {
	short, cancel := context.WithTimeout(ctx, check)
	defer cancel()
	conn, err := pgx.Connect(short, url)
	if err != nil {
		return err
	}
	defer func() {
		short, cancel := context.WithTimeout(context.WithoutCancel(ctx), check)
		defer cancel()
		_ = conn.Close(short)
	}()
	var mine bool
	if err := conn.QueryRow(short, `SELECT pg_try_advisory_lock($1)`, lock).Scan(&mine); err != nil || !mine {
		return err
	}

	sleep(ctx, grace)
	if err := ping(ctx, conn); err != nil {
		return err
	}
	log.Info("leading: this process does the work in the background")
	busy, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); work(busy) }()
	// Only let go of the lock once the work has really stopped.
	defer func() { stop(); <-done }()
	for sleep(ctx, check); ctx.Err() == nil; sleep(ctx, check) {
		if err := ping(ctx, conn); err != nil {
			return err
		}
	}
	return nil
}

func ping(ctx context.Context, conn *pgx.Conn) error {
	ctx, cancel := context.WithTimeout(ctx, check)
	defer cancel()
	return conn.Ping(ctx)
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
