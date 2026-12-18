// Package auth holds the building blocks of sign-in: password policy, TOTP,
// random tokens and rate limiting. Key derivation lives in package vault.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// RandomToken returns a 256-bit URL-safe random token.
func RandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand aborts the process instead)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken is used for session IDs and invitations: only the hash is stored.
func HashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}
