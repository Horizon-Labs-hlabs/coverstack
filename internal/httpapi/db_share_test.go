package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"coverstack/internal/auth"
	"coverstack/internal/vault"
)

// arr fetches a JSON list.
func (c *client) arr(path string) []m {
	c.e.t.Helper()
	st, b, _ := c.raw("GET", path, nil, nil)
	var out []m
	if st != 200 || json.Unmarshal(b, &out) != nil {
		c.e.t.Fatalf("GET %s: %d %s", path, st, b)
	}
	return out
}

// area returns the ID of a space as the client sees it.
func (c *client) area(area string, own bool) string {
	c.e.t.Helper()
	for _, s := range c.arr("/api/spaces") {
		if s["area"] == area && s["own"] == own {
			return s["id"].(string)
		}
	}
	c.e.t.Fatalf("no space %s (own=%v)", area, own)
	return ""
}

func (e *env) userID(name string) (id string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), `SELECT id::text FROM users WHERE username=$1`, name).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (c *client) upload(contract, body string) string {
	c.e.t.Helper()
	st, b, _ := c.raw("POST", "/api/contracts/"+contract+"/documents", []byte(body), map[string]string{"Content-Type": "application/octet-stream", "X-Filename": "a.pdf"})
	var doc m
	if st != 201 || json.Unmarshal(b, &doc) != nil {
		c.e.t.Fatalf("upload: %d %s", st, b)
	}
	return doc["id"].(string)
}

func TestDBReadOnlyShare(t *testing.T) {
	e := newEnv(t, false)
	anna, _ := e.firstAdmin()
	ben, eve := e.invited(anna, "ben", "user"), e.invited(anna, "eve", "user")
	ben.do("GET", "/api/spaces", nil, 200) // the first request creates the keys
	eve.do("GET", "/api/spaces", nil, 200)
	police := anna.do("POST", "/api/contracts", contract("Hausrat"), 201)["id"].(string)
	doc := anna.upload(police, "%PDF-1.7 Police")
	anna.do("POST", "/api/contracts", m{"kind": "income", "category": "salary", "name": "Gehalt", "amount_cents": 420000, "interval": 1, "first_due": "2026-12-01"}, 201)
	anna.do("POST", "/api/accounts", m{"type": "depot", "name": "Depot", "balance_cents": 1, "balance_date": "2026-12-01"}, 201)
	insurance, income := anna.area("insurance", true), anna.area("income", true)

	share := m{"username": "BEN", "spaces": []string{insurance}, "password": pass}
	anna.do("POST", "/api/shares", m{"username": "ben", "spaces": []string{insurance}, "password": "falsch-falsch-1"}, 401)
	anna.do("POST", "/api/shares", m{"username": "niemand", "spaces": []string{insurance}, "password": pass}, 400)
	anna.do("POST", "/api/shares", m{"username": "anna", "spaces": []string{insurance}, "password": pass}, 400)
	eve.do("POST", "/api/shares", m{"username": "eve", "spaces": []string{insurance}, "password": pass}, 400)
	eve.do("POST", "/api/shares", m{"username": "ben", "spaces": []string{insurance}, "password": pass}, 404)
	anna.do("POST", "/api/shares", share, 204)
	anna.do("POST", "/api/shares", share, 204) // twice does no harm

	// ben reads the insurance and its documents, and nothing else of anna
	if got := ben.arr("/api/spaces/" + insurance + "/contracts"); len(got) != 1 || got[0]["name"] != "Hausrat" {
		t.Fatalf("shared area: %v", got)
	}
	if st, b, _ := ben.raw("GET", "/api/documents/"+doc, nil, nil); st != 200 || string(b) != "%PDF-1.7 Police" {
		t.Fatalf("shared document: %d %s", st, b)
	}
	for _, path := range []string{"/contracts", "/plans", "/accounts", "/month"} {
		ben.do("GET", "/api/spaces/"+income+path, nil, 404)
	}
	for _, s := range ben.arr("/api/spaces") {
		if s["own"] == false && (s["id"] != insurance || s["owner"] != "anna" || len(s["members"].([]any)) != 0) {
			t.Fatalf("ben sees too much: %v", s)
		}
	}
	if len(ben.arr("/api/contracts")) != 0 || ben.do("GET", "/api/overview", nil, 200)["counts"].(m)["insurance"] != nil {
		t.Fatal("a shared area must not mix with the own data")
	}
	if strings.Contains(fmt.Sprint(ben.do("POST", "/api/export", m{"password": pass}, 200)), "Hausrat") {
		t.Fatal("the export contains somebody else's data")
	}

	// reading is all ben may do, and passing it on is not his decision
	ben.do("PUT", "/api/contracts/"+police, contract("x"), 403)
	ben.do("DELETE", "/api/contracts/"+police, nil, 403)
	ben.do("POST", "/api/contacts", m{"contact": m{"name": "x"}, "set": []string{police}}, 403)
	ben.do("POST", "/api/contracts/"+police+"/move", m{"space": ""}, 403)
	ben.do("POST", "/api/spaces/"+insurance+"/contracts", contract("x"), 403)
	ben.do("DELETE", "/api/documents/"+doc, nil, 403)
	if st, _, _ := ben.raw("POST", "/api/contracts/"+police+"/documents", []byte("%PDF-1.7 x"), map[string]string{"Content-Type": "application/octet-stream"}); st != 403 {
		t.Fatalf("reader uploads: %d", st)
	}
	ben.do("POST", "/api/shares", m{"username": "eve", "spaces": []string{insurance}, "password": pass}, 403)
	ben.do("DELETE", "/api/spaces/"+insurance+"/members/"+e.userID("anna"), nil, 403)
	ben.do("PATCH", "/api/spaces/"+insurance, m{"name": "x"}, 403)
	ben.do("DELETE", "/api/spaces/"+insurance, nil, 403)
	anna.do("DELETE", "/api/spaces/"+insurance, nil, 403) // an own area stays
	eve.do("GET", "/api/spaces/"+insurance+"/contracts", nil, 404)
	eve.do("GET", "/api/documents/"+doc, nil, 404)
}

// Withdrawing access must hold even against somebody who kept a copy of their
// old key and of the database.
func TestDBRevokeReplacesTheKey(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	anna, _ := e.firstAdmin()
	ben, eve := e.invited(anna, "ben", "user"), e.invited(anna, "eve", "user")
	ben.do("GET", "/api/spaces", nil, 200)
	eve.do("GET", "/api/spaces", nil, 200)
	police := anna.do("POST", "/api/contracts", contract("Hausrat"), 201)["id"].(string)
	doc := anna.upload(police, "%PDF-1.7 Police")
	space := anna.area("insurance", true)
	for _, n := range []string{"ben", "eve"} {
		anna.do("POST", "/api/shares", m{"username": n, "spaces": []string{space}, "password": pass}, 204)
	}
	benID := e.userID("ben")
	a, err := e.srv.checkPassword(ctx, "ben", pass)
	if err != nil {
		t.Fatal(err)
	}
	var private, share []byte
	if err := e.pool.QueryRow(ctx, `SELECT u.private_key, m.sealed_key FROM users u JOIN space_members m ON m.user_id=u.id AND m.space_id=$2 WHERE u.id=$1`, benID, space).Scan(&private, &share); err != nil {
		t.Fatal(err)
	}
	pk, err := vault.OpenPrivateKey(benID, a.dek, private)
	if err != nil {
		t.Fatal(err)
	}
	old, err := e.srv.keys.OpenShare(pk, share, "space:"+space)
	if err != nil {
		t.Fatal(err)
	}
	opens := func() (n int) {
		c := scope{ID: space, key: old}
		rows, err := list[sealedRecord](ctx, e.pool, `SELECT id::text, kind, sealed FROM records WHERE space_id=$1
			UNION ALL SELECT d.id::text, 'doc', d.content FROM documents d JOIN records r ON r.id=d.record_id WHERE r.space_id=$1`, space)
		if err != nil || len(rows) != 2 {
			t.Fatalf("rows: %d %v", len(rows), err)
		}
		for _, r := range rows {
			label := c.record(r.Kind, r.ID)
			if r.Kind == "doc" {
				label = c.document("content", r.ID)
			}
			if _, err := vault.Open(old, r.Sealed, label); err == nil {
				n++
			}
		}
		return n
	}
	if opens() != 2 {
		t.Fatal("the test does not hold the real key")
	}
	eve.do("DELETE", "/api/spaces/"+space+"/members/"+benID, nil, 403)
	anna.do("DELETE", "/api/spaces/"+space+"/members/"+benID, nil, 204)
	anna.do("DELETE", "/api/spaces/"+space+"/members/"+benID, nil, 404)
	if opens() != 0 {
		t.Fatal("the old key still opens something")
	}
	ben.do("GET", "/api/spaces/"+space+"/contracts", nil, 404)
	ben.do("GET", "/api/documents/"+doc, nil, 404)
	for _, c := range []*client{anna, eve} { // everybody else goes on as before
		if got := c.arr("/api/spaces/" + space + "/contracts"); len(got) != 1 || got[0]["name"] != "Hausrat" {
			t.Fatalf("after the key change: %v", got)
		}
		if st, b, _ := c.raw("GET", "/api/documents/"+doc, nil, nil); st != 200 || string(b) != "%PDF-1.7 Police" {
			t.Fatalf("document after the key change: %d", st)
		}
	}
	eve.do("DELETE", "/api/spaces/"+space+"/members/"+e.userID("eve"), nil, 204) // leaving on one's own
	eve.do("GET", "/api/spaces/"+space+"/contracts", nil, 404)
	anna.do("DELETE", "/api/spaces/"+space+"/members/"+e.userID("anna"), nil, 404) // the owner stays
}

func TestDBSharedHousehold(t *testing.T) {
	e := newEnv(t, false)
	e.now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	anna, _ := e.firstAdmin()
	ben, eve := e.invited(anna, "ben", "user"), e.invited(anna, "eve", "user")
	ben.do("GET", "/api/spaces", nil, 200)
	home := anna.do("POST", "/api/spaces", m{"name": "Zuhause"}, 201)["id"].(string)
	at := "/api/spaces/" + home
	annaID, benID := e.userID("anna"), e.userID("ben")
	rent := anna.do("POST", at+"/contracts", m{"kind": "expense", "category": "housing", "name": "Miete", "amount_cents": 120000, "interval": 1, "first_due": "2026-12-01", "paid_by": annaID}, 201)

	// an invitation counts only once it is accepted
	anna.do("POST", "/api/shares", m{"username": "ben", "spaces": []string{home}, "password": pass}, 204)
	ben.do("GET", at+"/contracts", nil, 404)
	bad := m{"title": "x", "amount_cents": 1, "date": "2026-12-01", "paid_by": benID}
	if anna.do("POST", at+"/spendings", bad, 400)["field"] != "paid_by" {
		t.Fatal("a payer who has not joined is accepted")
	}
	month := func(c *client) m {
		for _, x := range c.arr("/api/forecast?from=2026-12&months=1") {
			return x
		}
		return nil
	}
	if month(anna)["expense"] != 120000.0 || month(ben)["expense"] != 0.0 {
		t.Fatal("a pending member must not carry costs")
	}
	eve.do("POST", at+"/accept", nil, 404)
	ben.do("POST", at+"/accept", nil, 204)
	ben.do("POST", at+"/accept", nil, 404)
	if month(anna)["expense"] != 60000.0 || month(ben)["expense"] != 60000.0 {
		t.Fatalf("half each: %v %v", month(anna)["expense"], month(ben)["expense"])
	}

	// both may write; accounts stay private
	budget := ben.do("POST", at+"/budgets", m{"category": "groceries", "name": "Einkauf", "amount_cents": 60000, "start": "2026-12-01"}, 201)["id"]
	ben.do("POST", at+"/spendings", m{"budget_id": budget, "title": "Markt", "amount_cents": 20000, "date": "2026-12-05", "paid_by": benID}, 201)
	ben.do("POST", at+"/accounts", m{"type": "checking", "name": "Konto", "balance_cents": 1, "balance_date": "2026-12-01"}, 400)
	rent["amount_cents"] = 130000
	ben.do("PUT", "/api/contracts/"+rent["id"].(string), rent, 200)
	eve.do("GET", at+"/month", nil, 404)
	eve.do("POST", at+"/spendings", m{"title": "x", "amount_cents": 1, "date": "2026-12-01"}, 404)

	// anna advanced 1300, ben 200: ben owes 550
	s := ben.do("GET", at+"/month?month=2026-12", nil, 200)
	want := []any{m{"from": benID, "to": annaID, "amount_cents": 55000.0}}
	if fmt.Sprint(s["transfers"]) != fmt.Sprint(want) || s["cost"] != 190000.0 || s["budgets"].([]any)[0].(m)["spent_cents"] != 20000.0 {
		t.Fatalf("month: %v", s)
	}

	// another split; only the owner decides
	split := m{"name": "Zuhause", "weights": m{annaID: 60, benID: 40}}
	ben.do("PATCH", at, split, 403)
	anna.do("PATCH", at, m{"name": "Zuhause", "weights": m{annaID: 0, benID: 0}}, 400)
	anna.do("PATCH", at, split, 204)
	if month(ben)["expense"] != 76000.0 { // 40 % of 1900
		t.Fatalf("40 %%: %v", month(ben)["expense"])
	}

	// an own contract moves in and back out, with its documents
	own := ben.do("POST", "/api/contracts", contract("Hausrat"), 201)["id"].(string)
	doc := ben.upload(own, "%PDF-1.7 Police")
	ben.do("POST", "/api/contracts/"+own+"/move", m{"space": home}, 204)
	if st, _, _ := anna.raw("GET", "/api/documents/"+doc, nil, nil); st != 200 || len(ben.arr("/api/contracts")) != 0 {
		t.Fatal("not moved")
	}
	eve.do("POST", "/api/contracts/"+own+"/move", m{"space": ""}, 404)
	ben.do("POST", "/api/contracts/"+own+"/move", m{"space": ""}, 204)
	anna.do("GET", "/api/documents/"+doc, nil, 404)
	if got := ben.arr("/api/contracts"); len(got) != 1 || got[0]["paid_by"] != "" {
		t.Fatalf("not back: %v", got)
	}

	// anna leaves the instance: the household goes to ben, who can go on with it
	anna.do("PATCH", "/api/users/"+benID, m{"role": "admin", "disabled": false}, 200)
	anna.do("POST", "/api/me/delete", m{"password": pass}, 200)
	if got := ben.arr(at + "/contracts"); len(got) != 1 || got[0]["name"] != "Miete" {
		t.Fatalf("household lost: %v", got)
	}
	ben.do("PATCH", at, m{"name": "Bens Zuhause"}, 204)
	if month(ben)["expense"] != 190000.0 {
		t.Fatalf("alone again: %v", month(ben)["expense"])
	}
	ben.do("DELETE", at, nil, 204)
	ben.do("GET", at+"/contracts", nil, 404)
}

// Data from version 1 of the schema is encrypted with the user's data key and
// moves into the new spaces with the next request.
func TestDBUpgradeFromUserKey(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	anna, _ := e.firstAdmin()
	a, err := e.srv.checkPassword(ctx, "anna", pass)
	if err != nil {
		t.Fatal(err)
	}
	old := scope{ID: a.id, key: a.dek}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	put := func(kind string, v m) (id string) {
		t.Helper()
		_ = e.pool.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&id)
		doc, _ := json.Marshal(v)
		sealed, _ := vault.SealJSON(old.key, doc, old.record(kind, id))
		exec(`INSERT INTO records(id, user_id, kind, sealed) VALUES ($1,$2,$3,$4)`, id, a.id, kind, sealed)
		return id
	}
	exec(`DELETE FROM spaces`)
	exec(`UPDATE users SET public_key=NULL, private_key=NULL`)
	c := put("contract", contract("Altbestand"))
	put("plan", m{"name": "Alter Plan", "category": "other", "start": "2027-01-01"})
	put("account", m{"name": "Altes Konto", "type": "checking"})
	var d string
	_ = e.pool.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&d)
	meta, _ := vault.SealJSON(old.key, []byte(`{"name":"alt.pdf","type":"application/pdf"}`), old.document("meta", d))
	content, _ := vault.Seal(old.key, []byte("%PDF-1.7 alt"), old.document("content", d))
	exec(`INSERT INTO documents(id, user_id, record_id, meta, content, size) VALUES ($1,$2,$3,$4,$5,12)`, d, a.id, c, meta, content)

	// the app sends several requests at once
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if st, b, _ := anna.raw("GET", "/api/overview", nil, nil); st != 200 {
				t.Errorf("overview during the upgrade: %d %s", st, b)
			}
		})
	}
	wg.Wait()
	for path, name := range map[string]string{"contracts": "Altbestand", "plans": "Alter Plan", "accounts": "Altes Konto"} {
		if got := anna.arr("/api/" + path); len(got) != 1 || got[0]["name"] != name {
			t.Errorf("%s: %v", path, got)
		}
	}
	if st, b, _ := anna.raw("GET", "/api/documents/"+d, nil, nil); st != 200 || string(b) != "%PDF-1.7 alt" {
		t.Errorf("document: %d %s", st, b)
	}
	var left, spaces int
	if err := e.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM records WHERE user_id IS NOT NULL), (SELECT count(*) FROM spaces)`).Scan(&left, &spaces); err != nil || left != 0 || spaces != len(ownAreas) {
		t.Errorf("left over: %d, spaces: %d, %v", left, spaces, err)
	}
}

// Reads and writes while access is withdrawn: nothing may end up encrypted
// with a key that no longer exists.
func TestDBKeyChangeUnderLoad(t *testing.T) {
	e := newEnv(t, false)
	e.srv.apiLimiter = auth.NewLimiter(time.Microsecond, 1e6)
	anna, _ := e.firstAdmin()
	ben := e.invited(anna, "ben", "user")
	ben.do("GET", "/api/spaces", nil, 200)
	space, benID := anna.area("insurance", true), e.userID("ben")
	id := anna.do("POST", "/api/contracts", contract("Hausrat"), 201)["id"].(string)
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if st, b, _ := anna.raw("GET", "/api/contracts", nil, nil); st != 200 {
					t.Errorf("read: %d %s", st, b)
				}
				body, _ := json.Marshal(contract("Hausrat"))
				if st, b, _ := anna.raw("PUT", "/api/contracts/"+id, body, map[string]string{"Content-Type": "application/json"}); st != 200 {
					t.Errorf("write: %d %s", st, b)
				}
				if st, b, _ := anna.raw("POST", "/api/contracts/"+id+"/documents", []byte("%PDF-1.7 x"), map[string]string{"Content-Type": "application/octet-stream"}); st != 201 {
					t.Errorf("upload: %d %s", st, b)
				}
			}
		})
	}
	for range 8 {
		anna.do("POST", "/api/shares", m{"username": "ben", "spaces": []string{space}, "password": pass}, 204)
		anna.do("DELETE", "/api/spaces/"+space+"/members/"+benID, nil, 204)
	}
	close(done)
	wg.Wait()
	anna.do("GET", "/api/contracts/"+id+"/documents", nil, 200)
	anna.do("GET", "/api/overview", nil, 200)
}
