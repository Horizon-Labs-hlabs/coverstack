// Package vault implements the key hierarchy that protects financial data.
//
// Every user owns a random 256-bit data key (DEK). It protects the user's
// private key, which opens the keys of the areas and households the user may
// read (share.go); those encrypt records and documents (AES-256-GCM). The DEK
// itself is stored only in wrapped form:
//
//	password      → argon2id → HKDF (salted with the server key) → wraps the DEK
//	recovery key  →            HKDF (salted with the server key) → wraps the DEK
//	session token →            HKDF (salted with the server key) → wraps the DEK
//
// The server keeps neither passwords, recovery keys nor session tokens, so a
// database dump is useless without the server key, and even the database plus
// the server key do not open a vault without one of the user's secrets.
package vault

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"slices"
	"strings"

	"golang.org/x/crypto/argon2"
)

const KeyLen = 32

// argon2id parameters (OWASP minimum: 19 MiB, t=2). Stored per user, so they
// can be raised later without locking anybody out.
type Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
}

var DefaultParams = Params{MemoryKiB: 64 * 1024, Time: 3, Threads: 2}

var ErrDecrypt = errors.New("vault: cannot decrypt")

type Keyring struct {
	server []byte
	// slots bounds parallel argon2 runs: 64 MiB each, or a burst of sign-ins
	// would exhaust the container's memory.
	slots chan struct{}
}

func NewKeyring(serverKey []byte) (*Keyring, error) {
	if len(serverKey) != KeyLen {
		return nil, errors.New("vault: server key must be 32 bytes")
	}
	return &Keyring{server: serverKey, slots: make(chan struct{}, 3)}, nil
}

func derive(secret, salt []byte, purpose string) []byte {
	k, err := hkdf.Key(sha256.New, secret, salt, "coverstack/v1/"+purpose, KeyLen)
	if err != nil {
		panic(err) // only for absurd key lengths
	}
	return k
}

// ServerKey derives an independent key for data the server must read without
// the user's password (the TOTP seed during sign-in).
func (k *Keyring) ServerKey(purpose string) []byte { return derive(k.server, nil, "server/"+purpose) }

// PasswordKeys stretches a password once and derives two independent keys:
// verifier is stored to check the password, kek wraps the DEK and is never
// stored. Knowing the verifier does not help to compute the kek.
func (k *Keyring) PasswordKeys(ctx context.Context, password string, salt []byte, p Params) (verifier, kek []byte, err error) {
	if p.MemoryKiB < 19*1024 || p.MemoryKiB > 1024*1024 || p.Time == 0 || p.Time > 20 || p.Threads == 0 || len(salt) < 16 {
		return nil, nil, errors.New("vault: refusing argon2 parameters")
	}
	select {
	case k.slots <- struct{}{}:
		defer func() { <-k.slots }()
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	stretched := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, KeyLen)
	pepper := k.ServerKey("pepper")
	return derive(stretched, pepper, "password-verifier"), derive(stretched, pepper, "password-kek"), nil
}

// SessionKey wraps the DEK for the lifetime of a session. Only the browser
// knows the token; the server stores its hash.
func (k *Keyring) SessionKey(token string) []byte {
	return derive([]byte(token), k.ServerKey("pepper"), "session-kek")
}

// RecoveryKEK derives the wrapping key from a recovery key as typed by the user.
func (k *Keyring) RecoveryKEK(recovery string) ([]byte, error) {
	raw, err := parseRecoveryKey(recovery)
	if err != nil {
		return nil, err
	}
	return derive(raw, k.ServerKey("pepper"), "recovery-kek"), nil
}

func Equal(a, b []byte) bool { return len(a) > 0 && subtle.ConstantTimeCompare(a, b) == 1 }

func Random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return b
}

// Crockford-like alphabet without I, L, O and U: hard to misread on paper.
var recoveryEnc = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// NewRecoveryKey returns 160 random bits as XXXX-XXXX-… (32 characters).
func NewRecoveryKey() string {
	s := recoveryEnc.EncodeToString(Random(20))
	var parts []string
	for i := 0; i < len(s); i += 4 {
		parts = append(parts, s[i:i+4])
	}
	return strings.Join(parts, "-")
}

func parseRecoveryKey(s string) ([]byte, error) {
	s = strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(strings.TrimSpace(s)))
	raw, err := recoveryEnc.DecodeString(s)
	if err != nil || len(raw) != 20 {
		return nil, errors.New("vault: malformed recovery key")
	}
	return raw, nil
}

func aead(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block) // nonce is generated and prepended
}

// Seal encrypts plaintext and binds it to context (associated data), so a
// ciphertext cannot be moved to another user, record or column.
func Seal(key, plaintext []byte, context string) ([]byte, error) {
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, nil, plaintext, []byte(context)), nil //nolint:gosec // G407: the nonce is random, see aead()
}

func Open(key, sealed []byte, context string) ([]byte, error) {
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	out, err := a.Open(nil, nil, sealed, []byte(context))
	if err != nil {
		return nil, ErrDecrypt
	}
	return out, nil
}

// padBlock hides the exact length of records: JSON is padded with spaces,
// which every JSON parser ignores.
const padBlock = 512

func SealJSON(key, doc []byte, context string) ([]byte, error) {
	padding := bytes.Repeat([]byte(" "), padBlock-len(doc)%padBlock)
	return Seal(key, slices.Concat(doc, padding), context)
}
