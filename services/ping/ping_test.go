package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/config"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

type app struct {
	url  string
	pool *pgxpool.Pool
}

// start migrates a fresh database and runs the whole service, as `ping serve` does.
func start(t *testing.T, natsURL string) app {
	t.Helper()
	cfg := config.Config{ServiceName: "ping", DatabaseURL: testkit.Postgres(t), NATSURL: natsURL, ShutdownTimeout: 5 * time.Second}
	owner := cfg.DatabaseURL
	runtime := testkit.AsRole(t, owner)
	cfg.DatabaseRole = testkit.Role
	ctx, cancel := context.WithCancel(context.Background())
	if err := service.Migrate(ctx, cfg, definition); err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL = runtime
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- service.Serve(ctx, cfg, ln, definition) }()
	t.Cleanup(func() {
		// A connection that was opened and never used would hold the server up for five seconds.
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
	pool, err := db.Open(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return app{"http://" + ln.Addr().String(), pool}
}

type response struct {
	status      int
	contentType string
	ID          string     `json:"id"`
	Message     string     `json:"message"`
	ProcessedAt *time.Time `json:"processed_at"`
	Code        string     `json:"code"`
}

// do may be called from any goroutine.
func (a app) do(t *testing.T, method, path, key, body string) response {
	t.Helper()
	req, err := http.NewRequest(method, a.url+path, strings.NewReader(body))
	if err != nil {
		t.Error(err)
		return response{}
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return response{}
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Error(err)
	}
	r := response{status: res.StatusCode, contentType: res.Header.Get("Content-Type")}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Errorf("%s %s: not JSON: %q", method, path, b)
	}
	return r
}

func (a app) count(t *testing.T, table string) (n int) {
	t.Helper()
	if err := a.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (a app) waitProcessed(t *testing.T, id string, d time.Duration) {
	t.Helper()
	for end := time.Now().Add(d); a.do(t, "GET", "/v1/pings/"+id, "", "").ProcessedAt == nil; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("ping was not processed")
		}
	}
}

func TestPings(t *testing.T) {
	natsURL, _, _ := testkit.NATS(t)
	a := start(t, natsURL)

	created := a.do(t, "POST", "/v1/pings", "k1", `{"message":"hi"}`)
	if created.status != 201 || created.ID == "" || created.Message != "hi" {
		t.Fatalf("create = %+v", created)
	}
	if r := a.do(t, "POST", "/v1/pings", "k1", `{"message":"hi"}`); r.status != 200 || r.ID != created.ID {
		t.Errorf("replay = %+v", r)
	}
	if n := a.count(t, "outbox"); n != 1 {
		t.Errorf("outbox has %d rows after a replay", n)
	}
	if r := a.do(t, "GET", "/v1/pings/"+created.ID, "", ""); r.status != 200 || r.Message != "hi" {
		t.Errorf("get = %+v", r)
	}
	if r := a.do(t, "POST", "/v1/pings", "", `{"message":"`+strings.Repeat("é", 200)+`"}`); r.status != 201 {
		t.Errorf("200 characters = %+v", r)
	}

	for name, c := range map[string]struct {
		method, path, key, body string
		status                  int
		code                    string
	}{
		"same key, other message": {"POST", "/v1/pings", "k1", `{"message":"bye"}`, 409, "idempotency_conflict"},
		"empty message":           {"POST", "/v1/pings", "", `{"message":""}`, 422, "invalid_message"},
		"null body":               {"POST", "/v1/pings", "", `null`, 422, "invalid_message"},
		"too long":                {"POST", "/v1/pings", "", `{"message":"` + strings.Repeat("a", 201) + `"}`, 422, "invalid_message"},
		"NUL":                     {"POST", "/v1/pings", "", `{"message":"a\u0000b"}`, 422, "invalid_message"},
		"key too long":            {"POST", "/v1/pings", strings.Repeat("k", 201), `{"message":"hi"}`, 422, "invalid_idempotency_key"},
		"key not UTF-8":           {"POST", "/v1/pings", "\xff", `{"message":"hi"}`, 422, "invalid_idempotency_key"},
		"broken JSON":             {"POST", "/v1/pings", "", `{`, 400, "invalid_json"},
		"unknown ID":              {"GET", "/v1/pings/01900000-0000-7000-8000-000000000000", "", "", 404, "not_found"},
		"not a UUID":              {"GET", "/v1/pings/abc", "", "", 404, "not_found"},
		"unknown route":           {"GET", "/v1/nope", "", "", 404, "not_found"},
		"wrong method":            {"DELETE", "/v1/pings", "", "", 405, "method_not_allowed"},
	} {
		r := a.do(t, c.method, c.path, c.key, c.body)
		if r.status != c.status || r.Code != c.code || r.contentType != "application/problem+json" {
			t.Errorf("%s = %+v", name, r)
		}
	}
	if n := a.count(t, "pings"); n != 2 {
		t.Errorf("rejected requests stored rows: %d", n)
	}
}

func TestConcurrentIdempotentPost(t *testing.T) {
	natsURL, _, _ := testkit.NATS(t)
	a := start(t, natsURL)

	results := make(chan response)
	for range 20 {
		go func() { results <- a.do(t, "POST", "/v1/pings", "same", `{"message":"hi"}`) }()
	}
	statuses, ids := map[int]int{}, map[string]bool{}
	for range 20 {
		r := <-results
		statuses[r.status]++
		ids[r.ID] = true
	}
	if statuses[201] != 1 || statuses[200] != 19 || len(ids) != 1 {
		t.Errorf("statuses %v, ids %v", statuses, ids)
	}
	if p, o := a.count(t, "pings"), a.count(t, "outbox"); p != 1 || o != 1 {
		t.Errorf("pings=%d outbox=%d", p, o)
	}
}

func TestPingIsProcessed(t *testing.T) {
	natsURL, _, _ := testkit.NATS(t)
	a := start(t, natsURL)
	a.waitProcessed(t, a.do(t, "POST", "/v1/pings", "", `{"message":"hi"}`).ID, 5*time.Second)
}

func TestBootsAndAcceptsPingsWhileNATSIsDown(t *testing.T) {
	natsURL, stop, up := testkit.NATS(t)
	stop()
	a := start(t, natsURL)
	if r := a.do(t, "GET", "/readyz", "", ""); r.status != 200 {
		t.Errorf("readyz = %+v", r)
	}
	r := a.do(t, "POST", "/v1/pings", "", `{"message":"hi"}`)
	if r.status != 201 {
		t.Fatalf("create = %+v", r)
	}
	time.Sleep(time.Second)
	up()
	a.waitProcessed(t, r.ID, 30*time.Second)
}
