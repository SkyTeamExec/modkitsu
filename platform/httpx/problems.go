package httpx

import "net/http"

// Problems serves mux, replacing its plain text 404 and 405 with problem+json.
func Problems(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern == "" {
			// Run the built-in handler only to learn its status and Allow header.
			d := &discard{header: w.Header()}
			h.ServeHTTP(d, r)
			switch d.status {
			case http.StatusNotFound:
				WriteProblem(w, d.status, "not_found", "no such resource")
				return
			case http.StatusMethodNotAllowed:
				WriteProblem(w, d.status, "method_not_allowed", "method not allowed for this resource")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// discard records the status of a response and drops its body.
type discard struct {
	header http.Header
	status int
}

func (d *discard) Header() http.Header         { return d.header }
func (d *discard) WriteHeader(status int)      { d.status = status }
func (d *discard) Write(b []byte) (int, error) { return len(b), nil }
