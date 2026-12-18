package auth

import (
	"encoding/base32"
	"fmt"
	"testing"
	"time"
)

// Test vectors of RFC 6238, appendix B (SHA-1), shortened to six digits.
func TestTOTPVectors(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for at, code := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		n, ok := VerifyTOTP(secret, code, time.Unix(at, 0), 0)
		if !ok {
			t.Errorf("%d: %s refused", at, code)
		}
		if _, again := VerifyTOTP(secret, code, time.Unix(at, 0), n); again {
			t.Errorf("%d: replay accepted", at)
		}
	}
}

func TestPasswordPolicy(t *testing.T) {
	for pw, ok := range map[string]bool{"Regenbogen-Fahrrad-42": true, "kurz": false, "aaaaaaaaaaaaaa": false, "Passwort1234": false, "mein-anna-passwort": false} {
		if (CheckPasswordPolicy(pw, "anna") == nil) != ok {
			t.Errorf("%q: want ok=%v", pw, ok)
		}
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(time.Minute, 3)
	now := time.Unix(1e9, 0)
	l.now = func() time.Time { return now }
	for i := range 4 {
		if l.Allow("a") != (i < 3) {
			t.Fatalf("attempt %d", i)
		}
	}
	if !l.Allow("b") {
		t.Fatal("other keys are independent")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("one token per interval")
	}
	// A flood of keys neither grows without bound nor blocks new ones.
	l.max = 100
	for i := range 1000 {
		now = now.Add(time.Millisecond)
		if !l.Allow(fmt.Sprint("flood", i)) {
			t.Fatal("new key refused under flood")
		}
	}
	if len(l.entries) > 100 {
		t.Fatalf("%d entries", len(l.entries))
	}
}

func TestNetKey(t *testing.T) {
	if NetKey("2001:db8:1:2:3::4") != NetKey("2001:db8:1:2::9") || NetKey("2001:db8:1:2::9") == NetKey("2001:db8:1:3::9") {
		t.Fatal("IPv6 must be grouped by /64")
	}
	if NetKey("192.0.2.1") != "192.0.2.1" {
		t.Fatal("IPv4 stays as it is")
	}
}
