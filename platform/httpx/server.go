// Package httpx holds the HTTP server and response helpers shared by all services.
package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/felixge/httpsnoop"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type drainKey struct{}

// Draining is closed when the server that handles ctx's request begins to shut down. An
// answer without an end must end then, or the shutdown waits for it in vain.
func Draining(ctx context.Context) <-chan struct{} {
	done, _ := ctx.Value(drainKey{}).(<-chan struct{})
	return done
}

// Run serves h on ln until ctx is cancelled, then waits up to shutdown for
// in-flight requests to finish. Every request is traced and logged.
func Run(ctx context.Context, ln net.Listener, h http.Handler, shutdown time.Duration) error {
	srv := &http.Server{
		BaseContext: func(net.Listener) context.Context {
			return context.WithValue(context.Background(), drainKey{}, ctx.Done())
		},
		Handler: otelhttp.NewHandler(logRequests(h), "http",
			otelhttp.WithFilter(func(r *http.Request) bool { return !isProbe(r) })),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdown)
	defer cancel()
	err := srv.Shutdown(sctx)
	if err != nil {
		_ = srv.Close() // drain deadline passed; drop what is left
	}
	if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}

func isProbe(r *http.Request) bool {
	return r.URL.Path == "/healthz" || r.URL.Path == "/readyz"
}

// logRequests logs the route pattern, never the URL or headers, which can carry secrets.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// otelhttp records who asks and the whole query; traces may go to somebody else's server.
		trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("url.query", ""),
			attribute.String("client.address", ""), attribute.String("user_agent.original", ""))
		m := httpsnoop.CaptureMetrics(next, w, r)
		// ServeMux sets r.Pattern while routing, so it is only known now.
		if r.Pattern != "" {
			trace.SpanFromContext(r.Context()).SetName(r.Pattern)
		}
		if isProbe(r) && m.Code < http.StatusBadRequest {
			return
		}
		slog.InfoContext(r.Context(), "request", "method", r.Method, "route", r.Pattern,
			"status", m.Code, "duration", m.Duration)
	})
}

// RegisterHealth adds /healthz (process is up) and /readyz (dependencies are up).
func RegisterHealth(mux *http.ServeMux, ready func(context.Context) error) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := ready(r.Context()); err != nil {
			slog.WarnContext(r.Context(), "readiness check failed", "error", err)
			WriteProblem(w, http.StatusServiceUnavailable, "not_ready", "service is not ready")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}
