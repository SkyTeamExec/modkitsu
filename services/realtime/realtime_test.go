package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/config"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

type app struct {
	url string
	nc  *nats.Conn
}

func start(t *testing.T, change func(*settings)) app {
	t.Helper()
	natsURL, _, _ := testkit.NATS(t)
	redisURL, _ := testkit.Redis(t)
	s := settings{WebURL: "https://mods.example.test",
		Env: auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 1_000_000, PerCaller: 1_000_000}}
	if change != nil {
		change(&s)
	}
	def, err := newService(s)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- service.Serve(ctx, config.Config{ServiceName: def.Name, NATSURL: natsURL, ShutdownTimeout: 5 * time.Second}, ln, def)
	}()
	t.Cleanup(func() {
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
	url := "http://" + ln.Addr().String()
	svctest.Listening(t, url)
	nc, _, err := event.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	return app{url, nc}
}

// tell is what a service does after a change.
func (a app) tell(do func(context.Context)) {
	event.Live(a.nc, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { do(r.Context()) })).
		ServeHTTP(nil, httptest.NewRequest("POST", "/", nil))
	_ = a.nc.Flush()
}

type page struct {
	t  *testing.T
	ws *websocket.Conn
}

func (a app) dial(c *svctest.Caller, header http.Header) (*websocket.Conn, *http.Response, error) {
	if header == nil {
		header = http.Header{}
	}
	if c != nil {
		header.Set("Cookie", auth.SessionCookie+"="+string(c.Role)+"."+c.ID.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return websocket.Dial(ctx, a.url+"/v1/live", &websocket.DialOptions{HTTPHeader: header})
}

func (a app) page(t *testing.T, c *svctest.Caller, topics ...string) page {
	t.Helper()
	ws, _, err := a.dial(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	p := page{t, ws}
	p.follow(nil, topics...)
	return p
}

func (p page) follow(refused []string, topics ...string) {
	p.t.Helper()
	if err := wsjson.Write(p.t.Context(), p.ws, map[string]any{"follow": topics}); err != nil {
		p.t.Fatal(err)
	}
	for {
		m := p.read()
		if m["topic"] != "following" {
			continue
		}
		var got []string
		list, _ := m["refused"].([]any)
		for _, x := range list {
			got = append(got, x.(string))
		}
		if !slices.Equal(got, refused) {
			p.t.Fatalf("refused %v, want %v", got, refused)
		}
		return
	}
}

func (p page) read() (m map[string]any) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 10*time.Second)
	defer cancel()
	if err := wsjson.Read(ctx, p.ws, &m); err != nil {
		p.t.Fatal(err)
	}
	return m
}

func (p page) want(topic string) map[string]any {
	p.t.Helper()
	m := p.read()
	if m["topic"] != topic {
		p.t.Fatalf("news = %v, want %s", m, topic)
	}
	return m
}

func TestNewsReachOnlyThoseItIsFor(t *testing.T) {
	a := start(t, nil)
	alice, bob, mod, admin := svctest.NewCaller(auth.RoleUser), svctest.NewCaller(auth.RoleUser), svctest.NewCaller(auth.RoleModerator), svctest.NewCaller(auth.RoleAdmin)
	id := uuid.New()
	project := "project." + id.String()

	visitor, own, other := a.page(t, nil, project), a.page(t, &alice), a.page(t, &bob, "servers", "season")
	visitor.follow([]string{"moderation", "fleet", "user." + alice.ID.String(), "project.x", "project.*", ">"},
		"moderation", "fleet", "user."+alice.ID.String(), "project.x", "project.*", ">", project)
	staff, boss := a.page(t, &mod, "moderation"), a.page(t, &admin, "fleet", "moderation")
	staff.follow([]string{"fleet"}, "fleet", "moderation")

	a.tell(func(ctx context.Context) { event.Tell(ctx, project, nil) })
	if m := visitor.want("project." + id.String()); m["within"] != 1.0 || m["data"] != nil {
		t.Errorf("news of a project: %v", m)
	}
	a.tell(func(ctx context.Context) {
		event.TellUsers(ctx, []uuid.UUID{alice.ID, alice.ID, uuid.Nil}, map[string]string{"status": "stopped"})
	})
	if m := own.want("user"); m["data"].(map[string]any)["status"] != "stopped" {
		t.Errorf("own news: %v", m)
	}
	a.tell(func(ctx context.Context) {
		event.Tell(ctx, event.LiveModeration, nil)
		event.Tell(ctx, event.LiveServers, nil)
		event.Tell(ctx, event.LiveFleet, nil)
	})
	staff.want("moderation")
	boss.want("moderation")
	boss.want("fleet")
	other.want("servers") // and nothing of alice came before it
	a.tell(func(ctx context.Context) { event.Tell(ctx, event.LiveSeason, nil) })
	other.want("season")
	// What it no longer follows does not come.
	other.follow(nil, project)
	a.tell(func(ctx context.Context) {
		event.Tell(ctx, event.LiveServers, nil)
		event.Changed(ctx, bob.ID)
	})
	other.want("user")
	own2 := a.page(t, &alice) // twice open, both hear
	a.tell(func(ctx context.Context) { event.Changed(ctx, alice.ID) })
	own.want("user")
	own2.want("user")
}

func TestWhoIsLetIn(t *testing.T) {
	a := start(t, nil)
	if _, res, err := a.dial(nil, http.Header{"Origin": {"https://elsewhere.example"}}); err == nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("another site got in: %v", err)
	}
	ws, _, err := a.dial(nil, http.Header{"Origin": {"https://mods.example.test"}})
	if err != nil {
		t.Fatalf("our own site: %v", err)
	}
	_ = ws.CloseNow()
	bad := a.page(t, nil)
	_ = bad.ws.Write(t.Context(), websocket.MessageText, []byte("hello"))
	if _, _, err := bad.ws.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("nonsense ends with %v", err)
	}
	svctest.Documented(t, "GET /v1/live")
}

func TestHubLimits(t *testing.T) {
	h := newHub(3, "", nil)
	join := func(caller string) (*conn, error) {
		c := &conn{caller: caller, limit: 2, topics: map[string]bool{}, out: make(chan []byte, 2), slow: make(chan struct{})}
		return c, h.join(c, "")
	}
	c, _ := join("a")
	second, _ := join("a")
	if _, err := join("a"); err == nil {
		t.Error("one caller has too many")
	}
	if _, err := join("b"); err != nil {
		t.Error(err)
	}
	if _, err := join("c"); err == nil {
		t.Error("more than the replica takes")
	}
	h.leave(second)
	if _, err := join("c"); err != nil {
		t.Errorf("after one left: %v", err)
	}
	h.asks(c, []string{"servers"})
	for range 3 {
		h.tell("servers", nil)
	}
	select {
	case <-c.slow:
	default:
		t.Error("who does not read holds up the others")
	}
	h.leave(c)
	if len(h.follow) != 0 {
		t.Errorf("left behind: %v", h.follow)
	}
}

func TestLaunchersHearOfARelease(t *testing.T) {
	var version atomic.Value
	version.Store("1.0.0")
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"version": version.Load(), "platforms": map[string]any{}})
	}))
	defer feed.Close()
	h := newHub(10, "", nil)
	c := &conn{caller: "a", limit: 1, topics: map[string]bool{}, out: make(chan []byte, 4), slow: make(chan struct{})}
	_ = h.join(c, "")
	h.asks(c, []string{"launcher"})
	for _, want := range []string{"1.0.0", "1.1.0"} {
		version.Store(want)
		got, err := newest(t.Context(), feed.Client(), feed.URL)
		if err != nil {
			t.Fatal(err)
		}
		h.released(got)
		h.released(got) // the same again is no news
		if m := string(<-c.out); !strings.Contains(m, `"version":"`+want+`"`) || len(c.out) != 0 {
			t.Errorf("told %s, and %d more", m, len(c.out))
		}
	}
	// One that connects later hears of it at once.
	h.asks(c, nil)
	h.asks(c, []string{"launcher"})
	if m := string(<-c.out); !strings.Contains(m, "1.1.0") {
		t.Errorf("later: %s", m)
	}
}

// Thousands of open pages: LOAD=12000 go test -run Load ./services/realtime
func TestLoad(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("LOAD"))
	n = max(n, 200)
	a := start(t, nil)
	before := memory()
	var got atomic.Int64
	var slowest atomic.Int64
	var sent atomic.Int64
	var ready, all sync.WaitGroup
	turns := make(chan struct{}, 200)
	conns := make([]*websocket.Conn, n)
	begun := time.Now()
	for i := range n {
		ready.Add(1)
		turns <- struct{}{}
		go func() {
			defer func() { <-turns; ready.Done() }()
			c := svctest.NewCaller(auth.RoleUser)
			ws, _, err := a.dial(&c, nil)
			if err != nil {
				t.Errorf("page %d: %v", i, err)
				return
			}
			conns[i] = ws
			if err := wsjson.Write(context.Background(), ws, map[string]any{"follow": []string{"servers"}}); err != nil {
				t.Errorf("page %d: %v", i, err)
				return
			}
			var m map[string]any
			if err := wsjson.Read(context.Background(), ws, &m); err != nil {
				t.Errorf("page %d: %v", i, err)
			}
			all.Go(func() {
				if wsjson.Read(context.Background(), ws, &m) == nil {
					got.Add(1)
					took := time.Now().UnixNano() - sent.Load()
					for old := slowest.Load(); took > old && !slowest.CompareAndSwap(old, took); old = slowest.Load() {
					}
				}
			})
		}()
	}
	ready.Wait()
	if t.Failed() {
		t.FailNow()
	}
	connected := time.Since(begun)
	each := (memory() - before) / uint64(n)
	sent.Store(time.Now().UnixNano())
	a.tell(func(ctx context.Context) { event.Tell(ctx, event.LiveServers, nil) })
	svctest.Eventually(t, "every page hears", func() bool { return got.Load() == int64(n) })
	all.Wait()
	fmt.Printf("%d pages connected in %v, %d KB each (both ends), the last one heard after %v\n",
		n, connected.Round(time.Millisecond), each/1024, time.Duration(slowest.Load()).Round(time.Millisecond))
	for _, ws := range conns {
		_ = ws.CloseNow()
	}
}

func memory() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Sys - m.HeapReleased
}
