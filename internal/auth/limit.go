package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"net/netip"
	"time"
)

// limiter allows max events per key in a fixed window. All API processes count
// together in the database, which gets a keyed hash instead of the key.
type limiter struct {
	db     *sql.DB
	secret []byte
	name   string
	max    int
	window time.Duration
}

func (l *limiter) hash(key string) []byte {
	h := hmac.New(sha256.New, l.secret)
	h.Write([]byte("limit\x00" + l.name + "\x00" + key))
	return h.Sum(nil)
}

// take counts one event. When the limit is reached it returns how long to wait.
func (l *limiter) take(ctx context.Context, key string) (wait time.Duration, ok bool, err error) {
	var count int
	var seconds float64
	// Not in a transaction of the caller: an attempt counts, whatever comes of it.
	err = l.db.QueryRowContext(ctx, `
		INSERT INTO rate_limits AS r (key, count, reset_at) VALUES ($1, 1, now() + $2 * interval '1 second')
		ON CONFLICT (key) DO UPDATE SET
			count = CASE WHEN r.reset_at <= now() THEN 1 ELSE least(r.count, $3) + 1 END,
			reset_at = CASE WHEN r.reset_at <= now() THEN excluded.reset_at ELSE r.reset_at END
		RETURNING count, extract(epoch FROM reset_at - now())::float8`,
		l.hash(key), l.window.Seconds(), l.max).Scan(&count, &seconds)
	return time.Duration(seconds * float64(time.Second)), count <= l.max, err
}

// allow is take as an answer for the user.
func (l *limiter) allow(ctx context.Context, key string) error {
	wait, ok, err := l.take(ctx, key)
	if err == nil && !ok {
		err = rateLimited(wait)
	}
	return err
}

func (l *limiter) forget(ctx context.Context, key string) error {
	_, err := l.db.ExecContext(ctx, `DELETE FROM rate_limits WHERE key = $1`, l.hash(key))
	return err
}

// ipKey groups IPv6 by /64, because one subscriber owns that whole range.
func ipKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, _ := addr.WithZone("").Prefix(64)
	return prefix.String()
}
