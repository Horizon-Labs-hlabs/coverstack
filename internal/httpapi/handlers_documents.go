package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"coverstack/internal/vault"
)

const maxStorage = 250 << 20 // per user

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

func docContext(userID, part, id string) string { return "document:" + userID + ":" + part + ":" + id }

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
	p := principal(r)
	type row struct {
		ID        string
		Meta      []byte
		Size      int
		CreatedAt time.Time
	}
	rows, err := list[row](r.Context(), s.db, `SELECT id::text, meta, size, created_at FROM documents WHERE record_id=$1 AND user_id=$2 ORDER BY id`, r.PathValue("id"), p.UserID)
	if err != nil {
		return err
	}
	out := make([]document, 0, len(rows))
	for _, x := range rows {
		m, err := s.openMeta(p, x.ID, x.Meta)
		if err != nil {
			return err
		}
		out = append(out, document{x.ID, m.Name, m.Type, x.Size, x.CreatedAt})
	}
	writeJSON(w, 200, out)
	return nil
}

func (s *Server) openMeta(p *Principal, id string, sealed []byte) (m docMeta, err error) {
	plain, err := vault.Open(p.dek, sealed, docContext(p.UserID, "meta", id))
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
	var id, record string
	var used int64
	if err := s.db.QueryRow(ctx, `SELECT uuidv7()::text, r.id::text, (SELECT COALESCE(sum(size), 0) FROM documents WHERE user_id=$2)
		FROM records r WHERE r.id=$1 AND r.user_id=$2 AND r.kind='contract'`, r.PathValue("id"), p.UserID).Scan(&id, &record, &used); err != nil {
		return err
	}
	if used+int64(len(body)) > maxStorage {
		return errConflict("storage_full", "storage limit of 250 MB reached")
	}
	doc := document{ID: id, Name: cleanFilename(name), Type: typ, Size: len(body), CreatedAt: s.now()}
	meta, _ := json.Marshal(docMeta{doc.Name, typ})
	sealedMeta, err := vault.SealJSON(p.dek, meta, docContext(p.UserID, "meta", id))
	if err != nil {
		return err
	}
	content, err := vault.Seal(p.dek, body, docContext(p.UserID, "content", id))
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO documents(id, user_id, record_id, meta, content, size) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, p.UserID, record, sealedMeta, content, len(body)); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, doc)
	return nil
}

// GET /api/documents/{id} – always a download, never rendered in our origin.
func (s *Server) downloadDocument(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	var id string
	var meta, sealed []byte
	if err := s.db.QueryRow(r.Context(), `SELECT id::text, meta, content FROM documents WHERE id=$1 AND user_id=$2`, r.PathValue("id"), p.UserID).Scan(&id, &meta, &sealed); err != nil {
		return err
	}
	m, err := s.openMeta(p, id, meta)
	if err != nil {
		return err
	}
	plain, err := vault.Open(p.dek, sealed, docContext(p.UserID, "content", id))
	if err != nil {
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

// DELETE /api/documents/{id}
func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.db.Exec(r.Context(), `DELETE FROM documents WHERE id=$1 AND user_id=$2`, r.PathValue("id"), principal(r).UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound()
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
