package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"coverstack/internal/audit"
	"coverstack/internal/auth"
	"coverstack/internal/vault"
)

// Signing in through an identity provider proves who somebody is. It does not
// open the vault: the provider never tells us a secret only the user knows,
// and if the server could open vaults after a mere sign-in, so could its
// operator. The vault password therefore stays, and the provider takes the
// place of the second factor.
//
//	start → provider → callback → ticket cookie → unlock with the vault password
//	                                            → or create an account

const ticketLifetime = 10 * time.Minute

// ticket is the proven identity, kept in an encrypted cookie until the vault
// password has been entered.
type ticket struct {
	Subject  string `json:"s"`
	Username string `json:"u"`
	Create   bool   `json:"c"`
	Admin    bool   `json:"a"`
	Expires  int64  `json:"e"`
}

func (s *Server) sealedCookieName(name string) string {
	if s.cfg.CookieSecure {
		return "__Host-" + name
	}
	return name
}

// setSealed stores v encrypted in a cookie. The state cookie has to be Lax, as
// the provider sends the browser back from another site.
func (s *Server) setSealed(w http.ResponseWriter, name string, v any, life time.Duration, mode http.SameSite) error {
	c := &http.Cookie{Name: s.sealedCookieName(name), Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: mode, MaxAge: -1} //nolint:gosec // G124: Secure follows CS_COOKIE_SECURE
	if v != nil {
		doc, err := json.Marshal(v)
		if err != nil {
			return err
		}
		sealed, err := vault.Seal(s.keys.ServerKey(name), doc, name)
		if err != nil {
			return err
		}
		c.Value, c.MaxAge = base64.RawURLEncoding.EncodeToString(sealed), int(life.Seconds())
	}
	http.SetCookie(w, c)
	return nil
}

func (s *Server) readSealed(r *http.Request, name string, v any) bool {
	c, err := r.Cookie(s.sealedCookieName(name))
	if err != nil {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return false
	}
	plain, err := vault.Open(s.keys.ServerKey(name), raw, name)
	return err == nil && json.Unmarshal(plain, v) == nil
}

const (
	stateCookie  = "cs_oidc_state"
	ticketCookie = "cs_oidc_ticket"
)

func (s *Server) ticket(r *http.Request) (t ticket, ok bool) {
	ok = s.oidc != nil && s.readSealed(r, ticketCookie, &t) && s.now().Unix() <= t.Expires
	return t, ok
}

var errNoOIDC = &apiError{Status: http.StatusNotFound, Code: "oidc_off", Message: "no identity provider is configured"}

// GET /api/auth/oidc/start
func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) error {
	if s.oidc == nil {
		return errNoOIDC
	}
	if !s.loginLimiter.Allow(auth.NetKey(clientIPFrom(r))) {
		return errRate
	}
	to, err := s.oidcBegin(w, r, "")
	if err != nil {
		slog.Error("oidc start failed", "err", err)
		to = "/login?error=oidc"
	}
	http.Redirect(w, r, to, http.StatusFound) //nolint:gosec // G710: the address comes from the configured provider
	return nil
}

func (s *Server) oidcBegin(w http.ResponseWriter, r *http.Request, link string) (string, error) {
	to, st, err := s.oidc.Start(r.Context(), s.now(), link)
	if err != nil {
		return "", err
	}
	return to, s.setSealed(w, stateCookie, st, ticketLifetime, http.SameSiteLaxMode)
}

// GET /api/auth/oidc/callback
func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) error {
	if s.oidc == nil {
		return errNoOIDC
	}
	var st auth.OIDCState
	ok := s.readSealed(r, stateCookie, &st)
	_ = s.setSealed(w, stateCookie, nil, 0, http.SameSiteLaxMode) // works once
	back := "/login"
	if st.Link != "" {
		back = "/profile"
	}
	to := func(code string) error {
		http.Redirect(w, r, back+"?"+code, http.StatusFound)
		return nil
	}
	if !ok {
		return to("error=oidc")
	}
	ctx, query := r.Context(), r.URL.Query()
	if e := query.Get("error"); e != "" {
		code := "other" // anybody can call this URL: only known codes reach the log
		for _, known := range []string{"access_denied", "invalid_request", "invalid_scope", "unauthorized_client", "server_error", "temporarily_unavailable"} {
			if e == known {
				code = known
			}
		}
		slog.Warn("oidc sign-in refused by the provider", "code", code)
		return to("error=oidc")
	}
	id, err := s.oidc.Finish(ctx, s.now(), st, query.Get("state"), query.Get("code"))
	if err != nil {
		slog.Warn("oidc sign-in failed", "err", err)
		return to("error=oidc")
	}
	signIn, create, admin := auth.Access(s.cfg.OIDC, id.Groups)
	if !signIn {
		// How many, not which: group names are personal data.
		if len(id.Groups) == 0 {
			slog.Warn("oidc sign-in denied: the provider sent no groups", "claim", s.cfg.OIDC.GroupsClaim)
		} else {
			slog.Warn("oidc sign-in denied: none of the groups is allowed", "claim", s.cfg.OIDC.GroupsClaim, "received", len(id.Groups))
		}
		// Removed from the group: sessions opened through the provider end now.
		if _, err := s.db.Exec(ctx, `DELETE FROM sessions s USING users u WHERE u.id=s.user_id AND s.oidc AND u.oidc_issuer=$1 AND u.oidc_subject=$2`, s.cfg.OIDC.Issuer, id.Subject); err != nil {
			return err
		}
		return to("error=oidc_denied")
	}
	if st.Link != "" {
		return to(s.oidcLinked(ctx, r, st.Link, id.Subject))
	}
	var userID, name, role string
	var disabled bool
	err = s.db.QueryRow(ctx, `SELECT id::text, username, role, disabled FROM users WHERE oidc_issuer=$1 AND oidc_subject=$2`, s.cfg.OIDC.Issuer, id.Subject).Scan(&userID, &name, &role, &disabled)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if !create {
			return to("error=oidc_unknown")
		}
		var empty bool
		if err := s.db.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM users)`).Scan(&empty); err != nil {
			return err
		}
		if empty && !admin {
			return to("error=oidc_setup") // the first account has to be an admin
		}
	case err != nil:
		return err
	case disabled:
		return to("error=oidc_denied")
	default:
		if err := s.syncRole(ctx, audit.Actor{UserID: userID, Username: name, IP: clientIPFrom(r)}, role, admin); err != nil {
			return err
		}
	}
	t := ticket{Subject: id.Subject, Username: truncate(id.Username, 64), Create: create, Admin: admin, Expires: s.now().Add(ticketLifetime).Unix()}
	if err := s.setSealed(w, ticketCookie, t, ticketLifetime, http.SameSiteStrictMode); err != nil {
		return err
	}
	return to("oidc=1")
}

// syncRole follows the provider's groups if admin groups are configured. The
// last admin keeps the role, or nobody could manage the instance any more.
func (s *Server) syncRole(ctx context.Context, who audit.Actor, role string, admin bool) error {
	want := "user"
	if admin {
		want = "admin"
	}
	if len(s.cfg.OIDC.AdminGroups) == 0 || want == role {
		return nil
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if !admin {
			admins, _, err := otherAdmins(ctx, tx, who.UserID)
			if err != nil {
				return err
			}
			if admins == 0 {
				slog.Warn("oidc: the last admin is no longer in an admin group and keeps the role")
				return nil
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET role=$2 WHERE id=$1`, who.UserID, want); err != nil {
			return err
		}
		audit.Log(ctx, tx, who, "user.updated", who.Username+": "+want+" (OIDC)")
		return nil
	})
}

func (s *Server) oidcLinked(ctx context.Context, r *http.Request, userID, subject string) string {
	var name string
	err := s.db.QueryRow(ctx, `UPDATE users SET oidc_issuer=$2, oidc_subject=$3 WHERE id=$1 AND NOT disabled RETURNING username`, userID, s.cfg.OIDC.Issuer, subject).Scan(&name)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return "error=oidc_taken"
	}
	if err != nil {
		slog.Error("oidc link failed", "err", err)
		return "error=oidc"
	}
	audit.Log(ctx, s.db, audit.Actor{UserID: userID, Username: name, IP: clientIPFrom(r)}, "account.oidc_linked", "")
	return "oidc=linked"
}

// GET /api/auth/oidc/ticket – what the sign-in page should ask for next.
func (s *Server) oidcTicket(w http.ResponseWriter, r *http.Request) error {
	t, ok := s.ticket(r)
	if !ok {
		return errAuth("oidc_expired", "please sign in again")
	}
	username := suggestUsername(t.Username)
	err := s.db.QueryRow(r.Context(), `SELECT username FROM users WHERE oidc_issuer=$1 AND oidc_subject=$2`, s.cfg.OIDC.Issuer, t.Subject).Scan(&username)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	writeJSON(w, 200, map[string]any{"known": err == nil, "username": username})
	return nil
}

// POST /api/auth/oidc/unlock – the vault password after the provider's sign-in.
func (s *Server) oidcUnlock(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	t, ok := s.ticket(r)
	if !ok {
		return errAuth("oidc_expired", "please sign in again")
	}
	ctx, ip := r.Context(), clientIPFrom(r)
	if !s.loginLimiter.Allow(auth.NetKey(ip)) || !s.userLimiter.Allow("oidc|"+t.Subject) {
		return errRate
	}
	var name string
	if err := s.db.QueryRow(ctx, `SELECT username FROM users WHERE oidc_issuer=$1 AND oidc_subject=$2`, s.cfg.OIDC.Issuer, t.Subject).Scan(&name); err != nil {
		return err
	}
	a, err := s.checkPassword(ctx, name, in.Password)
	who := audit.Actor{UserID: a.id, Username: a.username, IP: ip}
	if err != nil {
		audit.Log(ctx, s.db, who, "auth.login_failed", "OIDC")
		return err
	}
	if err := s.createSession(ctx, s.db, w, r, a.id, a.dek, viaOIDC, in.Remember); err != nil {
		return err
	}
	if err := s.setSealed(w, ticketCookie, nil, 0, http.SameSiteStrictMode); err != nil {
		return err
	}
	s.loggedIn(ctx, who)
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// POST /api/me/oidc/link – returns the provider's address; coming back links
// the identity to this account.
func (s *Server) oidcLink(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if s.oidc == nil {
		return errNoOIDC
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	to, err := s.oidcBegin(w, r, principal(r).UserID)
	if err != nil {
		slog.Error("oidc start failed", "err", err)
		return &apiError{Status: http.StatusBadGateway, Code: "oidc", Message: "the identity provider is not reachable"}
	}
	writeJSON(w, 200, map[string]string{"url": to})
	return nil
}

// POST /api/me/oidc/unlink
func (s *Server) oidcUnlink(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE users SET oidc_issuer=NULL, oidc_subject=NULL WHERE id=$1`, principal(r).UserID); err != nil {
		return err
	}
	audit.Log(r.Context(), s.db, actor(r), "account.oidc_unlinked", "")
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// suggestUsername turns the provider's name into an allowed one.
func suggestUsername(s string) string {
	return strings.Map(func(c rune) rune {
		if validUsername("aa"+string(c)) != nil {
			return -1
		}
		return c
	}, s)
}
