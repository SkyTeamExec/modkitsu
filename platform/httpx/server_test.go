package httpx

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRunDrainsInFlightRequests(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, ln, h, 5*time.Second) }()

	status := make(chan int, 1)
	go func() {
		res, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			t.Error(err)
			status <- 0
			return
		}
		_ = res.Body.Close()
		status <- res.StatusCode
	}()
	<-started
	cancel()

	time.Sleep(50 * time.Millisecond)
	if c, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		_ = c.Close()
		t.Error("new connection accepted during shutdown")
	}
	if got := <-status; got != 200 {
		t.Errorf("in-flight status = %d", got)
	}
	if err := <-done; err != nil {
		t.Errorf("Run = %v", err)
	}
}

func TestHealth(t *testing.T) {
	var readyErr error
	mux := http.NewServeMux()
	RegisterHealth(mux, func(context.Context) error { return readyErr })
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if get("/healthz").Code != 200 || get("/readyz").Code != 200 {
		t.Fatal("want 200 when ready")
	}
	readyErr = errors.New("password=hunter2")
	if get("/healthz").Code != 200 {
		t.Fatal("healthz must stay 200")
	}
	w := get("/readyz")
	if w.Code != 503 || strings.Contains(w.Body.String(), "hunter2") {
		t.Fatalf("readyz = %d %q", w.Code, w.Body)
	}
}

func TestProblemsForUnroutedRequests(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/things/{id}", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, 200, r.PathValue("id"))
	})
	h := Problems(mux)
	for _, c := range []struct {
		method, path string
		status       int
		contentType  string
	}{
		{"GET", "/v1/things/1", 200, "application/json"},
		{"GET", "/nope", 404, "application/problem+json"},
		{"DELETE", "/v1/things/1", 405, "application/problem+json"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		if w.Code != c.status || w.Header().Get("Content-Type") != c.contentType {
			t.Errorf("%s %s = %d %q %s", c.method, c.path, w.Code, w.Header().Get("Content-Type"), w.Body)
		}
		if c.status == 405 && !strings.Contains(w.Header().Get("Allow"), "GET") {
			t.Errorf("Allow = %q", w.Header().Get("Allow"))
		}
	}
}

// Traces leave the site: they must not tell who the visitor is.
func TestTracesDoNotNameTheVisitor(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	before := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	defer otel.SetTracerProvider(before)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, ln, http.NotFoundHandler(), 5*time.Second) }()
	req, _ := http.NewRequest("GET", "http://"+ln.Addr().String()+"/v1/me?code=secret-code", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	req.Header.Set("User-Agent", "visitor-browser")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(spans.Ended()) != 1 {
		t.Fatalf("%d spans", len(spans.Ended()))
	}
	for _, a := range spans.Ended()[0].Attributes() {
		for _, private := range []string{"203.0.113.7", "visitor-browser", "secret-code"} {
			if strings.Contains(a.Value.String(), private) {
				t.Errorf("%s = %s", a.Key, a.Value.String())
			}
		}
	}
}
