package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"coverstack/internal/audit"
	"coverstack/internal/planner"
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
	})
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
