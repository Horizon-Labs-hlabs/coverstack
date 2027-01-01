// Package httpapi serves the REST API and the embedded single-page app.
package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"coverstack/internal/auth"
	"coverstack/internal/config"
	"coverstack/internal/push"
	"coverstack/internal/vault"
)

type Server struct {
	cfg     *config.Config
	db      *pgxpool.Pool
	keys    *vault.Keyring
	oidc    *auth.OIDC   // nil without an identity provider
	push    *push.Sender // nil if notifications are switched off
	static  fs.FS
	version string // build version, shown to signed-in users only

	loginLimiter *auth.Limiter // per network: every attempt that costs an argon2 run
	userLimiter  *auth.Limiter // per account and network: wrong passwords
	apiLimiter   *auth.Limiter

	setupMu      sync.Mutex
	setupToken   string
	setupExpires time.Time

	now func() time.Time
}

func New(cfg *config.Config, db *pgxpool.Pool, keys *vault.Keyring, static fs.FS, version string) *Server {
	s := &Server{
		cfg: cfg, db: db, keys: keys, static: static, version: version, now: time.Now,
		loginLimiter: auth.NewLimiter(6*time.Second, 10),
		userLimiter:  auth.NewLimiter(time.Minute, 5),
		apiLimiter:   auth.NewLimiter(20*time.Millisecond, 200),
	}
	if cfg.OIDC.Issuer != "" {
		s.oidc = auth.NewOIDC(cfg.OIDC, cfg.BaseURL.String()+"/api/auth/oidc/callback")
	}
	if cfg.Push {
		// Push services want to know whom to contact about a server.
		subject := "https://hlabs.biz/coverstack.html"
		if cfg.BaseURL != nil && cfg.BaseURL.Scheme == "https" {
			subject = cfg.BaseURL.String()
		}
		var err error
		if s.push, err = push.New(keys.ServerKey("vapid"), subject); err != nil {
			slog.Error("notifications are off", "err", err)
		}
	}
	return s
}

const setupLifetime = time.Hour

// PrepareSetup generates a one-time setup token when no user exists yet.
func (s *Server) PrepareSetup(ctx context.Context) error {
	var n int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	s.setupToken, s.setupExpires = auth.RandomToken()[:24], s.now().Add(setupLifetime)
	slog.Warn("no user exists yet – open the web UI and use this one-time setup token to create the first account (valid for one hour, restart for a new one)",
		"setup_token", s.setupToken)
	return nil
}

type access int

const (
	public access = iota
	user
	admin
)

type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	mux.Handle("/", s.spa())

	var h http.Handler = mux
	h = http.NewCrossOriginProtection().Handler(h) // CSRF: Sec-Fetch-Site / Origin checks
	h = s.securityHeaders(h)
	h = s.recoverer(h)
	return h
}

// handle registers an API route requiring the given access level. There is no
// way to register a route without stating one.
func (s *Server) handle(mux *http.ServeMux, pattern string, min access, maxBody int64, fn handlerFunc) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		ip := s.clientIP(r)
		if !s.apiLimiter.Allow(auth.NetKey(ip)) {
			writeErr(w, r, errRate)
			return
		}
		ctx := context.WithValue(r.Context(), ctxIP, ip)
		p, err := s.authenticate(r)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		if p != nil {
			ctx = context.WithValue(ctx, ctxPrincipal, p)
		}
		r = r.WithContext(ctx)
		if min > public {
			switch {
			case p == nil || p.MFAPending:
				err = errAuth("unauthenticated", "login required")
			case min == admin && p.Role != "admin":
				err = errForbidden()
			case p.MustEnroll && !strings.HasPrefix(r.URL.Path, "/api/me/"):
				err = &apiError{Status: http.StatusForbidden, Code: "totp_required", Message: "two-factor enrollment required"}
			}
			if err != nil {
				writeErr(w, r, err)
				return
			}
		}
		if err := fn(w, r); err != nil {
			writeErr(w, r, err)
		}
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	csp := strings.Join([]string{
		"default-src 'none'", "script-src 'self'", "style-src 'self'", "img-src 'self' data:",
		"font-src 'self'", "connect-src 'self'", "manifest-src 'self'", "worker-src 'self'", "base-uri 'none'", "form-action 'self'", "frame-ancestors 'none'",
		"require-trusted-types-for 'script'", "trusted-types coverstack-sw",
	}, "; ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		if s.cfg.CookieSecure {
			h.Set("Strict-Transport-Security", "max-age=63072000")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				// Only the type: a panic value could carry decrypted data.
				slog.Error("panic", "route", r.Pattern, "type", typeName(v))
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal", "message": "internal error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// clientIP honours X-Forwarded-For only from configured trusted proxies.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	remote, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	remote = remote.Unmap()
	if !s.trusted(remote) {
		return remote.String()
	}
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			break
		}
		if a = a.Unmap(); !s.trusted(a) {
			return a.String()
		}
	}
	return remote.String()
}

func (s *Server) trusted(a netip.Addr) bool {
	for _, p := range s.cfg.TrustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// spa serves embedded static files; unknown non-API paths get index.html.
func (s *Server) spa() http.Handler {
	files := http.FileServerFS(s.static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, r, errNotFound())
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if st, err := fs.Stat(s.static, p); p != "" && err == nil && !st.IsDir() {
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache") // icons, manifest and the service worker keep their names
			}
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}

// Cleanup removes expired sessions, invitations and audit entries past retention.
func (s *Server) Cleanup(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		s.cleanup(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) cleanup(ctx context.Context) {
	run := func(q string, args ...any) {
		if _, err := s.db.Exec(ctx, q, args...); err != nil && ctx.Err() == nil {
			slog.Warn("cleanup", "err", err)
		}
	}
	// An ended session must not leave its copy of the data key behind.
	run(`DELETE FROM sessions WHERE expires_at < now() OR (NOT remember AND last_seen_at < now() - make_interval(secs => $1))`, s.cfg.SessionIdle.Seconds())
	run(`DELETE FROM invites WHERE expires_at < now()`)
	run(`DELETE FROM audit_log WHERE at < now() - interval '180 days'`)
}
