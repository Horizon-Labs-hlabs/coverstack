package httpapi

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"coverstack/internal/auth"
	"coverstack/internal/config"
)

// idp is a minimal identity provider. It checks PKCE like a real one; the
// fields let a test make it misbehave.
type idp struct {
	t      *testing.T
	url    string
	key    *rsa.PrivateKey
	claims m // of the next sign-in, on top of the standard ones
	signer *rsa.PrivateKey
	codes  map[string]url.Values
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newIDP(t *testing.T) *idp {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &idp{t: t, key: key, signer: key, codes: map[string]url.Values{}}
	mux := http.NewServeMux()
	out := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		out(w, m{"issuer": p.url, "authorization_endpoint": p.url + "/auth", "token_endpoint": p.url + "/token", "jwks_uri": p.url + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		out(w, m{"keys": []m{{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1", "n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code := auth.RandomToken()
		p.codes[code] = q
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		q := p.codes[r.Form.Get("code")]
		delete(p.codes, r.Form.Get("code"))
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if q == nil || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != b64(sum[:]) {
			w.WriteHeader(400)
			out(w, m{"error": "invalid_grant"})
			return
		}
		now := time.Now()
		c := m{"iss": p.url, "aud": "coverstack", "sub": "sub-1", "nonce": q.Get("nonce"), "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()}
		for k, v := range p.claims {
			c[k] = v
		}
		head, _ := json.Marshal(m{"alg": "RS256", "kid": "1"})
		body, _ := json.Marshal(c)
		msg := b64(head) + "." + b64(body)
		digest := sha256.Sum256([]byte(msg))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, p.signer, crypto.SHA256, digest[:])
		out(w, m{"access_token": "x", "token_type": "Bearer", "id_token": msg + "." + b64(sig)})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p.url = srv.URL
	return p
}

func (e *env) withOIDC(p *idp, allowed, admins []string) {
	base, _ := url.Parse(e.http.URL)
	e.srv.cfg.BaseURL = base
	e.srv.cfg.OIDC = config.OIDC{Issuer: p.url, ClientID: "coverstack", Name: "Test", Scopes: []string{"openid"}, GroupsClaim: "groups", AllowedGroups: allowed, AdminGroups: admins}
	e.srv.oidc = auth.NewOIDC(e.srv.cfg.OIDC, e.http.URL+"/api/auth/oidc/callback")
}

// follow walks through the redirects and returns where the browser ends up.
func (c *client) follow(at string) string {
	c.e.t.Helper()
	res, err := c.c.Get(at) //nolint:noctx // test
	if err != nil {
		c.e.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.Request.URL.RequestURI()
}

func (c *client) sso(want string) {
	c.e.t.Helper()
	if got := c.follow(c.e.http.URL + "/api/auth/oidc/start"); got != want {
		c.e.t.Fatalf("sign-in ends at %s, want %s", got, want)
	}
}

func TestDBOIDC(t *testing.T) {
	e := newEnv(t, true) // with mandatory second factor
	p := newIDP(t)
	e.withOIDC(p, []string{"family"}, []string{"it"})
	p.claims = m{"preferred_username": "clara <x>", "groups": []string{"family"}}
	c := e.client()
	c.sso("/login?error=oidc_setup") // nobody becomes the first user without being an admin
	p.claims["groups"] = []string{"it"}
	c.sso("/login?oidc=1")
	c.do("GET", "/api/contracts", nil, 401) // the provider alone opens nothing
	if got := c.do("GET", "/api/auth/oidc/ticket", nil, 200); got["known"] != false || got["username"] != "clarax" {
		t.Fatalf("ticket: %v", got)
	}
	c.do("POST", "/api/auth/oidc/unlock", m{"password": pass}, 404)
	c.do("POST", "/api/auth/register", m{"oidc": true, "username": "clara", "password": "kurz"}, 400)
	recovery := c.do("POST", "/api/auth/register", m{"oidc": true, "username": "clara", "password": pass}, 201)["recovery_key"]
	me := c.do("GET", "/api/auth/me", nil, 200)
	if me["role"] != "admin" || me["must_enroll"] != false || me["oidc_linked"] != true {
		t.Fatalf("me: %v", me)
	}
	c.do("POST", "/api/contracts", contract("Hausrat"), 201) // no extra second factor needed
	c.do("GET", "/api/auth/oidc/ticket", nil, 401)           // used up
	c.do("POST", "/api/me/password", m{"current": pass, "new": "Neues-Passwort-99"}, 200)
	if c.do("GET", "/api/auth/me", nil, 200)["must_enroll"] != false {
		t.Fatal("the new session forgot the provider")
	}

	// signing in again needs provider and vault password; neither is enough alone
	d := e.client()
	if d.do("POST", "/api/auth/login", m{"username": "clara", "password": "Neues-Passwort-99"}, 401)["error"] != "oidc_required" {
		t.Fatal("the password bypasses the provider")
	}
	d.do("POST", "/api/auth/oidc/unlock", m{"password": "Neues-Passwort-99"}, 401)
	d.sso("/login?oidc=1")
	d.do("POST", "/api/auth/oidc/unlock", m{"password": "falsch-falsch-1"}, 401)
	d.do("GET", "/api/contracts", nil, 401)
	d.do("POST", "/api/auth/oidc/unlock", m{"password": "Neues-Passwort-99"}, 200)
	if got := d.arr("/api/contracts"); len(got) != 1 {
		t.Fatal("vault not readable after the sign-in")
	}
	if x := e.client().do("POST", "/api/auth/recover", m{"username": "clara", "recovery_key": recovery, "password": pass}, 200); x["oidc_required"] != true {
		t.Fatal("the recovery key bypasses the provider")
	}
	d.do("GET", "/api/contracts", nil, 401) // recovery ended all sessions

	// groups are checked at every sign-in
	d.sso("/login?oidc=1")
	d.do("POST", "/api/auth/oidc/unlock", m{"password": pass}, 200)
	p.claims["groups"] = []string{"family"}
	e.client().sso("/login?oidc=1")
	if d.do("GET", "/api/auth/me", nil, 200)["role"] != "admin" {
		t.Fatal("the last admin lost the role")
	}
	ben := e.client()
	p.claims = m{"sub": "sub-2", "preferred_username": "ben", "groups": []string{"family"}}
	ben.sso("/login?oidc=1")
	ben.do("POST", "/api/auth/register", m{"oidc": true, "username": "ben", "password": pass}, 201)
	if ben.do("GET", "/api/auth/me", nil, 200)["role"] != "user" {
		t.Fatal("ben is not a normal user")
	}
	p.claims["groups"] = []string{"it"}
	e.client().sso("/login?oidc=1")
	if ben.do("GET", "/api/auth/me", nil, 200)["role"] != "admin" {
		t.Fatal("role not taken over from the groups")
	}
	p.claims["groups"] = []string{"guests"}
	e.client().sso("/login?error=oidc_denied")
	ben.do("GET", "/api/contracts", nil, 401)
}

func TestDBOIDCLink(t *testing.T) {
	e := newEnv(t, false)
	p := newIDP(t)
	anna, _ := e.firstAdmin()
	if e.client().do("GET", "/api/auth/config", nil, 200)["oidc"] != "" {
		t.Fatal("offered without a provider")
	}
	anna.do("POST", "/api/me/oidc/link", m{"password": pass}, 404)
	e.client().do("GET", "/api/auth/oidc/start", nil, 404)
	e.withOIDC(p, nil, nil)
	e.client().sso("/login?error=oidc_unknown") // no groups configured: linked accounts only
	e.client().do("POST", "/api/auth/register", m{"oidc": true, "username": "x1", "password": pass}, 401)

	anna.do("POST", "/api/me/oidc/link", m{"password": "falsch-falsch-1"}, 401)
	to := anna.do("POST", "/api/me/oidc/link", m{"password": pass}, 200)["url"].(string)
	if got := anna.follow(to); got != "/profile?oidc=linked" {
		t.Fatalf("link ends at %s", got)
	}
	ben := e.invited(anna, "ben", "user")
	to = ben.do("POST", "/api/me/oidc/link", m{"password": pass}, 200)["url"].(string)
	if got := ben.follow(to); got != "/profile?error=oidc_taken" {
		t.Fatalf("second link ends at %s", got)
	}
	c := e.client()
	c.sso("/login?oidc=1")
	c.do("POST", "/api/auth/oidc/unlock", m{"password": pass}, 200)
	if c.do("GET", "/api/auth/me", nil, 200)["username"] != "anna" {
		t.Fatal("wrong account")
	}
	anna.do("POST", "/api/me/oidc/unlink", m{"password": pass}, 200)
	e.client().sso("/login?error=oidc_unknown")
	e.client().do("POST", "/api/auth/login", m{"username": "anna", "password": pass}, 200)
}

// Forged or replayed answers of the provider.
func TestDBOIDCAttacks(t *testing.T) {
	e := newEnv(t, false)
	p := newIDP(t)
	e.firstAdmin()
	e.withOIDC(p, []string{"*"}, nil)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	for name, f := range map[string]func(){
		"foreign key":    func() { p.signer = other },
		"wrong audience": func() { p.claims = m{"aud": "someone-else"} },
		"wrong issuer":   func() { p.claims = m{"iss": "https://evil.example"} },
		"expired":        func() { p.claims = m{"exp": time.Now().Add(-time.Hour).Unix()} },
		"wrong nonce":    func() { p.claims = m{"nonce": "x"} },
		"no subject":     func() { p.claims = m{"sub": ""} },
	} {
		p.signer, p.claims = p.key, nil
		f()
		c := e.client()
		if got := c.follow(e.http.URL + "/api/auth/oidc/start"); got != "/login?error=oidc" {
			t.Errorf("%s: ends at %s", name, got)
		}
		c.do("GET", "/api/auth/oidc/ticket", nil, 401)
	}
	p.signer, p.claims = p.key, nil

	// A callback without the state cookie of this browser (login CSRF), and one used twice.
	var last string
	c := e.client()
	c.c.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.Path, "/api/auth/oidc/callback") {
			last = r.URL.String()
			return http.ErrUseLastResponse
		}
		return nil
	}
	c.follow(e.http.URL + "/api/auth/oidc/start")
	if got := e.client().follow(last); got != "/login?error=oidc" {
		t.Errorf("foreign callback ends at %s", got)
	}
	c.c.CheckRedirect = nil
	if got := c.follow(strings.Replace(last, "state=", "state=x", 1)); got != "/login?error=oidc" {
		t.Errorf("wrong state ends at %s", got)
	}
	if got := c.follow(last); got != "/login?error=oidc" {
		t.Errorf("second use ends at %s", got)
	}
	// a ticket expires
	c.sso("/login?oidc=1")
	e.now = e.now.Add(ticketLifetime + time.Minute)
	c.do("GET", "/api/auth/oidc/ticket", nil, 401)
	if _, err := e.pool.Exec(context.Background(), `SELECT 1`); err != nil {
		t.Fatal(err)
	}
}
