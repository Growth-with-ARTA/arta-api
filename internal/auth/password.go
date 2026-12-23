package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// Argon2id cost (docs/07). The parameters are stored with every hash, so they
// can be raised later without breaking existing passwords.
const (
	argonMemory  uint32 = 19 * 1024 // KiB
	argonTime    uint32 = 2
	argonThreads uint8  = 1
	argonFormat         = "$argon2id$v=19$m=%d,t=%d,p=%d$%s"
)

// hasher bounds how many hashes run at once: each one takes 19 MiB and the
// container has 256 MiB.
type hasher struct {
	slots chan struct{}
	// dummy is compared against when the account does not exist, so that takes
	// as long as a wrong password.
	dummy string
}

func newHasher() *hasher {
	return &hasher{slots: make(chan struct{}, 4), dummy: encodeHash("dummy", make([]byte, 16))}
}

func (h *hasher) enter(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	if err := h.enter(ctx); err != nil {
		return "", err
	}
	defer func() { <-h.slots }()
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // Never fails: it crashes the program instead.
	return encodeHash(password, salt), nil
}

func (h *hasher) verify(ctx context.Context, password, encoded string) (bool, error) {
	if err := h.enter(ctx); err != nil {
		return false, err
	}
	defer func() { <-h.slots }()

	var memory, time uint32
	var threads uint8
	var rest string
	if _, err := fmt.Sscanf(encoded, argonFormat, &memory, &time, &threads, &rest); err != nil {
		return false, fmt.Errorf("stored password hash: %w", err)
	}
	const saltLen = 22 // 16 bytes in unpadded base64
	if len(rest) <= saltLen || rest[saltLen] != '$' {
		return false, fmt.Errorf("stored password hash: malformed")
	}
	salt, err := base64.RawStdEncoding.DecodeString(rest[:saltLen])
	if err != nil {
		return false, fmt.Errorf("stored password hash: %w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(rest[saltLen+1:])
	if err != nil {
		return false, fmt.Errorf("stored password hash: %w", err)
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func encodeHash(password string, salt []byte) string {
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf(argonFormat, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt)+"$"+b64.EncodeToString(key))
}
