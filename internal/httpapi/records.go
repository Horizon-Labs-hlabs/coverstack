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

const maxRecords = 2000 // per user and kind; the forecast works in memory

// recordContext binds a ciphertext to its owner, kind and row.
func recordContext(userID, kind, id string) string {
	return "record:" + userID + ":" + kind + ":" + id
}

// setID writes the row ID into the document; the ID column is authoritative.
func setID(v any, id string) {
	switch x := v.(type) {
	case *planner.Contract:
		x.ID = id
	case *planner.Plan:
		x.ID = id
	case *planner.Account:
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
	}
	return ""
}

// load decrypts all records of one kind, sorted by name.
func load[T any](ctx context.Context, s *Server, p *Principal, kind string) ([]T, error) {
	type row struct {
		ID     string
		Sealed []byte
	}
	rows, err := list[row](ctx, s.db, `SELECT id::text, sealed FROM records WHERE user_id=$1 AND kind=$2`, p.UserID, kind)
	if err != nil {
		return nil, err
	}
	out := make([]T, len(rows))
	for i, r := range rows {
		plain, err := vault.Open(p.dek, r.Sealed, recordContext(p.UserID, kind, r.ID))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(plain, &out[i]); err != nil {
			return nil, errCorrupt
		}
		setID(&out[i], r.ID)
	}
	slices.SortFunc(out, func(a, b T) int {
		return cmp.Compare(strings.ToLower(nameOf(&a)), strings.ToLower(nameOf(&b)))
	})
	return out, nil
}

// errCorrupt hides JSON errors: they would quote decrypted content in the log.
var errCorrupt = &apiError{Status: http.StatusInternalServerError, Code: "internal", Message: "stored record is not readable"}

// crud registers list, create, replace and delete for one kind of record.
func crud[T any, P record[T]](s *Server, h func(string, access, handlerFunc), path, kind string) {
	h("GET /api/"+path, user, func(w http.ResponseWriter, r *http.Request) error {
		out, err := load[T](r.Context(), s, principal(r), kind)
		if err != nil {
			return err
		}
		writeJSON(w, 200, out)
		return nil
	})
	save := func(w http.ResponseWriter, r *http.Request) error {
		var v T
		if err := decode(r, &v); err != nil {
			return err
		}
		if err := P(&v).Validate(); err != nil {
			return err
		}
		ctx, p, id, status := r.Context(), principal(r), r.PathValue("id"), http.StatusOK
		create := id == ""
		if create {
			status = http.StatusCreated
			var n int
			if err := s.db.QueryRow(ctx, `SELECT uuidv7()::text, (SELECT count(*) FROM records WHERE user_id=$1 AND kind=$2)`, p.UserID, kind).Scan(&id, &n); err != nil {
				return err
			}
			if n >= maxRecords {
				return errConflict("limit_reached", "too many entries")
			}
		} else if err := s.db.QueryRow(ctx, `SELECT id::text FROM records WHERE id=$1 AND user_id=$2 AND kind=$3`, id, p.UserID, kind).Scan(&id); err != nil {
			return err // also normalises the spelling of the UUID, which is part of the context
		}
		setID(&v, id)
		doc, err := json.Marshal(v)
		if err != nil {
			return err
		}
		sealed, err := vault.SealJSON(p.dek, doc, recordContext(p.UserID, kind, id))
		if err != nil {
			return err
		}
		if create {
			_, err = s.db.Exec(ctx, `INSERT INTO records(id, user_id, kind, sealed) VALUES ($1,$2,$3,$4)`, id, p.UserID, kind, sealed)
		} else {
			var tag interface{ RowsAffected() int64 }
			tag, err = s.db.Exec(ctx, `UPDATE records SET sealed=$4, updated_at=now() WHERE id=$1 AND user_id=$2 AND kind=$3`, id, p.UserID, kind, sealed)
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
		}
		if err != nil {
			return err
		}
		writeJSON(w, status, v)
		return nil
	}
	h("POST /api/"+path, user, save)
	h("PUT /api/"+path+"/{id}", user, save)
	h("DELETE /api/"+path+"/{id}", user, func(w http.ResponseWriter, r *http.Request) error {
		tag, err := s.db.Exec(r.Context(), `DELETE FROM records WHERE id=$1 AND user_id=$2 AND kind=$3`, r.PathValue("id"), principal(r).UserID, kind)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound()
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
