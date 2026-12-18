package httpapi

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/planner"
	"coverstack/internal/vault"
)

// A space is a set of records with its own key: one per area of a user, plus
// any number of shared ones. Whoever is a member holds the key.
const (
	areaInsurance   = "insurance"
	areaCosts       = "costs"
	areaIncome      = "income"
	areaInvestments = "investments"
	areaPlans       = "plans"
	areaShared      = "shared"
)

var ownAreas = []string{areaInsurance, areaCosts, areaIncome, areaInvestments, areaPlans}

// areaOf says where a personal record belongs. Budgets and spendings exist in
// shared spaces only.
func areaOf(v any) string {
	switch x := v.(type) {
	case *planner.Contract:
		switch x.Kind {
		case planner.Insurance:
			return areaInsurance
		case planner.Expense:
			return areaCosts
		case planner.Income:
			return areaIncome
		case planner.Saving:
			return areaInvestments
		}
	case *planner.Plan:
		return areaPlans
	case *planner.Account:
		return areaInvestments
	}
	return ""
}

func fits(area string, v any) bool {
	if area == areaShared {
		_, account := v.(*planner.Account)
		return !account
	}
	return areaOf(v) == area
}

// scope is a key together with the ID every ciphertext under it is bound to.
type scope struct {
	ID  string
	key []byte
}

func (c scope) record(kind, id string) string { return "record:" + c.ID + ":" + kind + ":" + id }
func (c scope) document(part, id string) string {
	return "document:" + c.ID + ":" + part + ":" + id
}

type space struct {
	scope
	Owner, Area string
	Accepted    bool
	Meta        spaceMeta
}

// spaceMeta is stored encrypted: not even the name of a household is readable.
type spaceMeta struct {
	Name    string         `json:"name"`
	Weights map[string]int `json:"weights"`
}

func (sp *space) writable(p *Principal) bool { return sp.Owner == p.UserID || sp.Area == areaShared }

type lock string

const (
	noLock    lock = ""
	forWrite  lock = " FOR SHARE OF s"  // the key must not change while something is written with it
	exclusive lock = " FOR UPDATE OF s" // members or key change
)

// spaces returns the spaces p is a member of that match where, with opened
// keys. This is the only place where a space key is opened.
func (s *Server) spaces(ctx context.Context, q querier, p *Principal, l lock, where string, args ...any) ([]space, error) {
	type row struct {
		ID, Owner, Area string
		Accepted        bool
		Key, Meta       []byte
	}
	from := ` FROM spaces s JOIN space_members m ON m.space_id = s.id AND m.user_id = $1 WHERE ` + where + ` ORDER BY s.id`
	args = append([]any{p.UserID}, args...)
	if l != noLock {
		// Lock first, read second: a statement that had to wait for the lock
		// would still return the key from before the wait.
		if _, err := q.Exec(ctx, `SELECT s.id`+from+string(l), args...); err != nil {
			return nil, err
		}
	}
	rows, err := list[row](ctx, q, `SELECT s.id::text, s.owner_id::text, s.area, m.accepted, m.sealed_key, s.meta`+from, args...)
	if err != nil {
		return nil, err
	}
	out := make([]space, 0, len(rows))
	for _, r := range rows {
		sp := space{scope: scope{ID: r.ID}, Owner: r.Owner, Area: r.Area, Accepted: r.Accepted}
		if sp.key, err = s.keys.OpenShare(p.private, r.Key, "space:"+r.ID); err != nil {
			return nil, err
		}
		if r.Meta != nil {
			plain, err := vault.Open(sp.key, r.Meta, "space-meta:"+r.ID)
			if err != nil {
				return nil, err
			}
			if json.Unmarshal(plain, &sp.Meta) != nil {
				return nil, errCorrupt
			}
		}
		out = append(out, sp)
	}
	return out, nil
}

// space opens one space the user takes part in. Somebody else's space looks
// exactly like one that does not exist.
func (s *Server) space(ctx context.Context, q querier, p *Principal, id string, l lock) (space, error) {
	found, err := s.spaces(ctx, q, p, l, `s.id = $2 AND m.accepted`, id)
	if err != nil {
		return space{}, err
	}
	if len(found) == 0 {
		return space{}, errNotFound()
	}
	if l != noLock && !found[0].writable(p) {
		return space{}, errForbidden()
	}
	return found[0], nil
}

// ownSpace opens the user's own space for an area.
func (s *Server) ownSpace(ctx context.Context, q querier, p *Principal, area string, l lock) (space, error) {
	found, err := s.spaces(ctx, q, p, l, `s.owner_id = $1 AND s.area = $2`, area)
	if err != nil {
		return space{}, err
	}
	if len(found) != 1 {
		return space{}, errors.New("own space is missing")
	}
	return found[0], nil
}

// recordSpace opens the space a record lies in.
func (s *Server) recordSpace(ctx context.Context, q querier, p *Principal, kind, id string, l lock) (sp space, recordID string, err error) {
	var spaceID string
	if err := q.QueryRow(ctx, `SELECT id::text, space_id::text FROM records WHERE id = $1 AND kind = $2 AND space_id IS NOT NULL`, id, kind).Scan(&recordID, &spaceID); err != nil {
		return sp, "", err
	}
	if sp, err = s.space(ctx, q, p, spaceID, l); err != nil || l == noLock {
		return sp, recordID, err
	}
	// Moved to another space while we waited for the lock?
	var still bool
	err = q.QueryRow(ctx, `SELECT space_id = $2 FROM records WHERE id = $1 FOR UPDATE`, recordID, spaceID).Scan(&still)
	if err == nil && !still {
		err = errNotFound()
	}
	return sp, recordID, err
}

// view runs fn on one snapshot: keys and records must come from the same
// moment, because withdrawing access replaces the key.
func (s *Server) view(ctx context.Context, fn func(q querier) error) error {
	return pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error { return fn(tx) })
}

func (s *Server) createSpace(ctx context.Context, tx pgx.Tx, ownerID string, public []byte, area string, meta *spaceMeta) (space, error) {
	sp := space{scope: scope{key: vault.Random(vault.KeyLen)}, Owner: ownerID, Area: area, Accepted: true}
	if err := tx.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&sp.ID); err != nil {
		return sp, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO spaces(id, owner_id, area) VALUES ($1,$2,$3)`, sp.ID, ownerID, area); err != nil {
		return sp, err
	}
	if meta != nil {
		sp.Meta = *meta
		if err := s.storeMeta(ctx, tx, &sp); err != nil {
			return sp, err
		}
	}
	return sp, s.addMember(ctx, tx, &sp, ownerID, public, true)
}

func (s *Server) storeMeta(ctx context.Context, q querier, sp *space) error {
	doc, err := json.Marshal(sp.Meta)
	if err != nil {
		return err
	}
	sealed, err := vault.SealJSON(sp.key, doc, "space-meta:"+sp.ID)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `UPDATE spaces SET meta=$2 WHERE id=$1`, sp.ID, sealed)
	return err
}

func (s *Server) addMember(ctx context.Context, q querier, sp *space, userID string, public []byte, accepted bool) error {
	sealed, err := s.keys.ShareKey(userID, public, sp.key, "space:"+sp.ID)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO space_members(space_id, user_id, sealed_key, accepted) VALUES ($1,$2,$3,$4)
		ON CONFLICT (space_id, user_id) DO NOTHING`, sp.ID, userID, sealed, accepted)
	return err
}

// ensureVault creates the key pair and the personal spaces of an account and
// moves records from before version 0002 into them. It needs the opened data
// key, so it runs with the first request of a session.
func (s *Server) ensureVault(ctx context.Context, userID string, dek []byte) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var done bool
		if err := tx.QueryRow(ctx, `SELECT public_key IS NOT NULL FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&done); err != nil || done {
			return err
		}
		private, public, err := s.keys.NewKeyPair(userID, dek)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET private_key=$2, public_key=$3 WHERE id=$1`, userID, private, public); err != nil {
			return err
		}
		areas := map[string]scope{}
		for _, area := range ownAreas {
			sp, err := s.createSpace(ctx, tx, userID, public, area, nil)
			if err != nil {
				return err
			}
			areas[area] = sp.scope
		}
		old := scope{ID: userID, key: dek}
		rows, err := list[sealedRecord](ctx, tx, `SELECT id::text, kind, sealed FROM records WHERE user_id=$1`, userID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			v, err := old.open(r)
			if err != nil {
				return err
			}
			if err := rewrap(ctx, tx, r, old, areas[areaOf(v)], nil); err != nil {
				return err
			}
		}
		return nil
	})
}

type sealedRecord struct {
	ID, Kind string
	Sealed   []byte
}

// open decrypts a record whose type is only known at run time.
func (c scope) open(r sealedRecord) (any, error) {
	plain, err := vault.Open(c.key, r.Sealed, c.record(r.Kind, r.ID))
	if err != nil {
		return nil, err
	}
	var v any
	switch r.Kind {
	case "contract":
		v = &planner.Contract{}
	case "plan":
		v = &planner.Plan{}
	case "account":
		v = &planner.Account{}
	case "budget":
		v = &planner.Budget{}
	case "spending":
		v = &planner.Spending{}
	default:
		return nil, errCorrupt
	}
	if json.Unmarshal(plain, v) != nil {
		return nil, errCorrupt
	}
	return v, nil
}

// rewrap re-encrypts a record and its documents from one scope to another.
// With v set, v replaces the content of the record.
func rewrap(ctx context.Context, tx pgx.Tx, r sealedRecord, from, to scope, v any) error {
	plain, err := vault.Open(from.key, r.Sealed, from.record(r.Kind, r.ID))
	if err != nil {
		return err
	}
	if v != nil {
		if plain, err = json.Marshal(v); err != nil {
			return err
		}
	}
	sealed, err := vault.SealJSON(to.key, trimPadding(plain), to.record(r.Kind, r.ID))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE records SET sealed=$2, space_id=$3, user_id=NULL WHERE id=$1`, r.ID, sealed, to.ID); err != nil {
		return err
	}
	if r.Kind != "contract" {
		return nil
	}
	ids, err := list[struct{ ID string }](ctx, tx, `SELECT id::text FROM documents WHERE record_id=$1`, r.ID)
	if err != nil {
		return err
	}
	for _, d := range ids { // one at a time: up to 10 MB each
		var meta, content []byte
		if err := tx.QueryRow(ctx, `SELECT meta, content FROM documents WHERE id=$1`, d.ID).Scan(&meta, &content); err != nil {
			return err
		}
		for part, b := range map[string]*[]byte{"meta": &meta, "content": &content} {
			plain, err := vault.Open(from.key, *b, from.document(part, d.ID))
			if err != nil {
				return err
			}
			if *b, err = vault.Seal(to.key, plain, to.document(part, d.ID)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET meta=$2, content=$3, user_id=NULL WHERE id=$1`, d.ID, meta, content); err != nil {
			return err
		}
	}
	return nil
}

func trimPadding(b []byte) []byte {
	for len(b) > 0 && b[len(b)-1] == ' ' {
		b = b[:len(b)-1]
	}
	return b
}

// rotate gives a space a new key for its remaining members and re-encrypts
// everything in it. Whoever was removed can no longer open anything stored
// from now on, not even with an old copy of the database.
func (s *Server) rotate(ctx context.Context, tx pgx.Tx, sp *space) error {
	old := sp.scope
	sp.key = vault.Random(vault.KeyLen)
	type member struct {
		ID     string
		Public []byte
	}
	members, err := list[member](ctx, tx, `SELECT u.id::text, u.public_key FROM space_members m JOIN users u ON u.id = m.user_id WHERE m.space_id=$1`, sp.ID)
	if err != nil {
		return err
	}
	for _, m := range members {
		sealed, err := s.keys.ShareKey(m.ID, m.Public, sp.key, "space:"+sp.ID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE space_members SET sealed_key=$3 WHERE space_id=$1 AND user_id=$2`, sp.ID, m.ID, sealed); err != nil {
			return err
		}
	}
	rows, err := list[sealedRecord](ctx, tx, `SELECT id::text, kind, sealed FROM records WHERE space_id=$1`, sp.ID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := rewrap(ctx, tx, r, old, sp.scope, nil); err != nil {
			return err
		}
	}
	if sp.Area == areaShared {
		return s.storeMeta(ctx, tx, sp)
	}
	return nil
}
