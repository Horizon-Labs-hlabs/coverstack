package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/audit"
	"coverstack/internal/planner"
)

const (
	maxMembers      = 20
	maxSharedSpaces = 20 // per owner
)

type memberView struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Accepted bool   `json:"accepted"`
	Weight   int    `json:"weight"`
}

type spaceView struct {
	ID       string       `json:"id"`
	Area     string       `json:"area"`
	Name     string       `json:"name"` // shared spaces only
	OwnerID  string       `json:"owner_id"`
	Owner    string       `json:"owner"`
	Own      bool         `json:"own"`
	Accepted bool         `json:"accepted"`
	Members  []memberView `json:"members"` // everybody but the owner of a personal area sees an empty list
}

type memberRow struct {
	SpaceID, UserID, Username string
	Accepted                  bool
}

// members lists the members of all spaces the user takes part in.
func members(ctx context.Context, q querier, userID string) (map[string][]memberRow, error) {
	rows, err := list[memberRow](ctx, q, `SELECT m.space_id::text, u.id::text, u.username, m.accepted FROM space_members m JOIN users u ON u.id = m.user_id
		WHERE m.space_id IN (SELECT space_id FROM space_members WHERE user_id = $1) ORDER BY m.created_at, u.id`, userID)
	out := map[string][]memberRow{}
	for _, r := range rows {
		out[r.SpaceID] = append(out[r.SpaceID], r)
	}
	return out, err
}

// weights returns the split among the accepted members. The stored split counts
// only while it names all of them; otherwise everybody carries the same.
func (sp *space) weights(rows []memberRow) map[string]int {
	out, equal, total := map[string]int{}, map[string]int{}, 0
	complete := true
	for _, m := range rows {
		if m.Accepted {
			w, ok := sp.Meta.Weights[m.UserID]
			complete = complete && ok
			out[m.UserID], equal[m.UserID] = w, 1
			total += w
		}
	}
	if !complete || total == 0 {
		return equal
	}
	return out
}

// GET /api/spaces – own areas with who may read them, areas of others that are
// shared with me, and shared households.
func (s *Server) listSpaces(w http.ResponseWriter, r *http.Request) error {
	ctx, p := r.Context(), principal(r)
	out := []spaceView{}
	if err := s.view(ctx, func(q querier) error {
		all, err := s.spaces(ctx, q, p, noLock, `true`)
		if err != nil {
			return err
		}
		people, err := members(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		for _, sp := range all {
			v := spaceView{ID: sp.ID, Area: sp.Area, Name: sp.Meta.Name, OwnerID: sp.Owner, Own: sp.Owner == p.UserID, Accepted: sp.Accepted, Members: []memberView{}}
			weights := sp.weights(people[sp.ID])
			for _, m := range people[sp.ID] {
				if m.UserID == sp.Owner {
					v.Owner = m.Username
				}
				if v.Own || sp.Area == areaShared && sp.Accepted {
					v.Members = append(v.Members, memberView{m.UserID, m.Username, m.Accepted, weights[m.UserID]})
				}
			}
			out = append(out, v)
		}
		return nil
	}); err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

func spaceName(s *string) error {
	*s = strings.TrimSpace(*s)
	if *s == "" || utf8.RuneCountInString(*s) > 80 || strings.ContainsRune(*s, 0) {
		return &planner.Invalid{Field: "name", Msg: "1–80 characters"}
	}
	return nil
}

// POST /api/spaces – a new shared space, for now with its creator only.
func (s *Server) createShared(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := spaceName(&in.Name); err != nil {
		return err
	}
	ctx, p := r.Context(), principal(r)
	var id string
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		var public []byte
		var n int
		if err := tx.QueryRow(ctx, `SELECT public_key, (SELECT count(*) FROM spaces WHERE owner_id=$1 AND area='shared') FROM users WHERE id=$1 FOR UPDATE`, p.UserID).Scan(&public, &n); err != nil {
			return err
		}
		if n >= maxSharedSpaces {
			return errConflict("limit_reached", "too many shared spaces")
		}
		sp, err := s.createSpace(ctx, tx, p.UserID, public, areaShared, &spaceMeta{Name: in.Name})
		id = sp.ID
		return err
	}); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
	return nil
}

// owned opens a space for changes that only its owner may make.
func (s *Server) owned(ctx context.Context, tx pgx.Tx, p *Principal, id string) (space, error) {
	sp, err := s.space(ctx, tx, p, id, exclusive)
	if err == nil && sp.Owner != p.UserID {
		err = errForbidden()
	}
	return sp, err
}

// PATCH /api/spaces/{space} – name and split of a shared space.
func (s *Server) updateShared(w http.ResponseWriter, r *http.Request) error {
	var in spaceMeta
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := spaceName(&in.Name); err != nil {
		return err
	}
	total := 0
	for id, v := range in.Weights {
		if v < 0 || v > 1000 || len(id) > 36 || len(in.Weights) > maxMembers {
			return &planner.Invalid{Field: "weights", Msg: "out of range"}
		}
		total += v
	}
	if in.Weights != nil && total == 0 {
		return &planner.Invalid{Field: "weights", Msg: "somebody has to pay"}
	}
	ctx, p := r.Context(), principal(r)
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		sp, err := s.owned(ctx, tx, p, r.PathValue("space"))
		if err != nil {
			return err
		}
		if sp.Area != areaShared {
			return errForbidden()
		}
		sp.Meta = in
		return s.storeMeta(ctx, tx, &sp)
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// DELETE /api/spaces/{space} – a shared space with everything in it.
func (s *Server) deleteShared(w http.ResponseWriter, r *http.Request) error {
	ctx, p := r.Context(), principal(r)
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		sp, err := s.owned(ctx, tx, p, r.PathValue("space"))
		if err != nil {
			return err
		}
		if sp.Area != areaShared {
			return errForbidden()
		}
		if _, err := tx.Exec(ctx, `DELETE FROM spaces WHERE id=$1`, sp.ID); err != nil {
			return err
		}
		audit.Log(ctx, tx, actor(r), "share.deleted", "")
		return nil
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// POST /api/shares – gives another user read access to own areas, or invites
// them into a shared space. Needs the password: a stolen session alone must
// not open a lasting way in.
func (s *Server) share(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username string   `json:"username"`
		Spaces   []string `json:"spaces"`
		Password string   `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if len(in.Spaces) == 0 || len(in.Spaces) > maxSharedSpaces {
		return errBad("invalid_value", "choose at least one area")
	}
	if err := s.reauth(r, in.Password); err != nil {
		return err
	}
	ctx, p := r.Context(), principal(r)
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		var id, name string
		var public []byte
		err := tx.QueryRow(ctx, `SELECT id::text, username, public_key FROM users WHERE lower(username)=lower($1) AND NOT disabled`, in.Username).Scan(&id, &name, &public)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && public == nil {
			return errBad("unknown_user", "there is no such user, or they have not signed in yet")
		}
		if err != nil {
			return err
		}
		if id == p.UserID {
			return errBad("own_account", "that is you")
		}
		slices.Sort(in.Spaces) // same lock order for everybody
		for _, spaceID := range slices.Compact(in.Spaces) {
			sp, err := s.owned(ctx, tx, p, spaceID)
			if err != nil {
				return err
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM space_members WHERE space_id=$1`, sp.ID).Scan(&n); err != nil {
				return err
			}
			if n >= maxMembers {
				return errConflict("limit_reached", "too many members")
			}
			// Shared costs count in the member's own plan, so they have to agree.
			if err := s.addMember(ctx, tx, &sp, id, public, sp.Area != areaShared); err != nil {
				return err
			}
			audit.Log(ctx, tx, actor(r), "share.granted", sp.Area+": "+name)
		}
		return nil
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// POST /api/spaces/{space}/accept
func (s *Server) acceptShared(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.db.Exec(r.Context(), `UPDATE space_members SET accepted=true WHERE space_id=$1 AND user_id=$2 AND NOT accepted`, r.PathValue("space"), principal(r).UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound()
	}
	audit.Log(r.Context(), s.db, actor(r), "share.accepted", "")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// DELETE /api/spaces/{space}/members/{user} – the owner withdraws access, or a
// member leaves. The space gets a new key.
func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) error {
	ctx, p, target := r.Context(), principal(r), r.PathValue("user")
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		found, err := s.spaces(ctx, tx, p, exclusive, `s.id = $2`, r.PathValue("space"))
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errNotFound()
		}
		sp := found[0]
		if target != p.UserID && sp.Owner != p.UserID {
			return errForbidden()
		}
		var name string
		err = tx.QueryRow(ctx, `DELETE FROM space_members m USING users u WHERE m.space_id=$1 AND m.user_id=$2 AND u.id=m.user_id AND m.user_id<>$3 RETURNING u.username`,
			sp.ID, target, sp.Owner).Scan(&name) // the owner stays
		if err != nil {
			return err
		}
		audit.Log(ctx, tx, actor(r), "share.revoked", sp.Area+": "+name)
		return s.rotate(ctx, tx, &sp)
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// loadShared reads a shared space for the planner.
func loadShared(ctx context.Context, q querier, sp space, rows []memberRow) (out planner.Shared, err error) {
	out = planner.Shared{ID: sp.ID, Name: sp.Meta.Name, Weights: sp.weights(rows)}
	if out.Contracts, err = load[planner.Contract](ctx, q, "contract", sp); err != nil {
		return out, err
	}
	if out.Plans, err = load[planner.Plan](ctx, q, "plan", sp); err != nil {
		return out, err
	}
	if out.Budgets, err = load[planner.Budget](ctx, q, "budget", sp); err != nil {
		return out, err
	}
	out.Spendings, err = load[planner.Spending](ctx, q, "spending", sp)
	return out, err
}

// GET /api/spaces/{space}/month?month=2027-01 – costs, budgets and who owes whom.
func (s *Server) sharedMonth(w http.ResponseWriter, r *http.Request) error {
	month := planner.Today(s.now())
	if v := r.URL.Query().Get("month"); v != "" {
		if err := month.UnmarshalJSON([]byte(strconv.Quote(v + "-01"))); err != nil {
			return errBad("invalid_value", "month must be YYYY-MM")
		}
	}
	ctx, p := r.Context(), principal(r)
	var out planner.SharedMonth
	if err := s.view(ctx, func(q querier) error {
		sp, err := s.space(ctx, q, p, r.PathValue("space"), noLock)
		if err != nil {
			return err
		}
		if sp.Area != areaShared {
			return errNotFound()
		}
		people, err := members(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		shared, err := loadShared(ctx, q, sp, people[sp.ID])
		out = shared.Month(month)
		return err
	}); err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}
