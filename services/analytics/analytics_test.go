package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

const token = "test-ingest-token-of-enough-length"

type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	project, member string
}

func (f *fakeCatalog) GetProjectAccess(_ context.Context, r *catalogv1.GetProjectAccessRequest) (*catalogv1.ProjectAccess, error) {
	if r.ProjectId != f.project {
		return nil, status.Error(codes.NotFound, "no")
	}
	out := &catalogv1.ProjectAccess{}
	if r.UserId == f.member {
		out.Role = "viewer"
	}
	return out, nil
}

type app struct {
	svctest.Running
	def     service.Service
	catalog *fakeCatalog
}

func start(t *testing.T) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	catalog := &fakeCatalog{project: uuid.NewString()}
	grpcAddr := svctest.GRPC(t, func(s *grpc.Server) { catalogv1.RegisterCatalogServiceServer(s, catalog) })
	def, err := newService(settings{
		Env:           auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000, TrustedHops: 1},
		CatalogAddr:   grpcAddr,
		ClickHouseURL: testkit.ClickHouse(t), ClickHouseUser: "test", ClickHousePassword: "test", ClickHouseDB: "modkitsu",
		IngestToken: token, CloseAfter: time.Hour, Tick: 200 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return app{svctest.Service(t, def), def, catalog}
}

// send publishes a download event; the same id is the same event.
func (a app) send(t *testing.T, id uuid.UUID, at time.Time, project, version uuid.UUID, visitor string) {
	t.Helper()
	nc, js, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	data, _ := json.Marshal(map[string]any{"project_id": project, "version_id": version, "visitor_hash": visitor, "country": "ID", "source": "web"})
	msg, _ := json.Marshal(event.Envelope{ID: id, Type: downloadRecorded, OccurredAt: at, Data: data})
	svctest.Eventually(t, "publish", func() bool {
		_, err := js.Publish(context.Background(), downloadRecorded, msg)
		return err == nil
	})
}

func (a app) view(t *testing.T, project, ip, agent string, status int) {
	t.Helper()
	got := svctest.Do(t, nil, "POST", a.URL+"/v1/views", `{"project_id":"`+project+`"}`,
		"Authorization", "Bearer "+token, "X-Forwarded-For", ip, "User-Agent", agent)
	if got.Status != status {
		t.Fatalf("view: %d %s", got.Status, got.Raw)
	}
}

func (a app) close(t *testing.T, days ...time.Time) {
	t.Helper()
	var args []string
	for _, d := range days {
		args = append(args, d.Format(time.DateOnly))
	}
	if err := a.def.Commands["close"](context.Background(), a.Pool, args); err != nil {
		t.Fatal(err)
	}
}

// stats is "downloads/views" of a project on a closed day, or "open".
func (a app) stats(t *testing.T, project any, day time.Time) string {
	t.Helper()
	return a.Str(t, `SELECT CASE WHEN EXISTS (SELECT 1 FROM closed_days WHERE day = $2) THEN
		coalesce((SELECT downloads || '/' || views FROM daily_stats WHERE project_id = $1 AND day = $2), '0/0') ELSE 'open' END`, project, day)
}

func (a app) received(t *testing.T, events int) {
	t.Helper()
	svctest.Eventually(t, "events to be handled", func() bool {
		return a.Str(t, "SELECT (count(*) >= $1)::text FROM processed_events", events) == "true"
	})
}

const browser = "Mozilla/5.0 Firefox/140.0"

// A day must not close by itself while its downloads still wait in the stream,
// as after an outage longer than CloseAfter.
func TestNoCloseBeforeTheConsumerCaughtUp(t *testing.T) {
	a := start(t)
	ctx := context.Background()
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3)
	p, v := uuid.MustParse(a.catalog.project), uuid.New()
	svctest.Eventually(t, "the service to start counting", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM started") == "1"
	})
	// Holding this table keeps the consumer from finishing its events.
	lock, err := a.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(ctx) }()
	if _, err := lock.Exec(ctx, "LOCK TABLE processed_events IN EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	a.send(t, uuid.New(), day.Add(time.Hour), p, v, "alice")
	a.send(t, uuid.New(), day.Add(time.Hour), p, v, "bob")
	a.Exec(t, "UPDATE started SET day = $1", day)
	time.Sleep(8 * time.Second) // days are looked at every 30 ticks of 200 ms
	if got := a.stats(t, p, day); got != "open" {
		t.Fatalf("closed with events still in the stream: %s", got)
	}
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	svctest.Eventually(t, "the day to close", func() bool { return a.stats(t, p, day) != "open" })
	if got := a.stats(t, p, day); got != "2/0" {
		t.Fatalf("closed: %s", got)
	}
}

func TestCountingAndClosing(t *testing.T) {
	a := start(t)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	day := today.AddDate(0, 0, -3)
	noon := day.Add(12 * time.Hour)
	p, v1, v2 := uuid.MustParse(a.catalog.project), uuid.New(), uuid.New()

	twice := uuid.New()
	a.send(t, twice, noon, p, v1, "alice")
	a.send(t, twice, noon, p, v1, "alice")                      // the same event, delivered twice
	a.send(t, uuid.New(), noon.Add(-time.Hour), p, v1, "alice") // the same download again, out of order
	a.send(t, uuid.New(), noon, p, v1, "bob")
	a.send(t, uuid.New(), noon, p, v2, "alice")
	a.send(t, uuid.New(), noon.AddDate(0, 0, 1), p, v1, "carol") // another day
	a.received(t, 5)
	if got := a.stats(t, p, day); got != "open" {
		t.Fatalf("before closing: %s", got)
	}
	a.close(t, day)
	if got := a.stats(t, p, day); got != "3/0" {
		t.Fatalf("closed: %s", got)
	}
	// A day is final: what arrives late is kept but not counted.
	a.send(t, uuid.New(), noon, p, v1, "dave")
	a.received(t, 6)
	a.close(t, day)
	if got := a.stats(t, p, day); got != "3/0" {
		t.Fatalf("closed twice: %s", got)
	}
	announced := a.Str(t, "SELECT string_agg(payload->>'data', ' ') FROM outbox WHERE subject = $1", dayClosed)
	if strings.Count(announced, day.Format(time.DateOnly)) != 1 || !strings.Contains(announced, `"downloads": 3`) {
		t.Fatalf("announced: %s", announced)
	}

	// Views: once per visitor and project a day; bots and strangers do not count.
	a.view(t, p.String(), "203.0.113.7", browser, 204)
	a.view(t, p.String(), "203.0.113.7", browser, 204)
	a.view(t, p.String(), "203.0.113.7", "another browser", 204)
	a.view(t, p.String(), "203.0.113.8", browser, 204)
	a.view(t, p.String(), "203.0.113.9", "Googlebot/2.1", 204)
	a.view(t, "not-an-id", "203.0.113.10", browser, 422)
	svctest.Want(t, nil, "POST", a.URL+"/v1/views", `{"project_id":"`+p.String()+`"}`, 401, "")
	svctest.Want(t, nil, "POST", a.URL+"/v1/views", `{"project_id":"`+p.String()+`"}`, 401, "", "Authorization", "Bearer no")
	a.close(t, today)
	if got := a.stats(t, p, today); got != "0/2" {
		t.Fatalf("views: %s", got)
	}
	// The address is nowhere.
	for _, table := range []string{"pending_events", "daily_stats", "outbox", "processed_events"} {
		if got := a.Str(t, "SELECT coalesce(string_agg(t::text, ''), '') FROM "+table+" t"); strings.Contains(got, "203.0.113") {
			t.Fatalf("%s holds an address: %s", table, got)
		}
	}

	member, stranger := svctest.NewCaller(auth.RoleUser), svctest.NewCaller(auth.RoleUser)
	a.catalog.member = member.ID.String()
	path := a.URL + "/v1/projects/" + p.String() + "/stats"
	svctest.Want(t, nil, "GET", path, "", 401, "")
	svctest.Want(t, &stranger, "GET", path, "", 404, "")
	r := svctest.Want(t, &member, "GET", path, "", 200, "")
	totals := r.Body["totals"].(map[string]any)
	if totals["downloads"] != 3.0 || totals["views"] != 2.0 || len(r.Body["items"].([]any)) != 2 {
		t.Fatalf("stats: %s", r.Raw)
	}
}

// A visitor who opens very many projects in a day is a crawler.
func TestBurst(t *testing.T) {
	a := start(t)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	first := uuid.New()
	a.view(t, first.String(), "198.51.100.1", browser, 204)
	a.view(t, first.String(), "198.51.100.2", browser, 204)
	for range maxViewed {
		a.view(t, uuid.NewString(), "198.51.100.1", browser, 204)
	}
	a.close(t, today)
	if got := a.stats(t, first, today); got != "0/1" {
		t.Fatalf("crawler counted: %s", got)
	}
}

// Days close by themselves once CloseAfter has passed, each of them once.
func TestDaysCloseByThemselves(t *testing.T) {
	a := start(t)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	svctest.Eventually(t, "the first day to be noted", func() bool { return a.Str(t, "SELECT count(*)::text FROM started") == "1" })
	a.Exec(t, "UPDATE started SET day = $1", today.AddDate(0, 0, -3))
	want := today.AddDate(0, 0, -1)
	if time.Since(today) < time.Hour {
		want = want.AddDate(0, 0, -1)
	}
	svctest.Eventually(t, "the past days to close", func() bool {
		return a.Str(t, "SELECT coalesce(max(day), 'epoch')::text FROM closed_days") == want.Format(time.DateOnly)
	})
	if got := a.stats(t, uuid.New(), today); got != "open" {
		t.Fatal("today is closed")
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}
