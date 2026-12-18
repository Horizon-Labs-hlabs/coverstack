package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/audit"
	"coverstack/internal/auth"
)

type userRow struct {
	ID        string     `json:"id"`
	Username  string     `json:"username"`
	Role      string     `json:"role"`
	Disabled  bool       `json:"disabled"`
	TOTP      bool       `json:"totp_enabled"`
	LastLogin *time.Time `json:"last_login_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// GET /api/users
func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) error {
	out, err := list[userRow](r.Context(), s.db, `SELECT id::text, username, role, disabled, totp_enabled, last_login_at, created_at FROM users ORDER BY lower(username)`)
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

// keepsAdmin refuses to remove the last active admin while other users exist.
// It locks the admin rows, so two admins cannot remove each other in parallel.
func keepsAdmin(ctx context.Context, tx pgx.Tx, without string) error {
	if _, err := tx.Exec(ctx, `SELECT id FROM users WHERE role='admin' ORDER BY id FOR UPDATE`); err != nil {
		return err
	}
	var admins, others int
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE role='admin' AND NOT disabled), count(*) FROM users WHERE id<>$1`, without).Scan(&admins, &others); err != nil {
		return err
	}
	if admins == 0 && others > 0 {
		return errConflict("last_admin", "this is the last active admin")
	}
	return nil
}

// PATCH /api/users/{id} – role and lock. There is deliberately no password
// reset: an admin could otherwise take over an account, and it would not open
// the vault anyway.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Role     string `json:"role"`
		Disabled bool   `json:"disabled"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	id, ctx := r.PathValue("id"), r.Context()
	if id == principal(r).UserID {
		return errBad("own_account", "you cannot change your own role or lock yourself")
	}
	if in.Role != "admin" && in.Role != "user" {
		return errBad("invalid_value", "unknown role")
	}
	var name string
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `UPDATE users SET role=$2, disabled=$3 WHERE id=$1 RETURNING username`, id, in.Role, in.Disabled).Scan(&name); err != nil {
			return err
		}
		if in.Disabled {
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, id); err != nil {
				return err
			}
		}
		detail := name + ": " + in.Role
		if in.Disabled {
			detail += ", disabled"
		}
		audit.Log(ctx, tx, actor(r), "user.updated", detail)
		return nil
	}); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// DELETE /api/users/{id}
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) error {
	id, ctx := r.PathValue("id"), r.Context()
	if id == principal(r).UserID {
		return errBad("own_account", "delete your own account in your profile")
	}
	var name string
	if err := s.db.QueryRow(ctx, `DELETE FROM users WHERE id=$1 RETURNING username`, id).Scan(&name); err != nil {
		return err
	}
	audit.Log(ctx, s.db, actor(r), "user.deleted", name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type inviteRow struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	CreatedBy string    `json:"created_by"`
	ExpiresAt time.Time `json:"expires_at"`
}

// GET /api/invites
func (s *Server) listInvites(w http.ResponseWriter, r *http.Request) error {
	out, err := list[inviteRow](r.Context(), s.db, `SELECT i.id::text, i.role, u.username, i.expires_at FROM invites i JOIN users u ON u.id=i.created_by WHERE i.expires_at > now() ORDER BY i.id DESC`)
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

// POST /api/invites – returns a one-time token, valid for 72 hours.
func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Role string `json:"role"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Role != "admin" && in.Role != "user" {
		return errBad("invalid_value", "unknown role")
	}
	token := auth.RandomToken()
	if _, err := s.db.Exec(r.Context(), `INSERT INTO invites(token_hash, role, created_by, expires_at) VALUES ($1,$2,$3, now() + interval '72 hours')`,
		auth.HashToken(token), in.Role, principal(r).UserID); err != nil {
		return err
	}
	audit.Log(r.Context(), s.db, actor(r), "invite.created", in.Role)
	writeJSON(w, 201, map[string]string{"token": token})
	return nil
}

// DELETE /api/invites/{id}
func (s *Server) deleteInvite(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.db.Exec(r.Context(), `DELETE FROM invites WHERE id=$1`, r.PathValue("id"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound()
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
