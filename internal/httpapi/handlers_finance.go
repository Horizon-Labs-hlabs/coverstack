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
}

func (s *Server) finances(ctx context.Context, p *Principal) (f finances, err error) {
	if f.Contracts, err = load[planner.Contract](ctx, s, p, "contract"); err != nil {
		return f, err
	}
	if f.Plans, err = load[planner.Plan](ctx, s, p, "plan"); err != nil {
		return f, err
	}
	f.Accounts, err = load[planner.Account](ctx, s, p, "account")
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
	f, err := s.finances(r.Context(), principal(r))
	if err != nil {
		return err
	}
	writeJSON(w, 200, planner.Forecast(f.Contracts, f.Plans, f.Accounts, from, n))
	return nil
}

// GET /api/overview – everything the start page shows.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) error {
	f, err := s.finances(r.Context(), principal(r))
	if err != nil {
		return err
	}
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
		"months":    planner.Forecast(f.Contracts, f.Plans, f.Accounts, today, 12),
		"upcoming":  planner.Bookings(f.Contracts, f.Plans, today, today.AddDays(30)),
		"deadlines": planner.Deadlines(f.Contracts, today, 120),
		"counts":    counts,
		"accounts":  len(f.Accounts),
		"plans":     len(f.Plans),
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
