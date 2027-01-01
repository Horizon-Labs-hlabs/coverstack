package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"coverstack/internal/audit"
	"coverstack/internal/auth"
	"coverstack/internal/vault"
)

type ctxKey int

const (
	ctxPrincipal ctxKey = iota
	ctxIP
)

// Principal is the signed-in user of a request. dek is the opened data key; it
// lives only as long as the request.
type Principal struct {
	UserID      string
	Username    string
	Role        string
	TOTPEnabled bool
	MFAPending  bool
	MustEnroll  bool
	OIDC        bool // this session was opened through the identity provider
	OIDCLinked  bool
	Remember    bool // stays signed in on this device
	SessionHash []byte
	dek         []byte
	private     *vault.PrivateKey // opens the keys of the user's spaces
}

// stage says how far a sign-in has come.
type stage int

const (
	codePending stage = iota // password correct, second factor missing
	signedIn
	viaOIDC
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func principal(r *http.Request) *Principal {
	p, _ := r.Context().Value(ctxPrincipal).(*Principal)
	return p
}

func clientIPFrom(r *http.Request) string {
	s, _ := r.Context().Value(ctxIP).(string)
	return s
}

func actor(r *http.Request) audit.Actor {
	a := audit.Actor{IP: clientIPFrom(r)}
	if p := principal(r); p != nil {
		a.UserID, a.Username = p.UserID, p.Username
	}
	return a
}

func typeName(v any) string { return fmt.Sprintf("%T", v) }

func (s *Server) cookieName() string {
	if s.cfg.CookieSecure {
		return "__Host-cs_session"
	}
	return "cs_session"
}

func (s *Server) setCookie(w http.ResponseWriter, token string, maxAge int) {
	//nolint:gosec // G124: Secure follows CS_COOKIE_SECURE (off only for plain-HTTP dev setups)
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: token, Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	})
}

// createSession issues a fresh session and replaces the one the browser sent,
// if any. The data key is wrapped with a key only the browser can derive.
func (s *Server) createSession(ctx context.Context, q querier, w http.ResponseWriter, r *http.Request, userID string, dek []byte, st stage, remember bool) error {
	remember = remember && s.cfg.SessionRemember > 0
	if c, err := r.Cookie(s.cookieName()); err == nil && c.Value != "" {
		if _, err := q.Exec(ctx, `DELETE FROM sessions WHERE id_hash=$1`, auth.HashToken(c.Value)); err != nil {
			return err
		}
	}
	token := auth.RandomToken()
	life := s.cfg.SessionMax
	switch {
	case st == codePending:
		life = 5 * time.Minute
	case remember:
		life = s.cfg.SessionRemember
	}
	sealed, err := vault.Seal(s.keys.SessionKey(token), dek, "session:"+userID)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `INSERT INTO sessions(id_hash, user_id, mfa_pending, oidc, dek, expires_at, ip, user_agent, remember)
		VALUES ($1,$2,$3,$4,$5,now() + make_interval(secs => $6),$7,$8,$9)`,
		auth.HashToken(token), userID, st == codePending, st == viaOIDC, sealed, life.Seconds(), clientIPFrom(r), truncate(r.UserAgent(), 300), remember); err != nil {
		return err
	}
	s.setCookie(w, token, int(life.Seconds()))
	return nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
}

// authenticate resolves the session cookie and opens the user's data key.
func (s *Server) authenticate(r *http.Request) (*Principal, error) {
	ctx := r.Context()
	c, err := r.Cookie(s.cookieName())
	if err != nil || c.Value == "" || len(c.Value) > 100 {
		return nil, nil
	}
	p := Principal{SessionHash: auth.HashToken(c.Value)}
	var stale bool
	var sealed, private []byte
	err = s.db.QueryRow(ctx, `SELECT u.id::text, u.username, u.role, u.totp_enabled, u.oidc_subject IS NOT NULL, s.oidc, s.remember, s.mfa_pending, u.private_key, s.dek, s.last_seen_at < now() - interval '1 minute'
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.id_hash = $1 AND s.expires_at > now() AND (s.remember OR s.last_seen_at > now() - make_interval(secs => $2)) AND NOT u.disabled`,
		p.SessionHash, s.cfg.SessionIdle.Seconds()).
		Scan(&p.UserID, &p.Username, &p.Role, &p.TOTPEnabled, &p.OIDCLinked, &p.OIDC, &p.Remember, &p.MFAPending, &private, &sealed, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if p.dek, err = vault.Open(s.keys.SessionKey(c.Value), sealed, "session:"+p.UserID); err != nil {
		return nil, nil //nolint:nilerr // server key changed: the session is worthless, sign in again
	}
	// The identity provider stands for the second factor as long as the account is linked.
	p.OIDC = p.OIDC && p.OIDCLinked
	p.MustEnroll = s.cfg.RequireMFA && !p.TOTPEnabled && !p.OIDC
	if !p.MFAPending {
		if private == nil { // first sign-in, or the first one since version 0002 of the schema
			if err := s.ensureVault(ctx, p.UserID, p.dek); err != nil {
				return nil, err
			}
			if err := s.db.QueryRow(ctx, `SELECT private_key FROM users WHERE id=$1`, p.UserID).Scan(&private); err != nil {
				return nil, err
			}
		}
		if p.private, err = vault.OpenPrivateKey(p.UserID, p.dek, private); err != nil {
			return nil, err
		}
	}
	if stale {
		_, _ = s.db.Exec(ctx, `UPDATE sessions SET last_seen_at = now() WHERE id_hash = $1`, p.SessionHash)
	}
	return &p, nil
}
