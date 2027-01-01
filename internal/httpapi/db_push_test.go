package httpapi

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// pushService stands in for the push services on the internet.
type pushService struct {
	status int
	got    []*http.Request
}

func (p *pushService) RoundTrip(r *http.Request) (*http.Response, error) {
	p.got = append(p.got, r)
	return &http.Response{StatusCode: p.status, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

func subscription(t *testing.T, name string) m {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := base64.RawURLEncoding
	return m{"endpoint": "https://web.push.apple.com/" + name, "p256dh": b.EncodeToString(k.PublicKey().Bytes()), "auth": b.EncodeToString(make([]byte, 16)), "lang": "de"}
}

func TestNextReminder(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		day         int
		after, want string
	}{
		{15, "2027-01-01T12:00:00Z", "2027-01-15T08:00:00Z"},
		{1, "2027-01-01T07:59:00Z", "2027-01-01T08:00:00Z"},
		{1, "2027-01-01T08:00:00Z", "2027-02-01T08:00:00Z"},
		{31, "2027-02-01T00:00:00Z", "2027-02-28T08:00:00Z"},
		{31, "2027-02-28T08:00:00Z", "2027-03-31T07:00:00Z"}, // summer time
		{31, "2027-12-31T08:00:00Z", "2028-01-31T08:00:00Z"},
		{1, "2027-01-31T23:30:00Z", "2027-02-01T08:00:00Z"}, // already February in Berlin
	} {
		after, _ := time.Parse(time.RFC3339, c.after)
		if got := nextReminder(c.day, berlin, after).UTC().Format(time.RFC3339); got != c.want {
			t.Errorf("day %d after %s: %s, want %s", c.day, c.after, got, c.want)
		}
	}
}

func TestDBReminder(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	svc := &pushService{status: 201}
	e.srv.push.HTTP.Transport = svc
	anna, _ := e.firstAdmin()
	ben := e.invited(anna, "ben", "user")
	e.now = time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	remind := func(want int) {
		t.Helper()
		svc.got = nil
		if err := e.srv.remind(ctx); err != nil {
			t.Fatal(err)
		}
		if len(svc.got) != want {
			t.Fatalf("%d messages, want %d", len(svc.got), want)
		}
	}

	e.client().do("GET", "/api/me/reminder", nil, 401)
	phone := subscription(t, "phone")
	anna.do("POST", "/api/me/push", phone, 200)
	anna.do("POST", "/api/me/push", phone, 200) // again: still one device
	anna.do("POST", "/api/me/push", m{"endpoint": "https://10.0.0.1/", "p256dh": phone["p256dh"], "auth": phone["auth"], "lang": "de"}, 400)
	for _, bad := range []m{{"day": 32, "tz": "Europe/Berlin"}, {"day": -1, "tz": "Europe/Berlin"}, {"day": 5, "tz": "Moon/Base"}, {"day": 5, "tz": ""}, {"day": 5, "tz": "../../etc/passwd"}} {
		anna.do("PUT", "/api/me/reminder", bad, 400)
	}
	anna.do("PUT", "/api/me/reminder", m{"day": 15, "tz": "Europe/Berlin"}, 200)
	if r := anna.do("GET", "/api/me/reminder", nil, 200); r["day"] != float64(15) || len(r["devices"].([]any)) != 1 || r["key"] == "" {
		t.Fatalf("%v", r)
	}
	if r := ben.do("GET", "/api/me/reminder", nil, 200); r["day"] != float64(0) || len(r["devices"].([]any)) != 0 {
		t.Fatalf("ben sees %v", r)
	}

	remind(0) // not due yet
	e.now = time.Date(2027, 1, 15, 8, 0, 30, 0, time.UTC)
	remind(1)
	if h := svc.got[0].Header; h.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(h.Get("Authorization"), "vapid t=") {
		t.Fatalf("headers %v", h)
	}
	remind(0) // once a month

	// The push service is down: again a quarter of an hour later.
	e.now = time.Date(2027, 2, 15, 9, 0, 0, 0, time.UTC)
	svc.status = 503
	remind(1)
	remind(0)
	e.now = e.now.Add(reminderRetry)
	svc.status = 201
	remind(1)
	remind(0)
	e.now = time.Date(2027, 3, 15, 7, 0, 0, 0, time.UTC)
	svc.status = 201
	remind(0)
	e.now = time.Date(2027, 3, 15, 8, 0, 1, 0, time.UTC)
	remind(1)

	// Somebody else signs in with the same browser and takes the device over.
	ben.do("POST", "/api/me/push", phone, 200)
	anna.do("POST", "/api/me/push/test", nil, 502)
	anna.do("POST", "/api/me/push/remove", m{"endpoint": phone["endpoint"]}, 200) // not hers any more
	ben.do("POST", "/api/me/push/test", nil, 200)

	// A device that is gone is forgotten.
	svc.status = 410
	ben.do("POST", "/api/me/push/test", nil, 502)
	if r := ben.do("GET", "/api/me/reminder", nil, 200); len(r["devices"].([]any)) != 0 {
		t.Fatalf("%v", r)
	}

	// Switched off, and accounts that are locked.
	svc.status = 201
	anna.do("POST", "/api/me/push", phone, 200)
	e.now = time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)
	if _, err := e.pool.Exec(ctx, `UPDATE users SET disabled=true WHERE username='anna'`); err != nil {
		t.Fatal(err)
	}
	remind(0)
	if _, err := e.pool.Exec(ctx, `UPDATE users SET disabled=false WHERE username='anna'`); err != nil {
		t.Fatal(err)
	}
	anna.do("PUT", "/api/me/reminder", m{"day": 0}, 200)
	remind(0)

	var leaked bool
	if err := e.pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM push_devices WHERE position('apple'::bytea IN sealed) > 0)`).Scan(&leaked); err != nil || leaked {
		t.Fatalf("address readable in the database: %v %v", leaked, err)
	}
}

func TestDBPushSwitchedOff(t *testing.T) {
	e := newEnv(t, false)
	e.srv.push = nil
	anna, _ := e.firstAdmin()
	if r := anna.do("GET", "/api/me/reminder", nil, 200); r["available"] != false {
		t.Fatalf("%v", r)
	}
	anna.do("PUT", "/api/me/reminder", m{"day": 5, "tz": "Europe/Berlin"}, 404)
	anna.do("POST", "/api/me/push", subscription(t, "x"), 404)
	anna.do("POST", "/api/me/push/test", nil, 404)
}

func TestDBStaySignedIn(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	e.firstAdmin()
	login := func(remember bool) *client {
		c := e.client()
		c.do("POST", "/api/auth/login", m{"username": "anna", "password": pass, "remember": remember}, 200)
		return c
	}
	age := func(d string) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = last_seen_at - $1::interval, expires_at = expires_at - $1::interval`, d); err != nil {
			t.Fatal(err)
		}
		e.srv.cleanup(ctx)
	}
	short, long := login(false), login(true)
	if s := short.do("GET", "/api/auth/me", nil, 200)["idle_seconds"]; s != float64(3600) {
		t.Fatalf("idle %v", s)
	}
	if s := long.do("GET", "/api/auth/me", nil, 200)["idle_seconds"]; s != float64(0) {
		t.Fatalf("idle %v", s)
	}
	age("2 hours")
	short.do("GET", "/api/contracts", nil, 401)
	long.do("GET", "/api/contracts", nil, 200)
	age("6 days 21 hours")
	long.do("GET", "/api/contracts", nil, 200)
	long.do("POST", "/api/me/password", m{"current": pass, "new": pass + "-neu"}, 200) // keeps the choice
	if long.do("GET", "/api/auth/me", nil, 200)["idle_seconds"] != float64(0) {
		t.Fatal("forgotten after the password change")
	}
	age("7 days 1 minute")
	long.do("GET", "/api/contracts", nil, 401)
}

// The choice is made with the password and has to survive the second factor.
func TestDBStaySignedInWithCode(t *testing.T) {
	e := newEnv(t, true)
	c, _ := e.firstAdmin()
	secret := c.do("POST", "/api/me/totp/setup", nil, 200)["secret"].(string)
	c.do("POST", "/api/me/totp/enable", m{"code": code(t, secret, e.now)}, 200)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET totp_last_counter=0`); err != nil {
		t.Fatal(err)
	}
	c = e.client()
	c.do("POST", "/api/auth/login", m{"username": "anna", "password": pass, "remember": true}, 200)
	var pending bool
	if err := e.pool.QueryRow(context.Background(), `SELECT expires_at < now() + interval '6 minutes' FROM sessions WHERE mfa_pending`).Scan(&pending); err != nil || !pending {
		t.Fatalf("a half sign-in must stay short: %v %v", pending, err)
	}
	c.do("POST", "/api/auth/totp", m{"code": code(t, secret, e.now)}, 200)
	if c.do("GET", "/api/auth/me", nil, 200)["idle_seconds"] != float64(0) {
		t.Fatal("choice lost on the way")
	}
}
