package httpapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/audit"
	"coverstack/internal/planner"
	"coverstack/internal/vault"
)

type finances struct {
	Contracts []planner.Contract `json:"contracts"`
	Plans     []planner.Plan     `json:"plans"`
	Accounts  []planner.Account  `json:"accounts"`
	Shared    []planner.Shared   `json:"shared"`
}

func (f *finances) ledger(p *Principal) *planner.Ledger {
	return &planner.Ledger{User: p.UserID, Contracts: f.Contracts, Plans: f.Plans, Shared: f.Shared}
}

// finances loads everything that counts for the user: the own areas and the
// shared spaces they have joined. Areas others merely let them read stay out.
func (s *Server) finances(ctx context.Context, p *Principal) (f finances, err error) {
	err = s.view(ctx, func(q querier) error {
		own, err := s.spaces(ctx, q, p, noLock, `s.owner_id = $1 AND s.area <> 'shared'`)
		if err != nil {
			return err
		}
		if f.Contracts, err = load[planner.Contract](ctx, q, "contract", own...); err != nil {
			return err
		}
		if f.Plans, err = load[planner.Plan](ctx, q, "plan", own...); err != nil {
			return err
		}
		if f.Accounts, err = load[planner.Account](ctx, q, "account", own...); err != nil {
			return err
		}
		shared, err := s.spaces(ctx, q, p, noLock, `s.area = 'shared' AND m.accepted`)
		if err != nil || len(shared) == 0 {
			return err
		}
		people, err := members(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		for _, sp := range shared {
			x, err := loadShared(ctx, q, sp, people[sp.ID])
			if err != nil {
				return err
			}
			f.Shared = append(f.Shared, x)
		}
		return nil
	})
	return f, err
}

// GET /api/forecast?from=2027-01&months=12
func (s *Server) forecast(w http.ResponseWriter, r *http.Request) error {
	n := 12
	if v := r.URL.Query().Get("months"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil || n < 1 || n > 36 {
			return errBad("invalid_value", "months must be 1–36")
		}
	}
	from := planner.Today(s.now())
	if v := r.URL.Query().Get("from"); v != "" {
		if err := from.UnmarshalJSON([]byte(strconv.Quote(v + "-01"))); err != nil {
			return errBad("invalid_value", "from must be YYYY-MM")
		}
	}
	p := principal(r)
	f, err := s.finances(r.Context(), p)
	if err != nil {
		return err
	}
	writeJSON(w, 200, planner.Forecast(f.ledger(p), f.Accounts, from, n))
	return nil
}

// GET /api/overview – everything the start page shows.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	f, err := s.finances(r.Context(), p)
	if err != nil {
		return err
	}
	l := f.ledger(p)
	today := planner.Today(s.now())
	counts := map[string]int{}
	for _, c := range f.Contracts {
		if c.EndDate.IsZero() || !c.EndDate.Before(today) {
			counts[c.Kind]++
		}
	}
	var assets, debts int64
	for _, a := range f.Accounts {
		if a.BalanceCents < 0 {
			debts -= a.BalanceCents
		} else {
			assets += a.BalanceCents
		}
	}
	writeJSON(w, 200, map[string]any{
		"today":     today,
		"months":    planner.Forecast(l, f.Accounts, today, 12),
		"upcoming":  l.Bookings(today, today.AddDays(30)),
		"deadlines": l.Deadlines(today, 120),
		"counts":    counts,
		"accounts":  len(f.Accounts),
		"plans":     len(f.Plans),
		"shared":    len(f.Shared),
		"assets":    assets,
		"debts":     debts,
		"estimate":  planner.EstimateToday(l, f.Accounts, today),
	})
	return nil
}

// POST /api/contacts – enters one contact in several contracts and removes it
// from others. Contacts are part of the contracts, so whoever may read a
// contract also sees whom to call.
func (s *Server) assignContact(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Contact planner.Contact `json:"contact"`
		Set     []string        `json:"set"`
		Clear   []string        `json:"clear"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.Contact.Validate(); err != nil {
		return err
	}
	to := map[string]planner.Contact{}
	for _, id := range in.Clear {
		to[id] = planner.Contact{}
	}
	for _, id := range in.Set {
		to[id] = in.Contact
	}
	if len(to) == 0 || len(to) > maxRecords {
		return errBad("invalid_value", "no or too many contracts")
	}
	ctx, p := r.Context(), principal(r)
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		for _, id := range slices.Sorted(maps.Keys(to)) { // always the same order: no deadlocks
			sp, id2, err := s.recordSpace(ctx, tx, p, "contract", id, forWrite)
			if err != nil {
				return err
			}
			rec := sealedRecord{ID: id2, Kind: "contract"}
			if err := tx.QueryRow(ctx, `SELECT sealed FROM records WHERE id=$1`, id2).Scan(&rec.Sealed); err != nil {
				return err
			}
			v, err := sp.open(rec)
			if err != nil {
				return err
			}
			c, ok := v.(*planner.Contract)
			if !ok {
				return errCorrupt
			}
			c.Contact = to[id]
			doc, err := json.Marshal(c)
			if err != nil {
				return err
			}
			sealed, err := vault.SealJSON(sp.key, doc, sp.record("contract", id2))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE records SET sealed=$2, updated_at=now() WHERE id=$1`, id2, sealed); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// POST /api/export – all own records as readable JSON (data portability).
func (s *Server) export(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	f, err := s.finances(r.Context(), principal(r))
	if err != nil {
		return err
	}
	audit.Log(r.Context(), s.db, actor(r), "account.exported", "")
	w.Header().Set("Content-Disposition", `attachment; filename="coverstack-export.json"`)
	writeJSON(w, 200, map[string]any{"format": "coverstack/1", "exported_at": s.now().UTC(), "data": f})
	return nil
}
