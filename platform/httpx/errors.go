package httpx

import (
	"errors"
	"log/slog"
	"net/http"
	"unicode/utf8"
)

// Error is a problem a handler can return; see Handle.
type Error struct {
	Status       int
	Code, Detail string
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

// Common errors. NotFound is also the answer for things the caller may not know exist.
var (
	ErrNotFound  = &Error{http.StatusNotFound, "not_found", "no such resource"}
	ErrForbidden = &Error{http.StatusForbidden, "forbidden", "your role does not allow this"}
)

// Invalid is a 422.
func Invalid(code, detail string) *Error { return &Error{http.StatusUnprocessableEntity, code, detail} }

// Conflict is a 409.
func Conflict(code, detail string) *Error { return &Error{http.StatusConflict, code, detail} }

// Handle writes the error h returns. Anything that is not an *Error is logged
// and answered with a 500 that reveals nothing.
func Handle(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err == nil {
			return
		}
		if e, ok := errors.AsType[*Error](err); ok {
			WriteProblem(w, e.Status, e.Code, e.Detail)
			return
		}
		slog.ErrorContext(r.Context(), "request failed", "error", err)
		WriteProblem(w, http.StatusInternalServerError, "internal_error", "something went wrong")
	}
}

// IdempotencyKey returns the optional Idempotency-Key header.
func IdempotencyKey(r *http.Request) (string, error) {
	key := r.Header.Get("Idempotency-Key")
	if !utf8.ValidString(key) || utf8.RuneCountInString(key) > 200 {
		return "", Invalid("invalid_idempotency_key", "Idempotency-Key must be at most 200 characters of UTF-8")
	}
	return key, nil
}
