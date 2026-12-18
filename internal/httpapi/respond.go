package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"coverstack/internal/planner"
)

// apiError is rendered as {"error": code, "message": msg}. Codes are stable
// and translated in the UI; messages are English fallbacks.
type apiError struct {
	Status  int
	Code    string
	Message string
	Field   string // set for validation errors
}

func (e *apiError) Error() string { return e.Message }

func errBad(code, msg string) error {
	return &apiError{Status: http.StatusBadRequest, Code: code, Message: msg}
}
func errNotFound() error {
	return &apiError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
}
func errForbidden() error {
	return &apiError{Status: http.StatusForbidden, Code: "forbidden", Message: "insufficient permissions"}
}
func errConflict(code, msg string) error {
	return &apiError{Status: http.StatusConflict, Code: code, Message: msg}
}
func errAuth(code, msg string) error {
	return &apiError{Status: http.StatusUnauthorized, Code: code, Message: msg}
}

var errRate = &apiError{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "too many attempts, please wait"}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apiError
	var pe *pgconn.PgError
	var inv *planner.Invalid
	switch {
	case errors.As(err, &ae):
	case errors.As(err, &inv):
		ae = &apiError{Status: http.StatusBadRequest, Code: "invalid_value", Message: inv.Error(), Field: inv.Field}
	case errors.Is(err, pgx.ErrNoRows):
		_ = errors.As(errNotFound(), &ae)
	case errors.As(err, &pe) && pe.Code == "23505":
		ae = &apiError{Status: http.StatusConflict, Code: "duplicate", Message: "an entry with these values already exists"}
	case errors.As(err, &pe) && (pe.Code == "23503"):
		ae = &apiError{Status: http.StatusConflict, Code: "in_use", Message: "the entry is still referenced"}
	case errors.As(err, &pe) && (pe.Code == "23514" || pe.Code == "22P02" || pe.Code == "22007" || pe.Code == "22008"):
		ae = &apiError{Status: http.StatusBadRequest, Code: "invalid_value", Message: "a value is invalid"}
	case errors.Is(err, context.Canceled):
		return
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		ae = &apiError{Status: http.StatusInternalServerError, Code: "internal", Message: "internal error"}
	}
	body := map[string]string{"error": ae.Code, "message": ae.Message}
	if ae.Field != "" {
		body["field"] = ae.Field
	}
	writeJSON(w, ae.Status, body)
}

// decode reads a JSON body (max 1 MiB unless the route set a larger limit),
// rejecting unknown fields and non-JSON content types.
func decode(r *http.Request, v any) error {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		return &apiError{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Content-Type must be application/json"}
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return &apiError{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "request body too large"}
		}
		return errBad("invalid_json", "invalid JSON: "+strings.TrimPrefix(err.Error(), "json: "))
	}
	if dec.More() {
		return errBad("invalid_json", "trailing data")
	}
	_, _ = io.Copy(io.Discard, r.Body)
	return nil
}
