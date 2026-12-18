package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"coverstack/internal/vault"
)

const maxStorage = 250 << 20 // per owner of the contracts

type docMeta struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type document struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Size      int       `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// sniff accepts only PDF, PNG and JPEG, judged by content and never by the
// name or the type the client claims.
func sniff(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "application/pdf", true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", true
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg", true
	}
	return "", false
}

func cleanFilename(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > 150 {
		s = string(r[len(r)-150:]) // keeps the extension
	}
	if s = strings.Trim(s, " ."); s == "" {
		return "dokument"
	}
	return s
}

// GET /api/contracts/{id}/documents
func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) error {
	type row struct {
		ID        string
		Meta      []byte
		Size      int
		CreatedAt time.Time
	}
	ctx, out := r.Context(), []document{}
	if err := s.view(ctx, func(q querier) error {
		sp, record, err := s.recordSpace(ctx, q, principal(r), "contract", r.PathValue("id"), noLock)
		if err != nil {
			return err
		}
		rows, err := list[row](ctx, q, `SELECT id::text, meta, size, created_at FROM documents WHERE record_id=$1 ORDER BY id`, record)
		if err != nil {
			return err
		}
		for _, x := range rows {
			m, err := sp.openMeta(x.ID, x.Meta)
			if err != nil {
				return err
			}
			out = append(out, document{x.ID, m.Name, m.Type, x.Size, x.CreatedAt})
		}
		return nil
	}); err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

func (c scope) openMeta(id string, sealed []byte) (m docMeta, err error) {
	plain, err := vault.Open(c.key, sealed, c.document("meta", id))
	if err != nil {
		return m, err
	}
	if json.Unmarshal(plain, &m) != nil {
		return m, errCorrupt
	}
	return m, nil
}

// POST /api/contracts/{id}/documents – raw file as body. The name comes in a
// header, because query strings end up in proxy logs.
func (s *Server) uploadDocument(w http.ResponseWriter, r *http.Request) error {
	p, ctx := principal(r), r.Context()
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		return &apiError{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Content-Type must be application/octet-stream"}
	}
	name, err := url.PathUnescape(r.Header.Get("X-Filename"))
	if err != nil {
		return errBad("invalid_value", "invalid file name")
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return &apiError{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "file too large (max. 10 MB)"}
		}
		return errBad("upload_failed", "upload interrupted")
	}
	typ, ok := sniff(body)
	if !ok {
		return errBad("file_type", "only PDF, PNG and JPEG")
	}
	doc := document{Name: cleanFilename(name), Type: typ, Size: len(body), CreatedAt: s.now()}
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		sp, record, err := s.recordSpace(ctx, tx, p, "contract", r.PathValue("id"), forWrite)
		if err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, `SELECT uuidv7()::text, COALESCE(sum(d.size), 0) FROM documents d JOIN records r ON r.id = d.record_id JOIN spaces s ON s.id = r.space_id
			WHERE s.owner_id=$1`, sp.Owner).Scan(&doc.ID, &used); err != nil {
			return err
		}
		if used+int64(len(body)) > maxStorage {
			return errConflict("storage_full", "storage limit of 250 MB reached")
		}
		meta, _ := json.Marshal(docMeta{doc.Name, typ})
		sealedMeta, err := vault.SealJSON(sp.key, meta, sp.document("meta", doc.ID))
		if err != nil {
			return err
		}
		content, err := vault.Seal(sp.key, body, sp.document("content", doc.ID))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO documents(id, record_id, meta, content, size) VALUES ($1,$2,$3,$4,$5)`, doc.ID, record, sealedMeta, content, len(body))
		return err
	}); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, doc)
	return nil
}

// GET /api/documents/{id} – always a download, never rendered in our origin.
func (s *Server) downloadDocument(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var m docMeta
	var plain []byte
	if err := s.view(ctx, func(q querier) error {
		sp, id, err := s.documentSpace(ctx, q, principal(r), r.PathValue("id"), noLock)
		if err != nil {
			return err
		}
		var meta, sealed []byte
		if err := q.QueryRow(ctx, `SELECT meta, content FROM documents WHERE id=$1`, id).Scan(&meta, &sealed); err != nil {
			return err
		}
		if m, err = sp.openMeta(id, meta); err != nil {
			return err
		}
		plain, err = vault.Open(sp.key, sealed, sp.document("content", id))
		return err
	}); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", m.Type)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": m.Name}))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write(plain) //nolint:gosec // G705: attachment + nosniff + sandbox CSP, type limited to PDF/PNG/JPEG
	return nil
}

// documentSpace opens the space of the contract a document belongs to.
func (s *Server) documentSpace(ctx context.Context, q querier, p *Principal, id string, l lock) (space, string, error) {
	var record, docID string
	if err := q.QueryRow(ctx, `SELECT id::text, record_id::text FROM documents WHERE id=$1`, id).Scan(&docID, &record); err != nil {
		return space{}, "", err
	}
	sp, _, err := s.recordSpace(ctx, q, p, "contract", record, l)
	return sp, docID, err
}

// DELETE /api/documents/{id}
func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := s.inTx(ctx, func(tx pgx.Tx) error {
		_, id, err := s.documentSpace(ctx, tx, principal(r), r.PathValue("id"), forWrite)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM documents WHERE id=$1`, id)
		return err
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
