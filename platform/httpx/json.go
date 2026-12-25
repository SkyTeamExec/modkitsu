package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const maxBody = 1 << 20

// DecodeJSON strictly decodes a single JSON value of at most 1 MiB.
// On failure it writes the error response and returns false.
func DecodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var v, zero T
	// Read everything first so an oversized body is 413 even if it is also bad JSON.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			WriteProblem(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds 1 MiB")
		} else {
			WriteProblem(w, http.StatusBadRequest, "invalid_body", "could not read request body")
		}
		return zero, false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		WriteProblem(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON for this endpoint")
		return zero, false
	}
	if _, err := dec.Token(); err != io.EOF {
		WriteProblem(w, http.StatusBadRequest, "invalid_json", "unexpected data after JSON value")
		return zero, false
	}
	return v, true
}

// WriteJSON writes v as a JSON response.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	write(w, status, "application/json", v)
}

// WriteProblem writes an RFC 9457 problem response.
func WriteProblem(w http.ResponseWriter, status int, code, detail string) {
	write(w, status, "application/problem+json", struct {
		Title  string `json:"title"`
		Status int    `json:"status"`
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}{http.StatusText(status), status, code, detail})
}

func write(w http.ResponseWriter, status int, contentType string, v any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	// The status is already sent; an encode or client write error has no recovery here.
	_ = json.NewEncoder(w).Encode(v)
}
