package auth

import (
	"net/netip"
	"sync"
	"time"
)

// limiter allows max events per key in a fixed window. It lives in memory:
// there is one API process, and a restart merely starts new windows.
type limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu        sync.Mutex
	buckets   map[string]bucket
	nextSweep time.Time
}

type bucket struct {
	count int
	reset time.Time
}

func newLimiter(limit int, window time.Duration) *limiter {
	return &limiter{max: limit, window: window, now: time.Now, buckets: map[string]bucket{}}
}

// take counts one event. When the limit is reached it returns how long to wait.
func (l *limiter) take(key string) (wait time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.After(l.nextSweep) {
		for k, b := range l.buckets {
			if !now.Before(b.reset) {
				delete(l.buckets, k)
			}
		}
		l.nextSweep = now.Add(l.window)
	}

	b := l.buckets[key]
	if !now.Before(b.reset) {
		b = bucket{reset: now.Add(l.window)}
	}
	if b.count >= l.max {
		return b.reset.Sub(now), false
	}
	b.count++
	l.buckets[key] = b
	return 0, true
}

func (l *limiter) forget(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, key)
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
