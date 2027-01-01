// Package svctest runs a whole service for its tests, with a fake identity.
package svctest

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"

	"github.com/UnknowUser0/modkitsu/platform/config"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

// Running is a service started for a test.
type Running struct {
	URL, GRPCAddr, NATSURL string
	Pool                   *pgxpool.Pool // of the owner, to set up and inspect
	App                    *pgxpool.Pool // of the runtime role the service runs as
}

// Service migrates a fresh database and runs def, as "<name> serve" does: with a
// role that does not own the schema.
func Service(t *testing.T, def service.Service) Running {
	t.Helper()
	natsURL, _, _ := testkit.NATS(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	grpcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	grpcAddr := grpcLn.Addr().String()
	t.Cleanup(func() { _ = grpcLn.Close() }) // for services without gRPC
	def.GRPCListener = grpcLn
	cfg := config.Config{ServiceName: def.Name, DatabaseURL: testkit.Postgres(t), NATSURL: natsURL,
		GRPCAddr: grpcAddr, ShutdownTimeout: 5 * time.Second}
	owner := cfg.DatabaseURL
	app := testkit.AsRole(t, owner)
	cfg.DatabaseRole = testkit.Role
	ctx, cancel := context.WithCancel(context.Background())
	if err := service.Migrate(ctx, cfg, def); err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL = app
	done := make(chan error, 1)
	go func() { done <- service.Serve(ctx, cfg, ln, def) }()
	t.Cleanup(func() {
		// A connection the client dialled and never used counts as busy for 5 seconds, which is the
		// whole time a service gets to stop.
		http.DefaultClient.CloseIdleConnections()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("serve: %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("service did not stop")
		}
	})
	Listening(t, "http://"+ln.Addr().String())
	open := func(url string) *pgxpool.Pool {
		pool, err := db.Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	return Running{"http://" + ln.Addr().String(), grpcAddr, natsURL, open(owner), open(app)}
}

// Listening returns once a service answers. Serve opens its gRPC listener before
// it answers HTTP, so a test can dial either afterwards.
func Listening(t *testing.T, url string) {
	t.Helper()
	res, err := (&http.Client{Timeout: 20 * time.Second}).Get(url + "/healthz")
	if err != nil {
		t.Fatalf("service did not start: %v", err)
	}
	_ = res.Body.Close()
}

// Publish delivers an event to a running service as its producer would.
func (r Running) Publish(t *testing.T, subject string, data any) {
	t.Helper()
	r.PublishAt(t, subject, time.Now().UTC(), data)
}

// PublishAt is Publish for an event that happened at some other time: late and
// reordered delivery.
func (r Running) PublishAt(t *testing.T, subject string, at time.Time, data any) {
	t.Helper()
	nc, js, err := event.Connect(r.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	msg, _ := json.Marshal(event.Envelope{ID: uuid.New(), Type: subject, OccurredAt: at, Data: raw})
	Eventually(t, "publish "+subject, func() bool {
		_, err := js.Publish(context.Background(), subject, msg)
		return err == nil
	})
}

// Exec runs SQL against the database of the service.
func (r Running) Exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := r.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// Str returns the single text column a query selects.
func (r Running) Str(t *testing.T, sql string, args ...any) (s string) {
	t.Helper()
	if err := r.Pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Eventually polls until ok, which event consumers need.
func Eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// Documented fails unless the OpenAPI file has every "METHOD /path" pattern.
func Documented(t *testing.T, patterns ...string) {
	t.Helper()
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, p := range append([]string{"GET /healthz", "GET /readyz"}, patterns...) {
		method, path, _ := strings.Cut(p, " ")
		if doc.Paths[path][strings.ToLower(method)] == nil {
			t.Errorf("api/openapi.yaml lacks %s", p)
		}
	}
}
