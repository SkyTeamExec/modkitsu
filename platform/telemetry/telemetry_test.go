package telemetry_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/telemetry"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

// setup runs Setup with stdout redirected to a file and returns a reader of the log lines.
func setup(t *testing.T, endpoint string) func() []map[string]any {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = f
	shutdown, err := telemetry.Setup(context.Background(), "test", endpoint)
	os.Stdout = old
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = shutdown(ctx) // fails on purpose when the endpoint is unreachable
		_ = f.Close()
	})
	return func() []map[string]any {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		var lines []map[string]any
		for l := range strings.Lines(string(b)) {
			var m map[string]any
			if err := json.Unmarshal([]byte(l), &m); err != nil {
				t.Fatalf("not JSON: %q", l)
			}
			lines = append(lines, m)
		}
		return lines
	}
}

// serve runs h behind httpx.Run; stop waits for in-flight requests and their logs.
func serve(t *testing.T, h http.Handler) (url string, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	// Shutdown treats a never-used connection as idle only after 5s, so allow more.
	go func() { done <- httpx.Run(ctx, ln, h, 10*time.Second) }()
	return "http://" + ln.Addr().String(), func() {
		http.DefaultClient.CloseIdleConnections()
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func record() *tracetest.SpanRecorder {
	rec := tracetest.NewSpanRecorder()
	otel.GetTracerProvider().(*sdktrace.TracerProvider).RegisterSpanProcessor(rec)
	return rec
}

func do(t *testing.T, req *http.Request) {
	t.Helper()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestSetupWithoutEndpoint(t *testing.T) {
	for _, endpoint := range []string{"", "http://127.0.0.1:1"} {
		logs := setup(t, endpoint)
		slog.With("a", "b").Info("hello")
		got := logs()
		if len(got) != 1 || got[0]["msg"] != "hello" || got[0]["a"] != "b" {
			t.Fatalf("endpoint %q: logs = %v", endpoint, got)
		}
	}
	if _, err := telemetry.Setup(context.Background(), "test", "otel:4318"); err == nil {
		t.Fatal("endpoint without scheme must fail")
	}
}

// Services such as Grafana Cloud want to know who sends.
func TestHeadersOfTheEnvironmentAreSent(t *testing.T) {
	got := make(chan string, 100)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got <- r.URL.Path + " " + r.Header.Get("Authorization")
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Basic%20MTIzOnRva2Vu==")
	shutdown, err := telemetry.Setup(t.Context(), "test", collector.URL+"/otlp")
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(t.Context(), "work")
	span.End()
	slog.Info("something to send")
	if err := shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	close(got)
	seen := map[string]bool{}
	for g := range got {
		seen[g] = true
	}
	for _, signal := range []string{"traces", "logs"} {
		if !seen["/otlp/v1/"+signal+" Basic MTIzOnRva2Vu=="] {
			t.Errorf("%s without the header: %v", signal, seen)
		}
	}
}

func TestLogsDoNotLeak(t *testing.T) {
	logs := setup(t, "")
	rec := record()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	url, stop := serve(t, mux)
	req, err := http.NewRequest("POST", url+"/v1/things/42?token=s3cretquery", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer s3cretauth")
	req.Header.Set("Cookie", "session=s3cretcookie")
	do(t, req)
	stop()

	got := logs()
	i := slices.IndexFunc(got, func(m map[string]any) bool { return m["msg"] == "request" })
	if i < 0 {
		t.Fatalf("no request log in %v", got)
	}
	l := got[i]
	traceID, _ := l["trace_id"].(string)
	if l["method"] != "POST" || l["route"] != "POST /v1/things/{id}" || l["status"] != float64(201) ||
		l["duration"] == nil || len(traceID) != 32 {
		t.Fatalf("request log = %v", l)
	}
	all, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(all), "s3cret") {
		t.Fatalf("logs leak: %s", all)
	}
	for _, s := range rec.Ended() {
		for _, a := range s.Attributes() {
			if strings.Contains(a.Value.String(), "s3cret") {
				t.Fatalf("span %q leaks %s", s.Name(), a.Key)
			}
		}
	}
}

const subject = "test.thing.created.v1"

func TestTraceCrossesOutbox(t *testing.T) {
	setup(t, "")
	rec := record()
	reader := metric.NewManualReader()
	otel.SetMeterProvider(metric.NewMeterProvider(metric.WithReader(reader)))
	ctx := context.Background()

	dbURL := testkit.Postgres(t)
	schema, err := os.ReadFile("../event/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{"00001_init.sql": {Data: append([]byte("-- +goose Up\n"), schema...)}}
	if err := db.Migrate(ctx, dbURL, m); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	natsURL, _, _ := testkit.NATS(t)
	nc, js, err := event.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	if err := event.EnsureStreams(ctx, js, []string{subject}); err != nil {
		t.Fatal(err)
	}

	loops, cancel := context.WithCancel(ctx)
	done := make(chan error, 2)
	go func() { done <- event.RunRelay(loops, pool, js) }()
	go func() {
		done <- event.Consume(loops, pool, js, "tester", subject, func(context.Context, pgx.Tx, event.Envelope) error { return nil })
	}()
	t.Cleanup(func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/things", func(w http.ResponseWriter, r *http.Request) {
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			_, err := event.Enqueue(r.Context(), tx, subject, nil)
			return err
		})
		if err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
	})
	url, stop := serve(t, mux)
	req, err := http.NewRequest("POST", url+"/v1/things", nil)
	if err != nil {
		t.Fatal(err)
	}
	do(t, req)
	stop()

	want := []string{"POST /v1/things", "publish " + subject, "consume " + subject}
	spans := map[string]sdktrace.ReadOnlySpan{}
	for end := time.Now().Add(15 * time.Second); len(spans) < len(want); time.Sleep(20 * time.Millisecond) {
		for _, s := range rec.Ended() {
			if slices.Contains(want, s.Name()) {
				spans[s.Name()] = s
			}
		}
		if time.Now().After(end) {
			t.Fatalf("got only %v", spans)
		}
	}
	server, publish, consume := spans[want[0]], spans[want[1]], spans[want[2]]
	id := server.SpanContext().TraceID()
	if publish.SpanContext().TraceID() != id || consume.SpanContext().TraceID() != id {
		t.Fatal("trace ids differ")
	}
	if consume.Parent().SpanID() != publish.SpanContext().SpanID() {
		t.Fatal("consume must be a child of publish")
	}
	if !slices.ContainsFunc(rec.Ended(), func(s sdktrace.ReadOnlySpan) bool {
		return s.SpanContext().TraceID() == id && strings.Contains(s.Name(), "INSERT")
	}) {
		t.Fatal("no database span in the trace")
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, sm := range rm.ScopeMetrics {
		for _, met := range sm.Metrics {
			names = append(names, met.Name)
		}
	}
	for _, want := range []string{"outbox_pending", "outbox_oldest_pending_seconds"} {
		if !slices.Contains(names, want) {
			t.Fatalf("%s not reported: %v", want, names)
		}
	}
}

// Probes and the background polling of the database would otherwise drown real traces.
func TestProbesAndPollingAreNotRecorded(t *testing.T) {
	logs := setup(t, "")
	rec := record()
	var ready error
	mux := http.NewServeMux()
	httpx.RegisterHealth(mux, func(ctx context.Context) error {
		_, s := otel.Tracer("t").Start(ctx, "ping", trace.WithSpanKind(trace.SpanKindClient))
		s.End()
		return ready
	})
	url, stop := serve(t, mux)
	get := func(path string) {
		res, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	get("/healthz")
	get("/readyz")
	if n := len(rec.Ended()); n != 0 {
		t.Errorf("%d spans from healthy probes", n)
	}
	ready = errors.New("down")
	get("/readyz")
	stop()
	var routes []any
	for _, l := range logs() {
		if l["msg"] == "request" {
			routes = append(routes, l["status"])
		}
	}
	if !slices.Equal(routes, []any{float64(503)}) {
		t.Errorf("logged statuses %v, want only the failed probe", routes)
	}
}
