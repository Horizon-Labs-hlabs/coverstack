// Package audit writes append-only security events.
package audit

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
)

type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type Actor struct {
	UserID   string
	Username string
	IP       string
}

// Log records a security event. Never pass financial data or secrets as detail.
func Log(ctx context.Context, db Execer, a Actor, action, detail string) {
	var uid any
	if a.UserID != "" {
		uid = a.UserID
	}
	if _, err := db.Exec(ctx, `INSERT INTO audit_log(user_id, username, ip, action, detail) VALUES ($1,$2,$3,$4,$5)`,
		uid, a.Username, a.IP, action, detail); err != nil {
		slog.Error("audit log write failed", "action", action, "err", err)
	}
}
