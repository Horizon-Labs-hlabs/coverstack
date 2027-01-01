// Package config loads Coverstack settings from environment variables.
// Every secret can alternatively be provided as a file via <NAME>_FILE
// (Docker secrets), which is the recommended way.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr      string
	BaseURL         *url.URL // public URL; needed for OIDC, otherwise only used to warn about insecure setups
	DatabaseURL     string
	EncryptionKey   []byte // 32 bytes
	CookieSecure    bool
	TLSCertFile     string
	TLSKeyFile      string
	TrustedProxies  []netip.Prefix
	SessionIdle     time.Duration
	SessionMax      time.Duration
	SessionRemember time.Duration // "stay signed in on this device"; 0 does not offer it
	Push            bool          // notifications through the push services of the browser makers
	LogLevel        string
	RequireMFA      bool // every account needs a second factor
	OIDC            OIDC
}

// OIDC is optional. Issuer is empty without an identity provider.
type OIDC struct {
	Issuer        string
	ClientID      string
	ClientSecret  string
	Name          string // on the sign-in button
	Scopes        []string
	GroupsClaim   string
	AllowedGroups []string // may sign in and create an account; "*" is everybody, empty only lets linked accounts in
	AdminGroups   []string
}

// Restricted reports whether groups matter at all.
func (o OIDC) Restricted() bool { return len(o.AllowedGroups)+len(o.AdminGroups) > 0 }

func Load() (*Config, error) {
	c := &Config{
		ListenAddr:      env("CS_LISTEN", ":8080"),
		CookieSecure:    envBool("CS_COOKIE_SECURE", true),
		TLSCertFile:     env("CS_TLS_CERT_FILE", ""),
		TLSKeyFile:      env("CS_TLS_KEY_FILE", ""),
		SessionIdle:     envDur("CS_SESSION_IDLE", 30*time.Minute),
		SessionMax:      envDur("CS_SESSION_MAX", 12*time.Hour),
		SessionRemember: envDur("CS_SESSION_REMEMBER", 7*24*time.Hour),
		Push:            envBool("CS_PUSH", true),
		LogLevel:        env("CS_LOG_LEVEL", "info"),
		RequireMFA:      envBool("CS_REQUIRE_MFA", true),
	}
	if env("CS_SESSION_REMEMBER", "") == "0" {
		c.SessionRemember = 0
	}
	var err error
	if c.DatabaseURL, err = secret("CS_DATABASE_URL"); err != nil {
		return nil, err
	}
	if c.DatabaseURL == "" {
		// Assemble from parts so the password can come from a Docker secret.
		pw, err := secret("CS_DB_PASSWORD")
		if err != nil {
			return nil, err
		}
		q := url.Values{"sslmode": {env("CS_DB_SSLMODE", "disable")}}
		if ca := env("CS_DB_SSLROOTCERT", ""); ca != "" {
			q.Set("sslrootcert", ca) // CA file for sslmode=verify-ca / verify-full
		}
		u := url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(env("CS_DB_USER", "coverstack"), pw),
			Host:     env("CS_DB_HOST", "db") + ":" + env("CS_DB_PORT", "5432"),
			Path:     "/" + env("CS_DB_NAME", "coverstack"),
			RawQuery: q.Encode(),
		}
		c.DatabaseURL = u.String()
	}
	keyB64, err := secret("CS_ENCRYPTION_KEY")
	if err != nil {
		return nil, err
	}
	if keyB64 == "" {
		return nil, errors.New("CS_ENCRYPTION_KEY or CS_ENCRYPTION_KEY_FILE is required (32 random bytes, base64) – e.g. `openssl rand -base64 32`")
	}
	c.EncryptionKey, err = base64.StdEncoding.DecodeString(strings.TrimSpace(keyB64))
	if err != nil || len(c.EncryptionKey) != 32 {
		return nil, errors.New("CS_ENCRYPTION_KEY must be exactly 32 bytes, base64 encoded")
	}
	if b := env("CS_BASE_URL", ""); b != "" {
		u, err := url.Parse(strings.TrimRight(b, "/"))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return nil, fmt.Errorf("CS_BASE_URL is not a valid http(s) URL")
		}
		c.BaseURL = u
	}
	for _, p := range strings.Split(env("CS_TRUSTED_PROXIES", ""), ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pfx, err := netip.ParsePrefix(p)
		if err != nil {
			a, err2 := netip.ParseAddr(p)
			if err2 != nil {
				return nil, fmt.Errorf("CS_TRUSTED_PROXIES: invalid entry %q", p)
			}
			pfx = netip.PrefixFrom(a, a.BitLen())
		}
		c.TrustedProxies = append(c.TrustedProxies, pfx.Masked())
	}
	if c.OIDC, err = loadOIDC(c); err != nil {
		return nil, err
	}
	return c, nil
}

func loadOIDC(c *Config) (OIDC, error) {
	o := OIDC{
		Issuer:        env("CS_OIDC_ISSUER", ""),
		ClientID:      env("CS_OIDC_CLIENT_ID", ""),
		Name:          env("CS_OIDC_NAME", "SSO"),
		Scopes:        fields(env("CS_OIDC_SCOPES", "openid profile email")),
		GroupsClaim:   env("CS_OIDC_GROUPS_CLAIM", "groups"),
		AllowedGroups: commas(env("CS_OIDC_ALLOWED_GROUPS", "")),
		AdminGroups:   commas(env("CS_OIDC_ADMIN_GROUPS", "")),
	}
	if o.Issuer == "" {
		return OIDC{}, nil
	}
	u, err := url.Parse(o.Issuer)
	if err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || c.CookieSecure)) {
		return o, errors.New("CS_OIDC_ISSUER must be an https URL (http only together with CS_COOKIE_SECURE=false, for tests)")
	}
	if o.ClientID == "" {
		return o, errors.New("CS_OIDC_CLIENT_ID is required with CS_OIDC_ISSUER")
	}
	if c.BaseURL == nil {
		return o, errors.New("CS_BASE_URL is required with CS_OIDC_ISSUER, for the address the provider sends users back to")
	}
	if !slices.Contains(o.Scopes, "openid") {
		return o, errors.New("CS_OIDC_SCOPES must contain openid")
	}
	o.ClientSecret, err = secret("CS_OIDC_CLIENT_SECRET") // may be empty: public client with PKCE
	return o, err
}

func fields(s string) []string { return strings.Fields(strings.ReplaceAll(s, ",", " ")) }

// commas splits a list whose entries may contain spaces, as group names do.
func commas(s string) (out []string) {
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	v, err := strconv.ParseBool(env(k, strconv.FormatBool(def)))
	if err != nil {
		return def
	}
	return v
}

func envDur(k string, def time.Duration) time.Duration {
	v, err := time.ParseDuration(env(k, ""))
	if err != nil || v <= 0 {
		return def
	}
	return v
}

// secret reads NAME or the file referenced by NAME_FILE.
func secret(k string) (string, error) {
	if f := os.Getenv(k + "_FILE"); f != "" {
		b, err := os.ReadFile(f) //nolint:gosec // G304: path comes from the operator's own environment (Docker secrets)
		if err != nil {
			return "", fmt.Errorf("reading %s_FILE: %w", k, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return os.Getenv(k), nil
}
