package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestNormalizeEmail(t *testing.T) {
	for input, want := range map[string]string{
		" Budi@Example.COM ":         "budi@example.com",
		"budi+arta@mail.example.id":  "budi+arta@mail.example.id",
		"":                           "",
		"budi":                       "",
		"budi@localhost":             "",
		"Budi <budi@example.com>":    "",
		"budi@example.com, x@y.com":  "",
		"budi@example.com\r\nBcc: x": "",
		"\u212Aata@example.com":      "", // Kelvin sign, folds to "k"
		strings.Repeat("a", 250) + "@example.com": "",
	} {
		got, ok := NormalizeEmail(input)
		if ok != (want != "") || (ok && got != want) {
			t.Errorf("NormalizeEmail(%q) = %q, %v", input, got, ok)
		}
	}
}

func TestPasswordHash(t *testing.T) {
	h, ctx := newHasher(), context.Background()
	first, err := h.hash(ctx, "kata sandi panjang")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := h.hash(ctx, "kata sandi panjang")
	if first == second || !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hashes %q and %q", first, second)
	}
	for password, want := range map[string]bool{"kata sandi panjang": true, "kata sandi panjanG": false, "": false} {
		if ok, err := h.verify(ctx, password, first); ok != want || err != nil {
			t.Errorf("verify(%q) = %v, %v", password, ok, err)
		}
	}
	if ok, err := h.verify(ctx, "dummy", "$argon2id$v=19$m=1,t=1,p=1$x"); ok || err == nil {
		t.Error("malformed hash accepted")
	}
	if ok, err := h.verify(ctx, "x", h.dummy); ok || err != nil {
		t.Errorf("dummy hash = %v, %v", ok, err)
	}

	for range cap(h.slots) {
		h.slots <- struct{}{}
	}
	busy, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	if _, err := h.hash(busy, "x"); err == nil {
		t.Error("hash ran beyond the limit")
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	for i, want := range []bool{true, true, false} {
		if _, ok := l.take("a"); ok != want {
			t.Fatalf("take %d = %v", i, ok)
		}
	}
	if wait, _ := l.take("a"); wait != time.Minute {
		t.Fatalf("wait = %v", wait)
	}
	if _, ok := l.take("b"); !ok {
		t.Fatal("keys share a window")
	}
	now = now.Add(time.Minute + time.Second)
	if _, ok := l.take("a"); !ok || len(l.buckets) != 1 {
		t.Fatalf("window did not reset, %d buckets", len(l.buckets))
	}

	for input, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "::ffff:203.0.113.7": "203.0.113.7", "2001:db8:1:2:3::4": "2001:db8:1:2::/64",
	} {
		if got := ipKey(input); got != want {
			t.Errorf("ipKey(%s) = %s", input, got)
		}
	}
}

func TestAccessToken(t *testing.T) {
	secret, now := []byte("0123456789abcdef0123456789abcdef"), time.Now()
	signed, err := signAccessToken(secret, "user-1", "session-1", now, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var claims jwt.RegisteredClaims
	parse := func(at time.Time, key []byte) error {
		_, err := jwt.ParseWithClaims(signed, &claims, func(*jwt.Token) (any, error) { return key, nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithTimeFunc(func() time.Time { return at }))
		return err
	}
	if err := parse(now, secret); err != nil || claims.Subject != "user-1" {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
	if parse(now.Add(16*time.Minute), secret) == nil {
		t.Error("expired token accepted")
	}
	if parse(now, []byte("another key")) == nil {
		t.Error("foreign signature accepted")
	}
}
