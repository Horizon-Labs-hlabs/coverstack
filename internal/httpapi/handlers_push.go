package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
	_ "time/tzdata" // the image may come without time zones

	"github.com/jackc/pgx/v5"

	"coverstack/internal/push"
	"coverstack/internal/vault"
)

const (
	reminderHour  = 9 // in the time zone of the user
	maxDevices    = 20
	reminderRetry = 15 * time.Minute
)

// notice is the text of a notification. It says nothing about the user: it
// shows up on lock screens, and the server could not read any balance anyway.
type notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

var notices = map[string]map[string]notice{
	"reminder": {
		"de": {"Zeit für deine Kontostände", "Trag die aktuellen Stände ein, dann stimmt dein Überblick.", "/accounts?update=1"},
		"en": {"Time for your account balances", "Enter the current balances to keep your overview right.", "/accounts?update=1"},
	},
	"test": {
		"de": {"Mitteilungen sind an", "So meldet sich Coverstack auf diesem Gerät.", "/profile"},
		"en": {"Notifications are on", "This is how Coverstack gets in touch on this device.", "/profile"},
	},
}

var errNoPush = &apiError{Status: http.StatusNotFound, Code: "push_off", Message: "notifications are switched off on this server"}

func deviceID(endpoint string) []byte {
	h := sha256.Sum256([]byte(endpoint))
	return h[:]
}

// GET /api/me/reminder
func (s *Server) getReminder(w http.ResponseWriter, r *http.Request) error {
	out := map[string]any{"available": s.push != nil, "key": "", "day": 0, "devices": []string{}}
	if s.push == nil {
		writeJSON(w, 200, out)
		return nil
	}
	p, ctx := principal(r), r.Context()
	var day int
	if err := s.db.QueryRow(ctx, `SELECT day FROM reminders WHERE user_id=$1`, p.UserID).Scan(&day); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	rows, err := s.db.Query(ctx, `SELECT id FROM push_devices WHERE user_id=$1 ORDER BY created_at`, p.UserID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		return err
	}
	devices := make([]string, len(ids)) // hashes: a browser recognises its own address
	for i, id := range ids {
		devices[i] = hex.EncodeToString(id)
	}
	out["key"], out["day"], out["devices"] = s.push.PublicKey(), day, devices
	writeJSON(w, 200, out)
	return nil
}

// PUT /api/me/reminder – day 0 switches the reminder off.
func (s *Server) putReminder(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Day int    `json:"day"`
		TZ  string `json:"tz"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if s.push == nil {
		return errNoPush
	}
	p, ctx := principal(r), r.Context()
	if in.Day == 0 {
		if _, err := s.db.Exec(ctx, `DELETE FROM reminders WHERE user_id=$1`, p.UserID); err != nil {
			return err
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return nil
	}
	loc, err := time.LoadLocation(in.TZ)
	if err != nil || in.TZ == "" || in.TZ == "Local" || len(in.TZ) > 64 || in.Day < 1 || in.Day > 31 {
		return errBad("invalid_value", "invalid day or time zone")
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO reminders(user_id, day, tz, next_at) VALUES ($1,$2,$3,$4)
		ON CONFLICT (user_id) DO UPDATE SET day=EXCLUDED.day, tz=EXCLUDED.tz, next_at=EXCLUDED.next_at`,
		p.UserID, in.Day, in.TZ, nextReminder(in.Day, loc, s.now())); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// nextReminder is the first reminder after a point in time. A month without
// that day is reminded on its last one.
func nextReminder(day int, loc *time.Location, after time.Time) time.Time {
	y, m, _ := after.In(loc).Date()
	for i := 0; ; i++ {
		last := time.Date(y, m+time.Month(i)+1, 0, 0, 0, 0, 0, loc).Day()
		if t := time.Date(y, m+time.Month(i), min(day, last), reminderHour, 0, 0, 0, loc); t.After(after) {
			return t
		}
	}
}

// POST /api/me/push – this browser receives notifications from now on. An
// address belongs to one user: the one who signed up last in that browser.
func (s *Server) addDevice(w http.ResponseWriter, r *http.Request) error {
	var in push.Subscription
	if err := decode(r, &in); err != nil {
		return err
	}
	if s.push == nil {
		return errNoPush
	}
	if in.Lang != "en" {
		in.Lang = "de"
	}
	if err := in.Check(); err != nil {
		return errBad("push_unsupported", err.Error())
	}
	p, ctx := principal(r), r.Context()
	doc, err := json.Marshal(in)
	if err != nil {
		return err
	}
	sealed, err := vault.Seal(s.keys.ServerKey("push"), doc, "push:"+p.UserID)
	if err != nil {
		return err
	}
	id := deviceID(in.Endpoint)
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO push_devices(id, user_id, sealed) VALUES ($1,$2,$3)
			ON CONFLICT (id) DO UPDATE SET user_id=EXCLUDED.user_id, sealed=EXCLUDED.sealed`, id, p.UserID, sealed); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM push_devices WHERE user_id=$1 AND id NOT IN
			(SELECT id FROM push_devices WHERE user_id=$1 ORDER BY id=$2 DESC, created_at DESC LIMIT $3)`, p.UserID, id, maxDevices)
		return err
	}); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// POST /api/me/push/remove
func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), `DELETE FROM push_devices WHERE id=$1 AND user_id=$2`, deviceID(in.Endpoint), principal(r).UserID); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

// POST /api/me/push/test
func (s *Server) testPush(w http.ResponseWriter, r *http.Request) error {
	if s.push == nil {
		return errNoPush
	}
	p := principal(r)
	if !s.userLimiter.Allow("push|" + p.UserID) {
		return errRate
	}
	sent, _, err := s.notify(r.Context(), p.UserID, "test")
	if err != nil {
		return err
	}
	if sent == 0 {
		return &apiError{Status: http.StatusBadGateway, Code: "push_failed", Message: "no device could be reached"}
	}
	writeJSON(w, 200, map[string]int{"sent": sent})
	return nil
}

// notify sends a notice to all devices of a user and forgets those that are
// gone. retry says that it reached nobody, but may do so later.
func (s *Server) notify(ctx context.Context, userID, kind string) (sent int, retry bool, err error) {
	rows, err := s.db.Query(ctx, `SELECT id, sealed FROM push_devices WHERE user_id=$1`, userID)
	if err != nil {
		return 0, false, err
	}
	type device struct{ ID, Sealed []byte }
	devices, err := pgx.CollectRows(rows, pgx.RowToStructByPos[device])
	if err != nil {
		return 0, false, err
	}
	for _, d := range devices {
		var sub push.Subscription
		doc, err := vault.Open(s.keys.ServerKey("push"), d.Sealed, "push:"+userID)
		if err == nil {
			err = json.Unmarshal(doc, &sub)
		}
		if err != nil {
			slog.Warn("push: unreadable device", "err", err)
			continue
		}
		text, err := json.Marshal(notices[kind][sub.Lang])
		if err != nil {
			return sent, false, err
		}
		switch err := s.push.Send(ctx, sub, "coverstack-"+kind, text); {
		case err == nil:
			sent++
		case errors.Is(err, push.ErrGone):
			if _, err := s.db.Exec(ctx, `DELETE FROM push_devices WHERE id=$1 AND user_id=$2`, d.ID, userID); err != nil {
				return sent, false, err
			}
		default:
			retry = retry || errors.Is(err, push.ErrTemporary)
			slog.Warn("push: not delivered", "err", err)
		}
	}
	return sent, retry && sent == 0, nil
}

// Reminders sends what is due, once a minute.
func (s *Server) Reminders(ctx context.Context) {
	if s.push == nil {
		return
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := s.remind(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("reminders", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) remind(ctx context.Context) error {
	type due struct {
		UserID string
		Day    int
		TZ     string
		At     time.Time
	}
	list, err := list[due](ctx, s.db, `SELECT r.user_id::text, r.day, r.tz, r.next_at FROM reminders r JOIN users u ON u.id=r.user_id
		WHERE r.next_at <= $1 AND NOT u.disabled ORDER BY r.next_at LIMIT 200`, s.now())
	if err != nil {
		return err
	}
	for _, d := range list {
		loc, err := time.LoadLocation(d.TZ)
		if err != nil {
			loc = time.UTC
		}
		// Moved on before sending: a crash may lose a reminder, but never repeats it.
		next := nextReminder(d.Day, loc, s.now())
		tag, err := s.db.Exec(ctx, `UPDATE reminders SET next_at=$3 WHERE user_id=$1 AND next_at=$2`, d.UserID, d.At, next)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue // changed in the meantime
		}
		_, retry, err := s.notify(ctx, d.UserID, "reminder")
		if err != nil {
			return err
		}
		if retry {
			if _, err := s.db.Exec(ctx, `UPDATE reminders SET next_at=$3 WHERE user_id=$1 AND next_at=$2`, d.UserID, next, s.now().Add(reminderRetry)); err != nil {
				return err
			}
		}
	}
	return nil
}
