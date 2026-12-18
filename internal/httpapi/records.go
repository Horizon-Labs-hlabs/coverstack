package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/planner"
	"coverstack/internal/vault"
)

// record is implemented by the pointers to the planner types.
type record[T any] interface {
	*T
	Validate() error
}

// Per space and kind; the forecast works in memory.
const (
	maxRecords   = 2000
	maxSpendings = 10000
)

// setID writes the row ID into the document; the ID column is authoritative.
func setID(v any, id string) {
	switch x := v.(type) {
	case *planner.Contract:
		x.ID = id
	case *planner.Plan:
		x.ID = id
	case *planner.Account:
		x.ID = id
	case *planner.Budget:
		x.ID = id
	case *planner.Spending:
		x.ID = id
	}
}

func nameOf(v any) string {
	switch x := v.(type) {
	case *planner.Contract:
		return x.Name
	case *planner.Plan:
		return x.Name
	case *planner.Account:
		return x.Name
	case *planner.Budget:
		return x.Name
	case *planner.Spending:
		return x.Date.String() + x.Title
	}
	return ""
}

// payer points to the member who pays, nil for kinds without one.
func payer(v any) *string {
	switch x := v.(type) {
	case *planner.Contract:
		return &x.PaidBy
	case *planner.Plan:
		return &x.PaidBy
	case *planner.Spending:
		return &x.PaidBy
	}
	return nil
}

// load decrypts all records of one kind in the given spaces, sorted by name.
func load[T any](ctx context.Context, q querier, kind string, spaces ...space) ([]T, error) {
	out := []T{}
	for _, sp := range spaces {
		rows, err := list[sealedRecord](ctx, q, `SELECT id::text, kind, sealed FROM records WHERE space_id=$1 AND kind=$2`, sp.ID, kind)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			plain, err := vault.Open(sp.key, r.Sealed, sp.record(kind, r.ID))
			if err != nil {
				return nil, err
			}
			var v T
			if json.Unmarshal(plain, &v) != nil {
				return nil, errCorrupt
			}
			setID(&v, r.ID)
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b T) int {
		return cmp.Compare(strings.ToLower(nameOf(&a)), strings.ToLower(nameOf(&b)))
	})
	return out, nil
}

// errCorrupt hides JSON errors: they would quote decrypted content in the log.
var errCorrupt = &apiError{Status: http.StatusInternalServerError, Code: "internal", Message: "stored record is not readable"}

// checkPayer allows a payer only in shared spaces and only from among the members.
func checkPayer(ctx context.Context, q querier, sp *space, v any) error {
	who := payer(v)
	if who == nil || *who == "" {
		return nil
	}
	if sp.Area != areaShared {
		*who = ""
		return nil
	}
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT FROM space_members WHERE space_id=$1 AND user_id::text=$2 AND accepted)`, sp.ID, *who).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return &planner.Invalid{Field: "paid_by", Msg: "not a member"}
	}
	return nil
}

// crud registers the routes for one kind of record. Without a space in the
// path they work on the user's own areas; personal says whether there are any
// for this kind.
func crud[T any, P record[T]](s *Server, h func(string, access, handlerFunc), path, kind string, personal bool) {
	get := func(w http.ResponseWriter, r *http.Request) error {
		ctx, p := r.Context(), principal(r)
		var out []T
		err := s.view(ctx, func(q querier) (err error) {
			var from []space
			if id := r.PathValue("space"); id != "" {
				from = make([]space, 1)
				from[0], err = s.space(ctx, q, p, id, noLock)
			} else {
				from, err = s.spaces(ctx, q, p, noLock, `s.owner_id = $1 AND s.area <> 'shared'`)
			}
			if err == nil {
				out, err = load[T](ctx, q, kind, from...)
			}
			return err
		})
		if err != nil {
			return err
		}
		writeJSON(w, 200, out)
		return nil
	}
	save := func(w http.ResponseWriter, r *http.Request) error {
		var v T
		if err := decode(r, &v); err != nil {
			return err
		}
		if err := P(&v).Validate(); err != nil {
			return err
		}
		ctx, p, id, status := r.Context(), principal(r), r.PathValue("id"), http.StatusOK
		if err := s.inTx(ctx, func(tx pgx.Tx) (err error) {
			var sp space
			create := id == ""
			switch {
			case !create:
				sp, id, err = s.recordSpace(ctx, tx, p, kind, id, forWrite)
			case r.PathValue("space") != "":
				sp, err = s.space(ctx, tx, p, r.PathValue("space"), forWrite)
			default:
				sp, err = s.ownSpace(ctx, tx, p, areaOf(&v), forWrite)
			}
			if err != nil {
				return err
			}
			if !fits(sp.Area, &v) {
				return &planner.Invalid{Field: "kind", Msg: "does not belong here"}
			}
			if err := checkPayer(ctx, tx, &sp, &v); err != nil {
				return err
			}
			if create {
				status = http.StatusCreated
				var n int
				if err := tx.QueryRow(ctx, `SELECT uuidv7()::text, (SELECT count(*) FROM records WHERE space_id=$1 AND kind=$2)`, sp.ID, kind).Scan(&id, &n); err != nil {
					return err
				}
				if n >= maxRecords && (kind != "spending" || n >= maxSpendings) {
					return errConflict("limit_reached", "too many entries")
				}
			}
			setID(&v, id)
			doc, err := json.Marshal(v)
			if err != nil {
				return err
			}
			sealed, err := vault.SealJSON(sp.key, doc, sp.record(kind, id))
			if err != nil {
				return err
			}
			if create {
				_, err = tx.Exec(ctx, `INSERT INTO records(id, space_id, kind, sealed) VALUES ($1,$2,$3,$4)`, id, sp.ID, kind, sealed)
				return err
			}
			tag, err := tx.Exec(ctx, `UPDATE records SET sealed=$3, updated_at=now() WHERE id=$1 AND space_id=$2`, id, sp.ID, sealed)
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		}); err != nil {
			return err
		}
		writeJSON(w, status, v)
		return nil
	}
	if personal {
		h("GET /api/"+path, user, get)
		h("POST /api/"+path, user, save)
	}
	h("GET /api/spaces/{space}/"+path, user, get)
	h("POST /api/spaces/{space}/"+path, user, save)
	h("PUT /api/"+path+"/{id}", user, save)
	h("DELETE /api/"+path+"/{id}", user, func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		if err := s.inTx(ctx, func(tx pgx.Tx) error {
			sp, id, err := s.recordSpace(ctx, tx, principal(r), kind, r.PathValue("id"), forWrite)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM records WHERE id=$1 AND space_id=$2`, id, sp.ID)
			return err
		}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// move puts a contract or plan into a shared space, or back among one's own.
//
//	POST /api/contracts/{id}/move {"space": "<id>"}   ("" = own areas)
func (s *Server) move(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Space string `json:"space"`
		}
		if err := decode(r, &in); err != nil {
			return err
		}
		ctx, p := r.Context(), principal(r)
		if err := s.inTx(ctx, func(tx pgx.Tx) error {
			from, id, err := s.recordSpace(ctx, tx, p, kind, r.PathValue("id"), forWrite)
			if err != nil {
				return err
			}
			rec := sealedRecord{ID: id, Kind: kind}
			if err := tx.QueryRow(ctx, `SELECT sealed FROM records WHERE id=$1`, id).Scan(&rec.Sealed); err != nil {
				return err
			}
			v, err := from.open(rec)
			if err != nil {
				return err
			}
			var to space
			if in.Space == "" {
				to, err = s.ownSpace(ctx, tx, p, areaOf(v), forWrite)
			} else {
				to, err = s.space(ctx, tx, p, in.Space, forWrite)
			}
			if err != nil {
				return err
			}
			if to.ID == from.ID {
				return nil
			}
			if !fits(to.Area, v) {
				return errBad("invalid_value", "does not belong there")
			}
			if who := payer(v); who != nil {
				*who = "" // members differ between spaces
				if to.Area == areaShared {
					*who = p.UserID
				}
			}
			return rewrap(ctx, tx, rec, from.scope, to.scope, v)
		}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}
