// Command coverstack is the Coverstack server.
//
//	coverstack serve              run the web server (default)
//	coverstack migrate            apply database migrations and exit
//	coverstack healthcheck        exit 0 if the local server answers /healthz (for Docker)
//	coverstack reset-totp <user>  remove a lost second factor
//	coverstack unlink-oidc <user>  detach an account from the identity provider
//	coverstack version
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"coverstack/internal/audit"
	"coverstack/internal/config"
	"coverstack/internal/db"
	"coverstack/internal/httpapi"
	"coverstack/internal/vault"
	"coverstack/web"
)

var version = "dev"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "version":
		fmt.Println("coverstack", version)
		return
	case "healthcheck":
		os.Exit(healthcheck())
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration error:", err)
		os.Exit(2)
	}
	setupLogging(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cmd, cfg); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func setupLogging(level string) {
	var l slog.Level
	_ = l.UnmarshalText([]byte(level))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l})))
}

func run(ctx context.Context, cmd string, cfg *config.Config) error {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	switch cmd {
	case "migrate":
		return nil
	case "reset-totp":
		return resetTOTP(ctx, pool)
	case "unlink-oidc":
		return unlinkOIDC(ctx, pool)
	case "serve":
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	keys, err := vault.NewKeyring(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	if !cfg.CookieSecure && cfg.BaseURL != nil && cfg.BaseURL.Scheme == "https" {
		slog.Warn("CS_COOKIE_SECURE=false although CS_BASE_URL is https – set it to true")
	}
	if !cfg.RequireMFA {
		slog.Warn("CS_REQUIRE_MFA=false – accounts may work without a second factor")
	}
	srv := httpapi.New(cfg, pool, keys, web.Dist(), version)
	if err := srv.PrepareSetup(ctx); err != nil {
		return err
	}
	go srv.Cleanup(ctx)
	go srv.Reminders(ctx)

	hs := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("coverstack listening", "addr", cfg.ListenAddr, "version", version, "tls", cfg.TLSCertFile != "")
		if cfg.TLSCertFile != "" {
			errc <- hs.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
		} else {
			errc <- hs.ListenAndServe()
		}
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return hs.Shutdown(shutdown)
}

func healthcheck() int {
	addr := os.Getenv("CS_LISTEN")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	scheme := "http"
	c := &http.Client{Timeout: 3 * time.Second}
	if os.Getenv("CS_TLS_CERT_FILE") != "" {
		scheme = "https"
		c.Transport = insecureLocal()
	}
	resp, err := c.Get(scheme + "://" + addr + "/healthz") //nolint:gosec,noctx // G704: loopback self-check; client has a 3s timeout
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		return 1
	}
	return 0
}

// resetTOTP removes a lost second factor and ends all sessions. It does not
// open the vault: the user still needs the password (or the recovery key).
func resetTOTP(ctx context.Context, pool *pgxpool.Pool) error {
	if len(os.Args) != 3 {
		return errors.New("usage: coverstack reset-totp <username>")
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var id, name string
		err := tx.QueryRow(ctx, `UPDATE users SET totp_enabled=false, totp_secret=NULL, failed_codes=0, locked_until=NULL
			WHERE lower(username)=lower($1) RETURNING id::text, username`, os.Args[2]).Scan(&id, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no user %q", os.Args[2])
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, id); err != nil {
			return err
		}
		audit.Log(ctx, tx, audit.Actor{UserID: id, Username: name}, "account.totp_disabled", "CLI")
		fmt.Fprintln(os.Stderr, "second factor of", name, "removed; all sessions ended")
		return nil
	})
}

// unlinkOIDC lets somebody back in with username and password after the
// identity provider is gone. With CS_REQUIRE_MFA they then have to set up a
// second factor. Like resetTOTP it does not open the vault.
func unlinkOIDC(ctx context.Context, pool *pgxpool.Pool) error {
	if len(os.Args) != 3 {
		return errors.New("usage: coverstack unlink-oidc <username>")
	}
	var id, name string
	err := pool.QueryRow(ctx, `WITH u AS (UPDATE users SET oidc_issuer=NULL, oidc_subject=NULL WHERE lower(username)=lower($1) RETURNING id, username),
		s AS (DELETE FROM sessions USING u WHERE user_id=u.id)
		SELECT id::text, username FROM u`, os.Args[2]).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no user %q", os.Args[2])
	}
	if err != nil {
		return err
	}
	audit.Log(ctx, pool, audit.Actor{UserID: id, Username: name}, "account.oidc_unlinked", "CLI")
	fmt.Fprintln(os.Stderr, name, "detached from the identity provider; all sessions ended")
	return nil
}

func insecureLocal() http.RoundTripper {
	// Only used for the container-internal healthcheck against 127.0.0.1.
	return &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec
}
