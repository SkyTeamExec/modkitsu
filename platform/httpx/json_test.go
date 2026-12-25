package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"valid", `{"message":"hi"}`, 200, ""},
		{"malformed", `{"message":`, 400, "invalid_json"},
		{"unknown field", `{"message":"hi","x":1}`, 400, "invalid_json"},
		{"trailing data", `{"message":"hi"}{}`, 400, "invalid_json"},
		{"over 1 MiB", strings.Repeat("a", 1<<20+1), 413, "body_too_large"},
		{"over 1 MiB after value", `{"message":"hi"}` + strings.Repeat(" ", 1<<20), 413, "body_too_large"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/", strings.NewReader(c.body))
			v, ok := DecodeJSON[struct {
				Message string `json:"message"`
			}](w, r)
			if ok != (c.code == "") || w.Code != c.status {
				t.Fatalf("ok=%v status=%d, want status %d", ok, w.Code, c.status)
			}
			if ok {
				if v.Message != "hi" {
					t.Fatalf("message = %q", v.Message)
				}
				return
			}
			checkProblem(t, w, c.status, c.code)
		})
	}
}

func checkProblem(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content-type = %q", ct)
	}
	var p map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p["code"] != code || p["status"] != float64(status) || p["title"] != http.StatusText(status) {
		t.Fatalf("problem = %v", p)
	}
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	WriteJSON(w, 201, map[string]int{"a": 1})
	if w.Code != 201 || w.Header().Get("Content-Type") != "application/json" || strings.TrimSpace(w.Body.String()) != `{"a":1}` {
		t.Fatalf("%d %v %q", w.Code, w.Header(), w.Body)
	}
}
