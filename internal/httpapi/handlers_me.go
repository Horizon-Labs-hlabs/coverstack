package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/audit"
	"coverstack/internal/auth"
	"coverstack/internal/qr"
	"coverstack/internal/vault"
)

// reauth confirms the password of the signed-in user before sensitive actions:
// a stolen session alone must not change credentials or export everything.
func (s *Server) reauth(r *http.Request, password string) error {
	p := principal(r)
	if !s.userLimiter.Allow("reauth|" + p.UserID) {
		return errRate
	}
	a, err := s.checkPassword(r.Context(), p.Username, password)
	if err != nil {
		return err
	}
	if a.id != p.UserID {
		return errLogin
	}
	return nil
}

// POST /api/me/password
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	p, ctx := principal(r), r.Context()
	if err := s.reauth(r, in.Current); err != nil {
		return err
	}
	if err := auth.CheckPasswordPolicy(in.New, p.Username); err != nil {
		return errBad("weak_password", err.Error())
	}
	pw, err := s.sealPassword(ctx, p.UserID, in.New, p.dek)
	if err != nil {
		return err
	}
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.storePassword(ctx, tx, p.UserID, pw); err != nil {
			return err
		}
		return s.freshSession(ctx, tx, w, r, "account.password_changed")
	}); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// freshSession ends all sessions of the user and issues a new one for this browser.
func (s *Server) freshSession(ctx context.Context, tx pgx.Tx, w http.ResponseWriter, r *http.Request, action string) error {
	p := principal(r)
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, p.UserID); err != nil {
		return err
	}
	audit.Log(ctx, tx, actor(r), action, "")
	st := signedIn
	if p.OIDC {
		st = viaOIDC
	}
	return s.createSession(ctx, tx, w, r, p.UserID, p.dek, st, p.Remember)
}

// POST /api/me/recovery-key – replaces the recovery key; the old one stops working.
func (s *Server) rotateRecoveryKey(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	p := principal(r)
	recovery := vault.NewRecoveryKey()
	sealed, err := s.sealRecovery(p.UserID, recovery, p.dek)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE users SET dek_recovery=$2 WHERE id=$1`, p.UserID, sealed); err != nil {
		return err
	}
	audit.Log(r.Context(), s.db, actor(r), "account.recovery_rotated", "")
	writeJSON(w, 200, map[string]string{"recovery_key": recovery})
	return nil
}

// POST /api/me/totp/setup – new secret, not active until confirmed with a code.
func (s *Server) totpSetup(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	if p.TOTPEnabled {
		return errConflict("totp_active", "two-factor authentication is already active")
	}
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		return err
	}
	sealed, err := vault.Seal(s.keys.ServerKey("totp"), []byte(secret), "totp:"+p.UserID)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE users SET totp_secret=$2, totp_last_counter=0 WHERE id=$1 AND NOT totp_enabled`, p.UserID, sealed); err != nil {
		return err
	}
	uri := auth.TOTPURI(secret, "Coverstack", p.Username)
	code, err := qr.Encode(uri)
	if err != nil {
		return err
	}
	rows := make([]string, len(code))
	for i, row := range code {
		b := make([]byte, len(row))
		for j, dark := range row {
			b[j] = '0'
			if dark {
				b[j] = '1'
			}
		}
		rows[i] = string(b)
	}
	writeJSON(w, 200, map[string]any{"secret": secret, "uri": uri, "qr": rows})
	return nil
}

// POST /api/me/totp/enable
func (s *Server) totpEnable(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	p, ctx := principal(r), r.Context()
	if p.TOTPEnabled {
		return errConflict("totp_active", "two-factor authentication is already active")
	}
	if err := s.spendCode(ctx, p.UserID, in.Code); err != nil {
		return err
	}
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET totp_enabled=true WHERE id=$1 AND totp_secret IS NOT NULL`, p.UserID); err != nil {
			return err
		}
		return s.freshSession(ctx, tx, w, r, "account.totp_enabled")
	}); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// POST /api/me/totp/disable – e.g. to move to a new phone.
func (s *Server) totpDisable(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	p, ctx := principal(r), r.Context()
	if err := s.spendCode(ctx, p.UserID, in.Code); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE users SET totp_enabled=false, totp_secret=NULL WHERE id=$1`, p.UserID); err != nil {
		return err
	}
	audit.Log(ctx, s.db, actor(r), "account.totp_disabled", "")
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

type sessionRow struct {
	IP        string    `json:"ip"`
	UserAgent string    `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen_at"`
	Current   bool      `json:"current"`
	Remember  bool      `json:"remember"`
	Expires   time.Time `json:"expires_at"`
}

func list[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if out == nil {
		out = []T{}
	}
	return out, err
}

// GET /api/me/sessions
func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	out, err := list[sessionRow](r.Context(), s.db, `SELECT ip, user_agent, created_at, last_seen_at, id_hash=$2, remember, expires_at FROM sessions
		WHERE user_id=$1 AND NOT mfa_pending AND expires_at > now() AND (remember OR last_seen_at > now() - make_interval(secs => $3)) ORDER BY last_seen_at DESC`,
		p.UserID, p.SessionHash, s.cfg.SessionIdle.Seconds())
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

// POST /api/me/sessions/revoke – sign out everywhere else.
func (s *Server) revokeSessions(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	if _, err := s.db.Exec(r.Context(), `DELETE FROM sessions WHERE user_id=$1 AND id_hash<>$2`, p.UserID, p.SessionHash); err != nil {
		return err
	}
	audit.Log(r.Context(), s.db, actor(r), "account.sessions_revoked", "")
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

type auditRow struct {
	At     time.Time `json:"at"`
	IP     string    `json:"ip"`
	Action string    `json:"action"`
	Detail string    `json:"detail"`
}

// GET /api/me/activity – the last security events of the own account.
func (s *Server) activity(w http.ResponseWriter, r *http.Request) error {
	out, err := list[auditRow](r.Context(), s.db, `SELECT at, ip, action, detail FROM audit_log WHERE user_id=$1 ORDER BY id DESC LIMIT 50`, principal(r).UserID)
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

// POST /api/me/delete – deletes the account with everything in it.
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	p, ctx := principal(r), r.Context()
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		admins, others, err := otherAdmins(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if admins == 0 && others > 0 {
			return errConflict("last_admin", "this is the last active admin")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, p.UserID); err != nil {
			return err
		}
		audit.Log(ctx, tx, actor(r), "account.deleted", "self")
		return nil
	}); err != nil {
		return err
	}
	s.setCookie(w, "", -1)
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return s.PrepareSetup(ctx) // the last user left: allow a fresh start
}
