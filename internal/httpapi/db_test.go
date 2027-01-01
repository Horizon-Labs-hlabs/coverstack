package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"coverstack/internal/auth"
	"coverstack/internal/config"
	"coverstack/internal/db"
	"coverstack/internal/vault"
)

// These tests need PostgreSQL 18: CS_TEST_DB_URL=postgres://… scripts/test-db.sh
// Every test gets its own database.

type env struct {
	t    *testing.T
	srv  *Server
	http *httptest.Server
	pool *pgxpool.Pool
	now  time.Time
}

func newEnv(t *testing.T, mfa bool) *env {
	t.Helper()
	url := os.Getenv("CS_TEST_DB_URL")
	if url == "" {
		t.Skip("CS_TEST_DB_URL not set")
	}
	ctx := context.Background()
	root, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("t_%d", time.Now().UnixNano())
	if _, err := root.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = root.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		root.Close()
	})
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	keys, _ := vault.NewKeyring(vault.Random(32))
	e := &env{t: t, pool: pool, now: time.Now()}
	e.srv = New(&config.Config{SessionIdle: time.Hour, SessionMax: 24 * time.Hour, SessionRemember: 7 * 24 * time.Hour, Push: true, RequireMFA: mfa}, pool, keys,
		fstest.MapFS{"index.html": {Data: []byte("<!doctype html>app")}}, "test")
	e.srv.now = func() time.Time { return e.now }
	// Rate limits have their own test; here they would only get in the way.
	e.srv.loginLimiter, e.srv.userLimiter = auth.NewLimiter(time.Microsecond, 1e6), auth.NewLimiter(time.Microsecond, 1e6)
	if err := e.srv.PrepareSetup(ctx); err != nil {
		t.Fatal(err)
	}
	e.http = httptest.NewServer(e.srv.Handler())
	t.Cleanup(e.http.Close)
	return e
}

type client struct {
	e *env
	c *http.Client
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e, &http.Client{Jar: jar}}
}

func (c *client) raw(method, path string, body []byte, h map[string]string) (int, []byte, http.Header) {
	c.e.t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), method, c.e.http.URL+path, bytes.NewReader(body))
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b, res.Header
}

// do sends JSON, checks the status and returns the decoded answer.
func (c *client) do(method, path string, in any, want int) map[string]any {
	c.e.t.Helper()
	var body []byte
	if in != nil {
		body, _ = json.Marshal(in)
	}
	status, b, _ := c.raw(method, path, body, map[string]string{"Content-Type": "application/json"})
	if status != want {
		c.e.t.Fatalf("%s %s: status %d, want %d: %s", method, path, status, want, b)
	}
	var out map[string]any
	if json.Unmarshal(b, &out) != nil {
		out = map[string]any{"raw": string(b)}
	}
	return out
}

type m = map[string]any

const pass = "Regenbogen-Fahrrad-42"

func (e *env) firstAdmin() (*client, string) {
	e.t.Helper()
	c := e.client()
	out := c.do("POST", "/api/auth/register", m{"token": e.srv.setupToken, "username": "anna", "password": pass}, 201)
	return c, out["recovery_key"].(string)
}

func (e *env) invited(admin *client, name, role string) *client {
	e.t.Helper()
	tok := admin.do("POST", "/api/invites", m{"role": role}, 201)["token"]
	c := e.client()
	c.do("POST", "/api/auth/register", m{"token": tok, "username": name, "password": pass}, 201)
	return c
}

func contract(name string) m {
	return m{"kind": "insurance", "category": "liability", "name": name, "provider": "Musterversicherung", "number": "VS-4711",
		"amount_cents": 5988, "interval": 12, "first_due": "2027-01-01", "contact": m{"name": "Erika Beispiel", "phone": "0711 123"}}
}

func TestDBSetupOnlyOnce(t *testing.T) {
	e := newEnv(t, false)
	tok := e.srv.setupToken
	e.client().do("POST", "/api/auth/register", m{"token": "wrong", "username": "eve", "password": pass}, 400)
	e.client().do("POST", "/api/auth/register", m{"token": tok, "username": "anna", "password": "short"}, 400)
	e.firstAdmin()
	e.client().do("POST", "/api/auth/register", m{"token": tok, "username": "eve", "password": pass}, 400)
	e.client().do("POST", "/api/auth/register", m{"token": "", "username": "eve", "password": pass}, 400)
}

func TestDBSetupTokenExpires(t *testing.T) {
	e := newEnv(t, false)
	e.now = e.now.Add(setupLifetime + time.Minute)
	e.client().do("POST", "/api/auth/register", m{"token": e.srv.setupToken, "username": "anna", "password": pass}, 400)
}

// The promise of the product: nothing a user enters is readable in the database.
func TestDBNothingInPlaintext(t *testing.T) {
	e := newEnv(t, false)
	anna, recovery := e.firstAdmin()
	id := anna.do("POST", "/api/contracts", contract("Privathaftpflicht"), 201)["id"].(string)
	anna.do("POST", "/api/accounts", m{"type": "checking", "name": "Haushaltskonto", "bank": "Musterbank", "iban": "DE89370400440532013000", "balance_cents": 123456, "balance_date": "2026-12-01", "liquid": true}, 201)
	anna.do("POST", "/api/plans", m{"category": "holiday", "name": "Gardasee", "start": "2027-06-01", "items": []m{{"title": "Ferienhaus", "amount_cents": 98765, "due": "2027-03-01"}}}, 201)
	home := anna.do("POST", "/api/spaces", m{"name": "Villa Kunterbunt"}, 201)["id"].(string)
	anna.do("POST", "/api/spaces/"+home+"/budgets", m{"category": "groceries", "name": "Wocheneinkauf", "amount_cents": 76543, "start": "2026-12-01"}, 201)
	anna.do("POST", "/api/spaces/"+home+"/spendings", m{"title": "Bauernmarkt", "amount_cents": 43219, "date": "2026-12-05"}, 201)
	anna.raw("POST", "/api/contracts/"+id+"/documents", []byte("%PDF-1.7 Geheimer Vertragstext"), map[string]string{"Content-Type": "application/octet-stream", "X-Filename": "Police%202027.pdf"})

	var dump strings.Builder
	for _, table := range []string{"users", "sessions", "records", "documents", "audit_log", "invites", "spaces", "space_members", "push_devices", "reminders"} {
		rows, err := e.pool.Query(context.Background(), `SELECT to_jsonb(t)::text FROM `+table+` t`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			dump.WriteString(s)
		}
		// bytea columns appear as hex: also look for the text itself
	}
	hay := strings.ToLower(dump.String())
	if !strings.Contains(hay, "anna") || len(hay) < 2000 {
		t.Fatal("the dump does not look complete")
	}
	// bytea shows up as hex, where "5988" is nothing but noise: there only the
	// hex form of the text counts.
	// The digits of random ids and of timestamps are noise as well.
	plain := regexp.MustCompile(`\\\\x[0-9a-f]*|[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}|\d{4}-\d\d-\d\dt\d\d:\d\d:\d\d(\.\d+)?`).ReplaceAllString(hay, "")
	for _, secret := range []string{"haftpflicht", "Musterversicherung", "VS-4711", "Erika", "5988", "2027-01-01", "Haushaltskonto", "DE8937", "123456",
		"Gardasee", "98765", "Villa", "Kunterbunt", "Wocheneinkauf", "76543", "Bauernmarkt", "43219", "Geheimer", "Police", pass, recovery, strings.ReplaceAll(recovery, "-", "")} {
		if strings.Contains(plain, strings.ToLower(secret)) || strings.Contains(hay, fmt.Sprintf("%x", secret)) {
			t.Errorf("%q is readable in the database", secret)
		}
	}
}

func TestDBUsersAreIsolated(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	ben := e.invited(anna, "ben", "user")
	id := ben.do("POST", "/api/contracts", contract("Bens Police"), 201)["id"].(string)
	st, b, _ := ben.raw("POST", "/api/contracts/"+id+"/documents", []byte("%PDF-1.7 x"), map[string]string{"Content-Type": "application/octet-stream", "X-Filename": "a.pdf"})
	var doc m
	if st != 201 || json.Unmarshal(b, &doc) != nil {
		t.Fatalf("upload: %d %s", st, b)
	}
	docID := doc["id"].(string)

	// anna is admin and still sees nothing of ben
	if got := anna.do("GET", "/api/contracts", nil, 200)["raw"]; strings.TrimSpace(got.(string)) != "[]" {
		t.Fatalf("admin sees foreign contracts: %s", got)
	}
	anna.do("PUT", "/api/contracts/"+id, contract("x"), 404)
	anna.do("DELETE", "/api/contracts/"+id, nil, 404)
	anna.do("GET", "/api/documents/"+docID, nil, 404)
	anna.do("DELETE", "/api/documents/"+docID, nil, 404)
	anna.do("GET", "/api/contracts/"+id+"/documents", nil, 404)
	if st, _, _ := anna.raw("POST", "/api/contracts/"+id+"/documents", []byte("%PDF-1.7 x"), map[string]string{"Content-Type": "application/octet-stream"}); st != 404 {
		t.Fatalf("upload to a foreign contract: %d", st)
	}
	// Even a row moved to another owner in the database does not open.
	if _, err := e.pool.Exec(context.Background(), `UPDATE records SET space_id=(SELECT s.id FROM spaces s JOIN users u ON u.id=s.owner_id WHERE username='anna' AND area='insurance')`); err != nil {
		t.Fatal(err)
	}
	anna.do("GET", "/api/contracts", nil, 500)
}

// One broker for several contracts, changed in one place. One contract that is
// out of reach stops the whole change.
func TestDBContactForSeveralContracts(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	ben := e.invited(anna, "ben", "user")
	add := func(c *client, name string) string {
		return c.do("POST", "/api/contracts", contract(name), 201)["id"].(string)
	}
	one, two, foreign := add(anna, "Hausrat"), add(anna, "Kfz"), add(ben, "Reise")
	doc := anna.upload(one, "%PDF-1.7 Police")
	contacts := func() string {
		out := ""
		for _, c := range anna.arr("/api/contracts") {
			out += fmt.Sprint(c["name"], "=", c["contact"].(m)["name"], " ", c["number"], ";")
		}
		return out
	}
	broker := m{"name": " Maria Makler ", "email": "maria@example.com"}
	anna.do("POST", "/api/contacts", m{"contact": broker, "set": []string{one, foreign}}, 404)
	if got := contacts(); got != "Hausrat=Erika Beispiel VS-4711;Kfz=Erika Beispiel VS-4711;" {
		t.Fatalf("half a change: %s", got)
	}
	anna.do("POST", "/api/contacts", m{"contact": broker, "set": []string{one, two}}, 204)
	if got := contacts(); got != "Hausrat=Maria Makler VS-4711;Kfz=Maria Makler VS-4711;" {
		t.Fatalf("assigned: %s", got)
	}
	anna.do("POST", "/api/contacts", m{"contact": broker, "set": []string{one}, "clear": []string{two}}, 204)
	if got := contacts(); got != "Hausrat=Maria Makler VS-4711;Kfz= VS-4711;" {
		t.Fatalf("removed: %s", got)
	}
	if st, b, _ := anna.raw("GET", "/api/documents/"+doc, nil, nil); st != 200 || string(b) != "%PDF-1.7 Police" {
		t.Fatalf("document: %d", st)
	}
	anna.do("POST", "/api/contacts", m{"contact": m{"email": "x\r\ny"}, "set": []string{one}}, 400)
	anna.do("POST", "/api/contacts", m{"contact": broker}, 400)
}

// Every route except the public ones refuses anonymous callers, and the
// administration refuses normal users.
func TestDBAccessMatrix(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	ben, anon := e.invited(anna, "ben", "user"), e.client()
	const id = "/0190b1c2-0000-7000-8000-000000000000"
	userRoutes := []string{"GET /api/me/reminder", "PUT /api/me/reminder", "POST /api/me/push", "POST /api/me/push/remove", "POST /api/me/push/test", "POST /api/me/password", "POST /api/me/recovery-key", "POST /api/me/totp/setup", "POST /api/me/totp/enable", "POST /api/me/totp/disable",
		"GET /api/me/sessions", "POST /api/me/sessions/revoke", "GET /api/me/activity", "POST /api/me/delete", "POST /api/export", "GET /api/overview", "GET /api/forecast",
		"GET /api/contracts", "POST /api/contracts", "PUT /api/contracts" + id, "DELETE /api/contracts" + id, "GET /api/plans", "POST /api/plans", "PUT /api/plans" + id, "DELETE /api/plans" + id,
		"GET /api/accounts", "POST /api/accounts", "PUT /api/accounts" + id, "DELETE /api/accounts" + id,
		"GET /api/contracts" + id + "/documents", "POST /api/contracts" + id + "/documents", "GET /api/documents" + id, "DELETE /api/documents" + id,
		"POST /api/contacts", "POST /api/me/oidc/link", "POST /api/me/oidc/unlink", "POST /api/shares", "GET /api/spaces", "POST /api/spaces", "PATCH /api/spaces" + id, "DELETE /api/spaces" + id,
		"POST /api/spaces" + id + "/accept", "DELETE /api/spaces" + id + "/members" + id, "GET /api/spaces" + id + "/month", "POST /api/contracts" + id + "/move", "POST /api/plans" + id + "/move",
		"PUT /api/budgets" + id, "DELETE /api/budgets" + id, "PUT /api/spendings" + id, "DELETE /api/spendings" + id}
	for _, kind := range []string{"contracts", "plans", "accounts", "budgets", "spendings"} {
		userRoutes = append(userRoutes, "GET /api/spaces"+id+"/"+kind, "POST /api/spaces"+id+"/"+kind)
	}
	adminRoutes := []string{"GET /api/users", "PATCH /api/users" + id, "DELETE /api/users" + id, "GET /api/invites", "POST /api/invites", "DELETE /api/invites" + id}
	for _, r := range append(userRoutes, adminRoutes...) {
		method, path, _ := strings.Cut(r, " ")
		anon.do(method, path, m{}, 401)
	}
	for _, r := range adminRoutes {
		method, path, _ := strings.Cut(r, " ")
		ben.do(method, path, m{}, 403)
	}
}

func code(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	for i := range 1_000_000 {
		c := fmt.Sprintf("%06d", i)
		if n, ok := auth.VerifyTOTP(secret, c, at, 0); ok && n == at.Unix()/30 {
			return c
		}
	}
	t.Fatal("no code")
	return ""
}

func TestDBSecondFactor(t *testing.T) {
	e := newEnv(t, true)
	anna, recovery := e.firstAdmin()
	anna.do("GET", "/api/overview", nil, 403) // enrollment is mandatory
	secret := anna.do("POST", "/api/me/totp/setup", m{}, 200)["secret"].(string)
	anna.do("POST", "/api/me/totp/enable", m{"code": "abc"}, 401)
	anna.do("POST", "/api/me/totp/enable", m{"code": code(t, secret, e.now)}, 200)
	anna.do("POST", "/api/contracts", contract("Hausrat"), 201)

	c := e.client()
	if c.do("POST", "/api/auth/login", m{"username": "ANNA", "password": pass}, 200)["mfa_required"] != true {
		t.Fatal("second factor not requested")
	}
	c.do("GET", "/api/contracts", nil, 401)
	if _, leak := c.do("GET", "/api/auth/me", nil, 200)["username"]; leak {
		t.Fatal("pending session reveals the account")
	}
	c.do("POST", "/api/auth/totp", m{"code": code(t, secret, e.now)}, 401) // replay
	e.now = e.now.Add(time.Minute)
	good := code(t, secret, e.now)
	c.do("POST", "/api/auth/totp", m{"code": good}, 200)
	if got := c.do("GET", "/api/contracts", nil, 200)["raw"].(string); !strings.Contains(got, "Hausrat") {
		t.Fatal("vault not readable after sign-in")
	}

	// The recovery key replaces the password, not the second factor.
	lost := e.client()
	lost.do("POST", "/api/auth/recover", m{"username": "anna", "recovery_key": vault.NewRecoveryKey(), "password": "Neues-Passwort-99"}, 401)
	if lost.do("POST", "/api/auth/recover", m{"username": "anna", "recovery_key": recovery, "password": "Neues-Passwort-99"}, 200)["mfa_required"] != true {
		t.Fatal("recovery skips the second factor")
	}
	c.do("GET", "/api/contracts", nil, 401) // all sessions ended
	lost.do("GET", "/api/contracts", nil, 401)
	e.now = e.now.Add(time.Minute)
	lost.do("POST", "/api/auth/totp", m{"code": code(t, secret, e.now)}, 200)
	if got := lost.do("GET", "/api/contracts", nil, 200)["raw"].(string); !strings.Contains(got, "Hausrat") {
		t.Fatal("vault not readable after recovery")
	}

	// Five wrong codes lock the account, even for the right code.
	g := e.client()
	g.do("POST", "/api/auth/login", m{"username": "anna", "password": "Neues-Passwort-99"}, 200)
	for range 4 {
		g.do("POST", "/api/auth/totp", m{"code": "x"}, 401)
	}
	if g.do("POST", "/api/auth/totp", m{"code": "x"}, 401)["error"] != "login_locked" {
		t.Fatal("not locked after five wrong codes")
	}
	e.now = e.now.Add(time.Minute)
	g.do("POST", "/api/auth/login", m{"username": "anna", "password": "Neues-Passwort-99"}, 200)
	g.do("POST", "/api/auth/totp", m{"code": code(t, secret, e.now)}, 401)
}

func TestDBPasswordChange(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	anna.do("POST", "/api/contracts", contract("Hausrat"), 201)
	other := e.client()
	other.do("POST", "/api/auth/login", m{"username": "anna", "password": pass}, 200)
	anna.do("POST", "/api/me/password", m{"current": "falsch-falsch-1", "new": "Neues-Passwort-99"}, 401)
	anna.do("POST", "/api/me/password", m{"current": pass, "new": "Neues-Passwort-99"}, 200)
	anna.do("GET", "/api/contracts", nil, 200)
	other.do("GET", "/api/contracts", nil, 401)
	other.do("POST", "/api/auth/login", m{"username": "anna", "password": pass}, 401)
	other.do("POST", "/api/auth/login", m{"username": "anna", "password": "Neues-Passwort-99"}, 200)
	if got := other.do("GET", "/api/contracts", nil, 200)["raw"].(string); !strings.Contains(got, "Hausrat") {
		t.Fatal("vault lost with the password change")
	}
	newKey := anna.do("POST", "/api/me/recovery-key", m{"password": "Neues-Passwort-99"}, 200)["recovery_key"]
	e.client().do("POST", "/api/auth/recover", m{"username": "anna", "recovery_key": newKey, "password": "Drittes-Passwort-7"}, 200)
}

func TestDBUserAdministration(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	tok := anna.do("POST", "/api/invites", m{"role": "user"}, 201)["token"]
	ben := e.client()
	ben.do("POST", "/api/auth/register", m{"token": tok, "username": "Anna", "password": pass}, 409) // name taken, invitation stays valid
	ben.do("POST", "/api/auth/register", m{"token": tok, "username": "ben", "password": pass}, 201)
	e.client().do("POST", "/api/auth/register", m{"token": tok, "username": "eve", "password": pass}, 400) // used
	var benID, annaID string
	if err := e.pool.QueryRow(context.Background(), `SELECT (SELECT id::text FROM users WHERE username='ben'), (SELECT id::text FROM users WHERE username='anna')`).Scan(&benID, &annaID); err != nil {
		t.Fatal(err)
	}
	anna.do("PATCH", "/api/users/"+annaID, m{"role": "user", "disabled": false}, 400)
	anna.do("POST", "/api/me/delete", m{"password": pass}, 409) // last admin
	anna.do("PATCH", "/api/users/"+benID, m{"role": "user", "disabled": true}, 200)
	ben.do("GET", "/api/contracts", nil, 401)
	ben.do("POST", "/api/auth/login", m{"username": "ben", "password": pass}, 401)
	anna.do("DELETE", "/api/users/"+benID, nil, 204)
	anna.do("POST", "/api/me/delete", m{"password": pass}, 200)
	if e.client().do("GET", "/api/auth/config", nil, 200)["setup_required"] != true {
		t.Fatal("empty instance must offer the setup again")
	}
}

func TestDBDocuments(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	id := anna.do("POST", "/api/contracts", contract("Hausrat"), 201)["id"].(string)
	up := func(body, name, ct string) int {
		st, _, _ := anna.raw("POST", "/api/contracts/"+id+"/documents", []byte(body), map[string]string{"Content-Type": ct, "X-Filename": name})
		return st
	}
	const bin = "application/octet-stream"
	if st := up("<html><script>alert(1)</script>", "police.pdf", bin); st != 400 {
		t.Fatalf("HTML disguised as PDF: %d", st)
	}
	if st := up("%PDF-1.7", "a.pdf", "text/plain"); st != 415 {
		t.Fatalf("simple content type: %d", st)
	}
	if st := up("%PDF-"+strings.Repeat("x", maxUpload), "a.pdf", bin); st != 413 {
		t.Fatalf("too large: %d", st)
	}
	if st := up("%PDF-1.7 Inhalt", "..%2F..%2Fetc%0D%0APolice%20%C3%9C.pdf", bin); st != 201 {
		t.Fatalf("upload: %d", st)
	}
	_, b, _ := anna.raw("GET", "/api/contracts/"+id+"/documents", nil, nil)
	var docs []document
	if err := json.Unmarshal(b, &docs); err != nil || len(docs) != 1 || docs[0].Name != "etcPolice Ü.pdf" || docs[0].Type != "application/pdf" {
		t.Fatalf("list: %s", b)
	}
	st, b, h := anna.raw("GET", "/api/documents/"+docs[0].ID, nil, nil)
	if st != 200 || string(b) != "%PDF-1.7 Inhalt" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("download: %d %s %v", st, b, h)
	}
	anna.do("DELETE", "/api/contracts/"+id, nil, 204)
	anna.do("GET", "/api/documents/"+docs[0].ID, nil, 404)
}

func TestDBFinanceAPI(t *testing.T) {
	e := newEnv(t, false)
	e.now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	anna, _ := e.firstAdmin()
	c := anna.do("POST", "/api/contracts", contract("Hausrat"), 201)
	c["amount_cents"] = 7000
	anna.do("PUT", "/api/contracts/"+c["id"].(string), c, 200)
	bad := contract("x")
	bad["portal"] = "javascript:alert(1)"
	if anna.do("POST", "/api/contracts", bad, 400)["field"] != "portal" {
		t.Fatal("validation must name the field")
	}
	anna.do("POST", "/api/contracts", m{"unknown": 1}, 400)
	_, b, _ := anna.raw("GET", "/api/forecast?from=2027-01&months=1", nil, nil)
	var f []m
	if err := json.Unmarshal(b, &f); err != nil || len(f) != 1 || f[0]["insurance"] != 7000.0 || f[0]["balance"] != nil {
		t.Fatalf("forecast: %s", b)
	}
	for _, q := range []string{"?months=0", "?months=999", "?from=x", "?from=2027-13"} {
		anna.do("GET", "/api/forecast"+q, nil, 400)
	}
	o := anna.do("GET", "/api/overview", nil, 200)
	if o["today"] != "2026-12-18" || len(o["months"].([]any)) != 12 || len(o["upcoming"].([]any)) != 1 {
		t.Fatalf("overview: %v", o)
	}
	anna.do("POST", "/api/export", m{"password": "falsch-falsch-1"}, 401)
	if x := anna.do("POST", "/api/export", m{"password": pass}, 200); !strings.Contains(fmt.Sprint(x["data"]), "Hausrat") {
		t.Fatal("export is empty")
	}
}

func TestDBAuditIsAppendOnly(t *testing.T) {
	e := newEnv(t, false)
	e.firstAdmin()
	for _, q := range []string{`UPDATE audit_log SET ip='x'`, `DELETE FROM audit_log`} {
		if _, err := e.pool.Exec(context.Background(), q); err == nil {
			t.Errorf("%s succeeded", q)
		}
	}
}

func TestDBHTTPHardening(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	st, _, _ := anna.raw("POST", "/api/me/sessions/revoke", []byte("{}"), map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"})
	if st != 403 {
		t.Fatalf("cross-site request: %d", st)
	}
	st, b, h := anna.raw("GET", "/irgendwo", nil, nil)
	if st != 200 || !bytes.Contains(b, []byte("app")) {
		t.Fatalf("SPA fallback: %d", st)
	}
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") {
		t.Fatalf("CSP: %s", csp)
	}
	if _, _, h := anna.raw("GET", "/api/contracts", nil, nil); h.Get("Cache-Control") != "no-store" {
		t.Fatal("financial data must not be cached")
	}
	anna.do("GET", "/api/unbekannt", nil, 404)
}

// The wrapped data key must not outlive the session it belongs to.
func TestDBIdleSessionIsRemoved(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	admin, _ := e.firstAdmin()
	bob := e.invited(admin, "bob", "user")
	count := func() (n int) {
		_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&n)
		return n
	}
	if _, err := e.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = now() - interval '61 minutes' WHERE user_id = (SELECT id FROM users WHERE username='bob')`); err != nil {
		t.Fatal(err)
	}
	bob.do("GET", "/api/contracts", nil, 401)
	before := count()
	e.srv.cleanup(ctx)
	if before != 2 || count() != 1 {
		t.Fatalf("sessions before %d, after %d; want 2 and 1", before, count())
	}
	admin.do("GET", "/api/contracts", nil, 200)
}
