package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/audit"
	"coverstack/internal/auth"
	"coverstack/internal/vault"
)

// GET /api/auth/config – public: what the sign-in page should show.
func (s *Server) authConfig(w http.ResponseWriter, _ *http.Request) error {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	out := map[string]any{"setup_required": s.setupToken != "" && s.now().Before(s.setupExpires), "oidc": "", "remember_days": int((s.cfg.SessionRemember + 24*time.Hour - 1) / (24 * time.Hour))}
	if s.oidc != nil {
		out["oidc"] = s.cfg.OIDC.Name
	}
	writeJSON(w, 200, out)
	return nil
}

func validUsername(u string) error {
	if len(u) < 2 || len(u) > 64 {
		return errBad("invalid_username", "username must be 2–64 characters")
	}
	for _, c := range u {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._-@", c)
		if !ok {
			return errBad("invalid_username", "username may contain letters, digits and . _ - @")
		}
	}
	return nil
}

// POST /api/auth/register – create an account with the setup token (first
// admin), an invitation, or after signing in at the identity provider. Returns the recovery key, which is shown only once.
func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
		OIDC     bool   `json:"oidc"`
		Remember bool   `json:"remember"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !s.loginLimiter.Allow(auth.NetKey(clientIPFrom(r))) {
		return errRate
	}
	if err := validUsername(in.Username); err != nil {
		return err
	}
	if err := auth.CheckPasswordPolicy(in.Password, in.Username); err != nil {
		return errBad("weak_password", err.Error())
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	role, st := "", signedIn
	var issuer, subject *string
	setup := s.setupToken != "" && s.now().Before(s.setupExpires) && subtle.ConstantTimeCompare([]byte(in.Token), []byte(s.setupToken)) == 1
	if in.OIDC {
		t, ok := s.ticket(r)
		if !ok || !t.Create {
			return errAuth("oidc_expired", "please sign in again")
		}
		var empty bool
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM users)`).Scan(&empty); err != nil {
			return err
		}
		if empty && !t.Admin {
			return errForbidden()
		}
		role, setup = "user", empty
		if t.Admin {
			role = "admin"
		}
		st, issuer, subject = viaOIDC, &s.cfg.OIDC.Issuer, &t.Subject
	} else if setup {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			s.setupToken = ""
			return errBad("invalid_token", "setup already completed")
		}
		role = "admin"
	} else {
		// Deleting the row redeems the invitation; a parallel request waits and then finds nothing.
		err := tx.QueryRow(ctx, `DELETE FROM invites WHERE token_hash=$1 AND expires_at > now() RETURNING role`, auth.HashToken(in.Token)).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			return errBad("invalid_token", "the link is invalid or has expired")
		}
		if err != nil {
			return err
		}
	}

	var id string
	if err := tx.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&id); err != nil {
		return err
	}
	dek := vault.Random(vault.KeyLen)
	pw, err := s.sealPassword(ctx, id, in.Password, dek)
	if err != nil {
		return err
	}
	recovery := vault.NewRecoveryKey()
	rec, err := s.sealRecovery(id, recovery, dek)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO users(id, username, role, pw_salt, pw_memory, pw_time, pw_threads, pw_verifier, dek_password, dek_recovery, oidc_issuer, oidc_subject)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		id, in.Username, role, pw.salt, pw.p.MemoryKiB, pw.p.Time, pw.p.Threads, pw.verifier, pw.dek, rec, issuer, subject); err != nil {
		return err
	}
	audit.Log(ctx, tx, audit.Actor{UserID: id, Username: in.Username, IP: clientIPFrom(r)}, "account.created", role)
	if err := s.createSession(ctx, tx, w, r, id, dek, st, in.Remember); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if setup {
		s.setupToken = ""
	}
	if in.OIDC {
		_ = s.setSealed(w, ticketCookie, nil, 0, http.SameSiteStrictMode)
	}
	writeJSON(w, 201, map[string]string{"recovery_key": recovery})
	return nil
}

type sealedPassword struct {
	salt, verifier, dek []byte
	p                   vault.Params
}

func (s *Server) sealPassword(ctx context.Context, userID, password string, dek []byte) (sealedPassword, error) {
	out := sealedPassword{salt: vault.Random(16), p: vault.DefaultParams}
	verifier, kek, err := s.keys.PasswordKeys(ctx, password, out.salt, out.p)
	if err != nil {
		return out, err
	}
	out.verifier = verifier
	out.dek, err = vault.Seal(kek, dek, "dek-password:"+userID)
	return out, err
}

func (s *Server) sealRecovery(userID, recovery string, dek []byte) ([]byte, error) {
	kek, err := s.keys.RecoveryKEK(recovery)
	if err != nil {
		return nil, err
	}
	return vault.Seal(kek, dek, "dek-recovery:"+userID)
}

func (s *Server) storePassword(ctx context.Context, q querier, userID string, pw sealedPassword) error {
	_, err := q.Exec(ctx, `UPDATE users SET pw_salt=$2, pw_memory=$3, pw_time=$4, pw_threads=$5, pw_verifier=$6, dek_password=$7 WHERE id=$1`,
		userID, pw.salt, pw.p.MemoryKiB, pw.p.Time, pw.p.Threads, pw.verifier, pw.dek)
	return err
}

type account struct {
	id, username   string
	totp, disabled bool
	oidc           bool
	dek            []byte
}

var errLogin = errAuth("invalid_credentials", "invalid username or password")

// checkPassword verifies a password and opens the data key. Unknown users cost
// the same argon2 run, so timing does not reveal which names exist.
func (s *Server) checkPassword(ctx context.Context, username, password string) (account, error) {
	var a account
	var verifier, wrapped []byte
	salt, p := make([]byte, 16), vault.DefaultParams
	err := s.db.QueryRow(ctx, `SELECT id::text, username, totp_enabled, disabled, oidc_subject IS NOT NULL, pw_salt, pw_memory, pw_time, pw_threads, pw_verifier, dek_password
		FROM users WHERE lower(username) = lower($1)`, username).
		Scan(&a.id, &a.username, &a.totp, &a.disabled, &a.oidc, &salt, &p.MemoryKiB, &p.Time, &p.Threads, &verifier, &wrapped)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	if len(password) > 1024 {
		return a, errLogin
	}
	got, kek, err := s.keys.PasswordKeys(ctx, password, salt, p)
	if err != nil {
		return a, err
	}
	if !vault.Equal(verifier, got) || a.disabled {
		return a, errLogin
	}
	a.dek, err = vault.Open(kek, wrapped, "dek-password:"+a.id)
	return a, err
}

// POST /api/auth/login
//
// Wrong passwords are limited per account *and* network, not per account
// alone: otherwise anybody who knows a username could lock its owner out.
func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	ctx, ip := r.Context(), clientIPFrom(r)
	net := auth.NetKey(ip)
	if !s.loginLimiter.Allow(net) || !s.userLimiter.Allow(net+"|"+strings.ToLower(truncate(in.Username, 64))) {
		return errRate
	}
	a, err := s.checkPassword(ctx, in.Username, in.Password)
	who := audit.Actor{UserID: a.id, Username: a.username, IP: ip}
	if err != nil {
		// Unknown names are not written down: people type passwords into the wrong field.
		audit.Log(ctx, s.db, who, "auth.login_failed", "")
		return err
	}
	if a.oidc && !a.totp {
		// The password alone would be a way around the identity provider.
		return errOIDCRequired
	}
	if err := s.createSession(ctx, s.db, w, r, a.id, a.dek, afterPassword(a.totp), in.Remember); err != nil {
		return err
	}
	if !a.totp {
		s.loggedIn(ctx, who)
	}
	writeJSON(w, 200, map[string]bool{"mfa_required": a.totp})
	return nil
}

var errOIDCRequired = errAuth("oidc_required", "this account signs in through the identity provider")

func afterPassword(totp bool) stage {
	if totp {
		return codePending
	}
	return signedIn
}

func (s *Server) loggedIn(ctx context.Context, who audit.Actor) {
	_, _ = s.db.Exec(ctx, `UPDATE users SET failed_codes=0, locked_until=NULL, last_login_at=now() WHERE id=$1`, who.UserID)
	audit.Log(ctx, s.db, who, "auth.login", "")
}

var errLocked = errAuth("login_locked", "too many wrong codes, please sign in again later")

// POST /api/auth/totp – second factor for a pending session.
func (s *Server) loginTOTP(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	if p == nil || !p.MFAPending {
		return errAuth("unauthenticated", "no pending login")
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.spendCode(ctx, p.UserID, in.Code); err != nil {
		audit.Log(ctx, s.db, actor(r), "auth.code_failed", "")
		if errors.Is(err, errLocked) {
			s.setCookie(w, "", -1)
		}
		return err
	}
	if err := s.createSession(ctx, s.db, w, r, p.UserID, p.dek, signedIn, p.Remember); err != nil {
		return err
	}
	s.loggedIn(ctx, actor(r))
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// spendCode checks a TOTP code. The attempt is counted before the check, in
// the statement that tests the lock, so parallel requests cannot try more
// codes than allowed. From the fifth failure on the account is locked for
// 1, 2, 4 … 64 minutes. Only someone with the right password gets here.
func (s *Server) spendCode(ctx context.Context, userID, code string) error {
	var sealed []byte
	var last int64
	var locked bool
	err := s.db.QueryRow(ctx, `UPDATE users SET failed_codes = failed_codes + 1,
			locked_until = CASE WHEN failed_codes + 1 >= 5 THEN now() + make_interval(mins => 1 << least(failed_codes + 1 - 5, 6)) ELSE locked_until END
		WHERE id=$1 AND COALESCE(locked_until <= now(), true)
		RETURNING totp_secret, totp_last_counter, failed_codes >= 5`, userID).Scan(&sealed, &last, &locked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil && sealed != nil {
		secret, oerr := vault.Open(s.keys.ServerKey("totp"), sealed, "totp:"+userID)
		if oerr != nil {
			return oerr
		}
		if counter, ok := auth.VerifyTOTP(string(secret), code, s.now(), last); ok {
			tag, uerr := s.db.Exec(ctx, `UPDATE users SET totp_last_counter=$2, failed_codes=0, locked_until=NULL WHERE id=$1 AND totp_last_counter < $2`, userID, counter)
			if uerr != nil {
				return uerr
			}
			if tag.RowsAffected() == 1 { // 0: the same code was used in parallel
				return nil
			}
		}
	}
	if err != nil || locked {
		_, _ = s.db.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1 AND mfa_pending`, userID)
		return errLocked
	}
	return errAuth("invalid_code", "invalid code")
}

// POST /api/auth/recover – set a new password with the recovery key. It
// replaces the password, not the second factor.
func (s *Server) recoverAccount(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username    string `json:"username"`
		RecoveryKey string `json:"recovery_key"`
		Password    string `json:"password"`
		Remember    bool   `json:"remember"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !s.loginLimiter.Allow(auth.NetKey(clientIPFrom(r))) {
		return errRate
	}
	if err := auth.CheckPasswordPolicy(in.Password, in.Username); err != nil {
		return errBad("weak_password", err.Error())
	}
	ctx := r.Context()
	fail := errAuth("invalid_recovery", "username or recovery key is wrong")
	kek, err := s.keys.RecoveryKEK(in.RecoveryKey)
	if err != nil {
		return fail
	}
	var id, name string
	var wrapped []byte
	var totp, linked bool
	err = s.db.QueryRow(ctx, `SELECT id::text, username, dek_recovery, totp_enabled, oidc_subject IS NOT NULL FROM users WHERE lower(username)=lower($1) AND NOT disabled`, in.Username).
		Scan(&id, &name, &wrapped, &totp, &linked)
	if errors.Is(err, pgx.ErrNoRows) {
		return fail
	}
	if err != nil {
		return err
	}
	who := audit.Actor{UserID: id, Username: name, IP: clientIPFrom(r)}
	dek, err := vault.Open(kek, wrapped, "dek-recovery:"+id)
	if err != nil {
		audit.Log(ctx, s.db, who, "auth.recovery_failed", "")
		return fail
	}
	pw, err := s.sealPassword(ctx, id, in.Password, dek)
	if err != nil {
		return err
	}
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.storePassword(ctx, tx, id, pw); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, id); err != nil {
			return err
		}
		audit.Log(ctx, tx, who, "auth.recovery_used", "")
		if linked && !totp {
			return nil // the new password is set; signing in goes through the provider
		}
		return s.createSession(ctx, tx, w, r, id, dek, afterPassword(totp), in.Remember)
	}); err != nil {
		return err
	}
	if linked && !totp {
		writeJSON(w, 200, map[string]bool{"oidc_required": true})
		return nil
	}
	if !totp {
		s.loggedIn(ctx, who)
	}
	writeJSON(w, 200, map[string]bool{"mfa_required": totp})
	return nil
}

func (s *Server) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.db, fn)
}

// POST /api/auth/logout
func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if p := principal(r); p != nil {
		if _, err := s.db.Exec(r.Context(), `DELETE FROM sessions WHERE id_hash=$1`, p.SessionHash); err != nil {
			return err
		}
		audit.Log(r.Context(), s.db, actor(r), "auth.logout", "")
	}
	s.setCookie(w, "", -1)
	// No Clear-Site-Data: private answers are never cached, and browsers hold this
	// answer back until they have searched the whole cache, which can take long.
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// GET /api/auth/me
func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	if p == nil {
		return errAuth("unauthenticated", "login required")
	}
	out := map[string]any{"mfa_pending": p.MFAPending}
	if !p.MFAPending { // between password and code the browser learns nothing else
		out["id"], out["username"], out["role"] = p.UserID, p.Username, p.Role
		out["totp_enabled"], out["must_enroll"], out["version"] = p.TOTPEnabled, p.MustEnroll, s.version
		out["idle_seconds"] = int(s.cfg.SessionIdle / time.Second)
		if p.Remember {
			out["idle_seconds"] = 0 // no limit
		}
		out["oidc_linked"], out["oidc_session"], out["oidc_name"] = p.OIDCLinked, p.OIDC, ""
		if s.oidc != nil {
			out["oidc_name"] = s.cfg.OIDC.Name
		}
	}
	writeJSON(w, 200, out)
	return nil
}
