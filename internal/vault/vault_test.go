package vault

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func ring(t *testing.T) *Keyring {
	t.Helper()
	k, err := NewKeyring(Random(32))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSealBindsContext(t *testing.T) {
	key := Random(32)
	c, err := Seal(key, []byte("4.200 €"), "record:alice:1")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(c, []byte("4.200")) {
		t.Fatal("plaintext in ciphertext")
	}
	if p, err := Open(key, c, "record:alice:1"); err != nil || string(p) != "4.200 €" {
		t.Fatalf("round trip: %q %v", p, err)
	}
	if _, err := Open(key, c, "record:bob:1"); err == nil {
		t.Fatal("ciphertext moved to another user must not open")
	}
	if _, err := Open(Random(32), c, "record:alice:1"); err == nil {
		t.Fatal("wrong key must not open")
	}
	c[len(c)-1] ^= 1
	if _, err := Open(key, c, "record:alice:1"); err == nil {
		t.Fatal("tampered ciphertext must not open")
	}
	if _, err := Open(key, []byte("x"), ""); err == nil {
		t.Fatal("short ciphertext must not open")
	}
}

func TestPasswordKeys(t *testing.T) {
	k, salt, ctx := ring(t), Random(16), context.Background()
	v1, kek1, err := k.PasswordKeys(ctx, "correct horse battery", salt, DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	v2, kek2, _ := k.PasswordKeys(ctx, "correct horse battery", salt, DefaultParams)
	if !Equal(v1, v2) || !Equal(kek1, kek2) {
		t.Fatal("derivation must be deterministic")
	}
	if Equal(v1, kek1) {
		t.Fatal("verifier and kek must differ: the verifier is stored")
	}
	if v, _, _ := k.PasswordKeys(ctx, "correct horse batterz", salt, DefaultParams); Equal(v, v1) {
		t.Fatal("wrong password accepted")
	}
	// The same password under another server key gives other keys (pepper).
	if v, _, _ := ring(t).PasswordKeys(ctx, "correct horse battery", salt, DefaultParams); Equal(v, v1) {
		t.Fatal("server key is not part of the derivation")
	}
	if _, _, err := k.PasswordKeys(ctx, "x", salt, Params{MemoryKiB: 8, Time: 1, Threads: 1}); err == nil {
		t.Fatal("weak parameters must be refused")
	}
}

func TestRecoveryKey(t *testing.T) {
	k, r := ring(t), NewRecoveryKey()
	if len(r) != 39 || strings.ContainsAny(r, "ILOU") {
		t.Fatalf("format: %s", r)
	}
	a, err := k.RecoveryKEK(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := k.RecoveryKEK(" " + strings.ToLower(strings.ReplaceAll(r, "-", " ")))
	if err != nil || !Equal(a, b) {
		t.Fatal("spelling variants must work")
	}
	if _, err := k.RecoveryKEK("ABCD-1234"); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestSealJSONHidesLength(t *testing.T) {
	key := Random(32)
	a, _ := SealJSON(key, []byte(`{"amount":1}`), "c")
	b, _ := SealJSON(key, []byte(`{"amount":123456,"name":"Haftpflicht"}`), "c")
	if len(a) != len(b) {
		t.Fatal("length leaks")
	}
	p, err := Open(key, b, "c")
	var v map[string]any
	if err != nil || json.Unmarshal(p, &v) != nil || v["name"] != "Haftpflicht" {
		t.Fatal("padded JSON must parse")
	}
}
