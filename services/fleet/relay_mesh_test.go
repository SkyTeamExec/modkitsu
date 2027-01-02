package main

// Two real relays that are connected to each other, one of them far from the node, and
// a player who stays in the game while they die. The launcher is played by this test, or
// is the real one: DOOR names the program that `cargo build --example door` makes.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

// farAway passes TCP and UDP on to a relay; what goes over UDP takes delay each way.
func farAway(t *testing.T, to string, delay time.Duration) (address string) {
	t.Helper()
	address = newCable(t, to).address
	in, err := net.ListenPacket("udp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close() })
	go func() {
		out := map[string]net.Conn{}
		for {
			b := make([]byte, 2048)
			n, from, err := in.ReadFrom(b)
			if err != nil {
				return
			}
			c := out[from.String()]
			if c == nil {
				if c, err = net.Dial("udp", to); err != nil {
					continue
				}
				out[from.String()] = c
				go func() {
					for {
						b := make([]byte, 2048)
						n, err := c.Read(b)
						if err != nil && n == 0 {
							time.Sleep(10 * time.Millisecond) // refused while the relay is away
							if _, gone := err.(*net.OpError); gone && strings.Contains(err.Error(), "closed") {
								return
							}
							continue
						}
						time.AfterFunc(delay, func() { _, _ = in.WriteTo(b[:n], from) })
					}
				}()
			}
			time.AfterFunc(delay, func() { _, _ = c.Write(b[:n]) })
		}
	}()
	return address
}

type way struct {
	id, address, pin, ticket string
	onward                   float64
}

// resumable is what the launcher does: it carries a game over one relay after another.
type resumable struct {
	*tunnel.Session
	id   uuid.UUID
	game *net.TCPConn
	over atomic.Value // address of the relay in use
	ways atomic.Int32
	said atomic.Value // why it was refused
}

func newResumable(t *testing.T, id uuid.UUID) *resumable {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	game, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	local, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	r := &resumable{Session: tunnel.NewSession(local.(*net.TCPConn)), id: id, game: game.(*net.TCPConn)}
	t.Cleanup(func() { r.Close(); _ = game.Close() })
	return r
}

// fastest connects to all relays and takes the one that answers first.
func fastest(ways []way) (way, *tls.Conn) {
	type result struct {
		way
		c *tls.Conn
	}
	results := make(chan result, len(ways))
	for _, w := range ways {
		go func() { c, _ := dial(w); results <- result{w, c} }()
	}
	for range ways {
		if first := <-results; first.c != nil {
			return first.way, first.c
		}
	}
	return way{}, nil
}

func dial(w way) (*tls.Conn, error) {
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 3 * time.Second}, Config: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec // a test
	raw, err := d.Dial("tcp", w.address)
	if err != nil {
		return nil, err
	}
	return raw.(*tls.Conn), nil
}

// enter goes one way until it breaks. It returns what a relay answered instead.
func (r *resumable) enter(w way, c *tls.Conn) (code byte, why string, err error) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	answer := make([]byte, 1)
	if _, err = c.Write([]byte(w.ticket + " " + r.id.String() + "\n")); err == nil {
		_, err = io.ReadFull(c, answer)
	}
	if err != nil {
		return 0, "", err
	}
	if answer[0] != 0 {
		b, _ := io.ReadAll(c)
		return answer[0], string(b), nil
	}
	r.over.Store(w.address)
	r.ways.Add(1)
	return 0, "", r.Ask(c)
}

// stay keeps the player in.
func (r *resumable) stay(tickets func() []way) {
	for !r.Done() {
		w, c := fastest(tickets())
		if c == nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		code, why, err := r.enter(w, c)
		if code == 1 || err == tunnel.ErrGone {
			r.said.Store(why)
			r.Close()
			return
		}
	}
}

// throughDoor joins as the game does, at the address that the launcher gave it.
func throughDoor(t *testing.T, door, site, server, session string) *net.TCPConn {
	t.Helper()
	c := exec.Command(door, site, server)
	c.Env, c.Stderr = append(os.Environ(), "SESSION="+session), t.Output()
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("no address: %v", err)
	}
	game, err := net.Dial("tcp", strings.TrimSpace(address))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = game.Close() })
	_ = game.SetDeadline(time.Now().Add(20 * time.Second))
	got := make([]byte, len(intent(2)))
	if _, err := game.Write(intent(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(game, got); err != nil || !bytes.Equal(got, intent(2)) {
		t.Fatalf("handshake came back as %q: %v", got, err)
	}
	return game.(*net.TCPConn)
}

func TestRelayMesh(t *testing.T) {
	a := start(t)
	a.open(t)
	admin, owner, friend := newAdmin(), mfaUser(), mfaUser()
	program := filepath.Join(t.TempDir(), "relay")
	if out, err := exec.Command("go", "build", "-race", "-o", program, "../../relay").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	base, _ := url.Parse(a.URL)
	// Cloudflare says where somebody connects from.
	edge := &http.Server{Handler: &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(base)
		if r.In.URL.Path == "/v1/me" {
			r.Out.URL.Path = "/healthz"
		}
		r.Out.Header.Set("CF-IPCountry", "SG")
	}, ModifyResponse: func(r *http.Response) error {
		if r.Request.URL.Path == "/healthz" { // of identity, for the launcher
			body := `{"csrf_token":"test-csrf"}`
			r.StatusCode, r.ContentLength, r.Body = 200, int64(len(body)), io.NopCloser(strings.NewReader(body))
			r.Header = http.Header{"Content-Type": {"application/json"}}
		}
		return nil
	}}, ReadHeaderTimeout: time.Second}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = edge.Serve(ln) }()
	t.Cleanup(func() { _ = edge.Close() })

	type running struct {
		id, address string
		process     *exec.Cmd
		start       func(token string)
	}
	add := func(name string, delay time.Duration) *running {
		listen := freePort(t)
		r := &running{address: listen}
		if delay > 0 {
			r.address = farAway(t, listen, delay)
		}
		made := a.want(t, admin, "POST", "/v1/admin/fleet/relays", `{"name":"`+name+`","address":"`+r.address+`"}`, 201, "")
		r.id = made.S("id")
		state := filepath.Join(t.TempDir(), "state.json")
		r.start = func(token string) {
			c := exec.Command(program, "--url", "http://"+ln.Addr().String(), "--listen", listen, "--state", state)
			c.Env = append(os.Environ(), "RELAY_TOKEN="+token)
			c.Stdout, c.Stderr = t.Output(), t.Output()
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
			r.process = c
		}
		r.start(made.S("token"))
		return r
	}
	kill := func(r *running) { _ = r.process.Process.Kill(); _ = r.process.Wait() }
	// The first one calls the second, so only its way to the node is long.
	far, near := add("far", 100*time.Millisecond), add("near", 0)
	list := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, i := range a.want(t, admin, "GET", "/v1/admin/fleet/relays", "", 200, "").Body["items"].([]any) {
			out[i.(map[string]any)["id"].(string)] = i.(map[string]any)
		}
		return out
	}

	game, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = game.Close() }()
	var joined atomic.Int32
	go func() {
		for {
			c, err := game.Accept()
			if err != nil {
				return
			}
			joined.Add(1)
			go func() { _, _ = io.Copy(c, c); _ = c.Close() }()
		}
	}()
	state, err := link.Enroll(context.Background(), a.URL, a.token(t, owner), hello())
	if err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	var mu sync.Mutex
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	node := &link.Client{State: state, Hello: hello, Heartbeat: 100 * time.Millisecond, Routes: linkOf(ctx, state),
		Handle: func(context.Context, nodeproto.Command) (any, error) { return nil, nil },
		Usage: func() nodeproto.Usage {
			mu.Lock()
			defer mu.Unlock()
			return nodeproto.Usage{Servers: []nodeproto.ServerState{{ID: id, Status: nodeproto.Running, Port: game.Addr().(*net.TCPAddr).Port}}}
		}}
	go func() { _ = node.Run(ctx) }()
	made := a.want(t, owner, "POST", "/v1/servers", server(state.NodeID, ""), 201, "").S("id")
	mu.Lock()
	id = uuid.MustParse(made)
	mu.Unlock()
	path := "/v1/servers/" + made
	a.waitStatus(t, owner, made, "running")
	a.want(t, owner, "PATCH", path, `{"relay":true}`, 200, "")
	a.invite(t, owner, friend, "server", made, "player")

	tickets := func(c who) (ways []way) {
		r := svctest.Do(t, c, "POST", a.URL+path+"/relay-ticket", "")
		if r.Status != 201 {
			return nil
		}
		for _, x := range r.Body["relays"].([]any) {
			x := x.(map[string]any)
			ways = append(ways, way{x["id"].(string), x["address"].(string), x["pin"].(string), r.S("ticket"), x["onward_ms"].(float64)})
		}
		return ways
	}
	at := func(c who, r *running) way {
		t.Helper()
		for _, w := range tickets(c) {
			if w.address == r.address {
				return w
			}
		}
		t.Fatal("the relay is not named")
		return way{}
	}
	meshed := func() bool {
		l := list()
		for _, r := range []*running{far, near} {
			i := l[r.id]
			if i["online"] != true || i["nodes"] != 1.0 || len(i["peers"].([]any)) != 1 || i["country"] != "SG" {
				return false
			}
		}
		ways := tickets(owner)
		if len(ways) != 2 {
			return false
		}
		for _, w := range ways {
			if w.onward <= 0 || w.onward > 100 { // directly it is 200 from the far one
				return false
			}
		}
		return true
	}
	until(t, 30*time.Second, "the relays did not find the short way", meshed)

	// From the far relay to the near one to the node, which is much faster than directly.
	echo := func(r *resumable) time.Duration {
		t.Helper()
		_ = r.game.SetDeadline(time.Now().Add(30 * time.Second))
		began, got := time.Now(), make([]byte, 5)
		_, err := r.game.Write([]byte("ping!"))
		if err == nil {
			_, err = io.ReadFull(r.game, got)
		}
		if err != nil || string(got) != "ping!" {
			t.Fatalf("got %q: %v", got, err)
		}
		return time.Since(began)
	}
	plan := a.plan(t, admin, `{"name":"One","limits":{"relay_players":1}}`)
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+owner.ID.String()+"/plan", `{"plan_id":"`+plan+`"}`, 204, "")
	player := newResumable(t, uuid.New())
	first := at(friend, far)
	went := make(chan struct{})
	if door := os.Getenv("DOOR"); door != "" {
		player.game = throughDoor(t, door, "http://"+ln.Addr().String(), made, string(friend.Role)+"."+friend.ID.String()+".mfa")
		close(went)
	} else {
		go func() { // the first way is chosen here, the later ones as a launcher does
			defer close(went)
			c, err := dial(first)
			if err != nil {
				t.Error(err)
				return
			}
			_, _, _ = player.enter(first, c)
			player.stay(func() []way { return tickets(friend) })
		}()
	}
	echo(player)
	if took := echo(player); took > 150*time.Millisecond {
		t.Errorf("an echo takes %v: that is the long way", took)
	}

	// Each relay dies while a lot is on its way; the game notices a pause and no more.
	for round, dead := range []*running{near, far} {
		data := make([]byte, 4<<20)
		_, _ = rand.Read(data)
		_ = player.game.SetDeadline(time.Now().Add(60 * time.Second))
		go func() {
			for i := 0; i < len(data); i += 64 << 10 {
				_, _ = player.game.Write(data[i:min(i+64<<10, len(data))])
				time.Sleep(10 * time.Millisecond)
			}
		}()
		got, longest, last := make([]byte, 0, len(data)), time.Duration(0), time.Now()
		buf := make([]byte, 64<<10)
		killed := false
		for len(got) < len(data) {
			n, err := player.game.Read(buf)
			if err != nil {
				t.Fatalf("round %d: after %d bytes and %v: %v (%v)", round, len(got), time.Since(last), err, player.said.Load())
			}
			got = append(got, buf[:n]...)
			longest, last = max(longest, time.Since(last)), time.Now()
			if !killed && len(got) > 1<<20 {
				killed = true
				if round == 0 { // as a machine that lost its power: it says nothing
					if out, err := exec.Command("kill", "-STOP", strconv.Itoa(dead.process.Process.Pid)).CombinedOutput(); err != nil {
						t.Fatalf("%v: %s", err, out)
					}
				} else {
					kill(dead)
				}
			}
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("round %d: not what was sent", round)
		}
		t.Logf("round %d: the longest pause was %v", round, longest)
		if longest > 10*time.Second {
			t.Errorf("round %d: the player waited %v", round, longest)
		}
		if n := joined.Load(); n != 1 {
			t.Fatalf("the server saw %d connections", n)
		}
		within10s(t, "the player counts twice or not at all", func() bool {
			sum := 0.0
			for _, i := range list() {
				sum += i["players"].(float64)
			}
			return sum == 1
		})
		if round == 0 {
			kill(dead)
			dead.start("")
			until(t, 45*time.Second, "the relays did not find each other again", func() bool {
				l := list()
				return l[near.id]["nodes"] == 1.0 && len(l[near.id]["peers"].([]any)) == 1 && len(l[far.id]["peers"].([]any)) == 1
			})
		}
	}
	echo(player)

	// Knowing the session of somebody else leads into no game but one's own.
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+plan, `{"name":"One","limits":{"relay_players":2}}`, 200, "")
	thief := newResumable(t, player.id)
	stolen := at(owner, near)
	c, err := dial(stolen)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _, _ = thief.enter(stolen, c) }()
	echo(thief)
	if n := joined.Load(); n != 2 {
		t.Fatalf("the server saw %d connections", n)
	}
	echo(player)

	// Whoever leaves is gone at once, and a new game is a new session.
	_ = player.game.Close()
	select {
	case <-went:
	case <-time.After(10 * time.Second):
		t.Fatal("the player cannot leave")
	}
	within10s(t, "the place was not freed", func() bool { return list()[near.id]["players"] == 1.0 })

	// What an admin sees.
	one := a.want(t, admin, "GET", "/v1/admin/fleet/relays/"+near.id, "", 200, "")
	if n := one.Body["node_list"].([]any); len(n) != 1 || n[0].(map[string]any)["latency_ms"].(float64) <= 0 {
		t.Errorf("nodes: %v", n)
	}
	a.want(t, owner, "GET", "/v1/admin/fleet/relays/"+near.id, "", 403, "")
	a.want(t, owner, "GET", "/v1/admin/fleet/relays/"+near.id+"/metrics", "", 403, "")
	a.want(t, admin, "GET", "/v1/admin/fleet/relays/"+near.id+"/metrics?range=2y", "", 422, "invalid_range")
	a.want(t, admin, "GET", "/v1/admin/fleet/relays/"+uuid.NewString()+"/metrics", "", 404, "")
	// What the relays carry here stays inside the machine, which they do not count.
	a.Exec(t, `UPDATE relay_samples SET received_bytes = received_bytes + 7000, sent_bytes = sent_bytes + 3000,
			players = 2, beats = 7
		WHERE relay_id = $1 AND at = (SELECT min(at) FROM relay_samples WHERE relay_id = $1)`, near.id)
	for _, span := range []string{"1h", "24h", "7d", "30d"} {
		m := a.want(t, admin, "GET", "/v1/admin/fleet/relays/"+near.id+"/metrics?range="+span, "", 200, "")
		items := m.Body["items"].([]any)
		if len(items) == 0 || m.Body["received_total"].(float64) < 7000 || m.Body["sent_total"].(float64) < 3000 {
			t.Fatalf("%s: %v", span, m.Body)
		}
		if i := items[0].(map[string]any); i["memory_mb"].(float64) <= 0 || i["latency_ms"].(float64) <= 0 {
			t.Errorf("%s: %v", span, i)
		} else if i["players"] != 2.0 {
			t.Errorf("%s: %v players, want the most at once", span, i["players"])
		}
	}
	relayPath := "/v1/admin/fleet/relays/" + near.id
	a.want(t, admin, "PATCH", relayPath, `{"country":"Indonesia"}`, 422, "invalid_country")
	a.want(t, admin, "PATCH", relayPath, `{"country":"ID"}`, 204, "")
	if i := list()[near.id]; i["country"] != "ID" || i["country_fixed"] != true {
		t.Errorf("chosen by hand: %v", i)
	}
	a.want(t, admin, "PATCH", relayPath, `{"country":""}`, 204, "")
	if i := list()[near.id]; i["country"] != "SG" || i["country_fixed"] != false {
		t.Errorf("automatic again: %v", i)
	}
}
