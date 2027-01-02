package main

// Two real relays, a real agent link and players that speak the Minecraft handshake.

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/agent/players"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// cable is a TCP proxy that can be pulled.
type cable struct {
	address string
	mu      sync.Mutex
	conns   []net.Conn
}

func newCable(t *testing.T, to string) *cable {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	c := &cable{address: ln.Addr().String()}
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", to)
			if err != nil {
				_ = in.Close()
				continue
			}
			c.mu.Lock()
			c.conns = append(c.conns, in, out)
			c.mu.Unlock()
			go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
			go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
		}
	}()
	return c
}

func (c *cable) pull() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, conn := range c.conns {
		_ = conn.Close()
	}
	c.conns = nil
}

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

// intent is the first packet of a client: 1 looks, 2 joins.
func intent(next byte) []byte {
	body := append([]byte{0, 0x80, 0x06, 9}, "localhost"...)
	body = append(body, 0x63, 0xdd, next)
	return append([]byte{byte(len(body))}, body...)
}

// through connects as the launcher does. It returns what the ticket and handshake got.
func through(t *testing.T, address, pin, ticket string, next byte) net.Conn {
	t.Helper()
	c, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // the pin is compared below
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if got := nodeproto.Pin(c.ConnectionState().PeerCertificates[0].Raw); got != pin {
		t.Fatalf("certificate %s, ModKitsu said %s", got, pin)
	}
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := c.Write(append([]byte(ticket+"\n"), intent(next)...)); err != nil {
		t.Fatal(err)
	}
	return c
}

// echoed checks that the server at the other end got the handshake and answers.
func echoed(t *testing.T, c net.Conn, next byte) {
	t.Helper()
	got := make([]byte, len(intent(next)))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != string(intent(next)) {
		t.Fatalf("handshake came back as %q: %v", got, err)
	}
	talk(t, c)
}

func talk(t *testing.T, c net.Conn) {
	t.Helper()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := c.Write([]byte("ping!")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "ping!" {
		t.Fatalf("got %q: %v", got, err)
	}
}

// refused reads the words a login was ended with.
func refused(t *testing.T, c net.Conn, words string) {
	t.Helper()
	in := bufio.NewReader(c)
	if _, err := binary.ReadUvarint(in); err != nil {
		t.Fatalf("no answer: %v", err)
	}
	b, err := io.ReadAll(in)
	if err != nil || !strings.Contains(string(b), words) {
		t.Fatalf("wanted %q, got %q: %v", words, b, err)
	}
}

func TestRelay(t *testing.T) {
	a := start(t)
	a.open(t)
	admin, owner, friend, stranger := newAdmin(), mfaUser(), mfaUser(), mfaUser()
	program := filepath.Join(t.TempDir(), "relay")
	if out, err := exec.Command("go", "build", "-race", "-o", program, "../../relay").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	base, _ := url.Parse(a.URL)
	wire := newCable(t, base.Host)

	a.want(t, owner, "POST", "/v1/admin/fleet/relays", `{"name":"x","address":"relay.example.net:25560"}`, 403, "")
	a.want(t, admin, "POST", "/v1/admin/fleet/relays", `{"name":"x","address":"relay.example.net"}`, 422, "invalid_address")
	a.want(t, nil, "POST", "/v1/relay/enroll", `{"token":"made-up","sign_key":"`+strings.Repeat("A", 43)+`=","pin":"`+strings.Repeat("a", 64)+`"}`, 401, "invalid_token")

	type running struct {
		id, address string
		start       func(token string) *exec.Cmd
		process     *exec.Cmd
	}
	add := func(name string) *running {
		r := &running{address: freePort(t)}
		made := a.want(t, admin, "POST", "/v1/admin/fleet/relays", `{"name":"`+name+`","address":"`+r.address+`"}`, 201, "")
		r.id = made.S("id")
		state := filepath.Join(t.TempDir(), "state.json")
		r.start = func(token string) *exec.Cmd {
			c := exec.Command(program, "--url", "http://"+wire.address, "--listen", r.address, "--state", state)
			c.Env = append(os.Environ(), "RELAY_TOKEN="+token)
			c.Stdout, c.Stderr = t.Output(), t.Output()
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
			return c
		}
		r.process = r.start(made.S("token"))
		return r
	}
	first, second := add("one"), add("two")
	online := func() (nodes, players, on int) {
		for _, i := range a.want(t, admin, "GET", "/v1/admin/fleet/relays", "", 200, "").Body["items"].([]any) {
			i := i.(map[string]any)
			nodes, players = nodes+int(i["nodes"].(float64)), players+int(i["players"].(float64))
			if i["online"] == true {
				on++
			}
		}
		return nodes, players, on
	}
	within10s(t, "the relays did not come online", func() bool { _, _, on := online(); return on == 2 })

	// A Minecraft server that repeats what it hears, on a node that reports its port.
	game, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = game.Close() }()
	go func() {
		for {
			c, err := game.Accept()
			if err != nil {
				return
			}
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
	// Its voice chat is at the same port, and says everything twice.
	voice, err := net.ListenPacket("udp", game.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = voice.Close() }()
	go func() {
		b := make([]byte, 1<<16)
		for {
			n, from, err := voice.ReadFrom(b)
			if err != nil {
				return
			}
			_, _ = voice.WriteTo(b[:n], from)
			_, _ = voice.WriteTo(b[:n], from)
		}
	}()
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
	a.want(t, owner, "POST", path+"/relay-ticket", "", 409, "relay_off")
	if nodes, _, _ := online(); nodes != 0 {
		t.Fatal("a node without relayed servers connected to a relay")
	}
	a.want(t, owner, "PATCH", path, `{"relay":true}`, 200, "")
	within10s(t, "the node did not connect to both relays", func() bool { nodes, _, _ := online(); return nodes == 2 })

	// A player may join and nothing else.
	a.want(t, stranger, "POST", path+"/relay-ticket", "", 404, "")
	a.invite(t, owner, friend, "server", made, "player")
	a.want(t, friend, "GET", path, "", 200, "")
	a.want(t, friend, "GET", path+"/metrics", "", 403, "forbidden")
	a.want(t, friend, "POST", path+"/console", `{"line":"op me"}`, 403, "forbidden")

	type way struct{ address, pin, ticket string }
	ticket := func(c who) (ways []way) {
		r := a.want(t, c, "POST", path+"/relay-ticket", "", 201, "")
		for _, x := range r.Body["relays"].([]any) {
			x := x.(map[string]any)
			ways = append(ways, way{x["address"].(string), x["pin"].(string), r.S("ticket")})
		}
		return ways
	}
	enter := func(c who, next byte) net.Conn {
		w := ticket(c)[0]
		return through(t, w.address, w.pin, w.ticket, next)
	}

	echoed(t, enter(friend, 1), 1)
	w := ticket(friend)
	if len(w) != 2 {
		t.Fatalf("relays: %+v", w)
	}
	c := through(t, w[0].address, w[0].pin, w[0].ticket, 2)
	echoed(t, c, 2)
	refused(t, through(t, w[1].address, w[1].pin, w[1].ticket, 2), "no longer valid") // one ticket, one connection
	refused(t, through(t, w[1].address, w[1].pin, "made-up", 2), "no longer valid")

	// Busy relays come last, and the places are counted across all of them.
	if next := ticket(owner); next[0].address == w[0].address {
		t.Fatal("the busier relay is named first")
	}
	plan := a.plan(t, admin, `{"name":"One","limits":{"relay_players":1}}`)
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+owner.ID.String()+"/plan", `{"plan_id":"`+plan+`"}`, 204, "")
	refused(t, enter(owner, 2), "full")
	echoed(t, enter(owner, 1), 1) // looking takes no place
	talks := func(w way) error {
		v, err := tls.Dial("tcp", w.address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // a test
		if err != nil {
			return err
		}
		defer func() { _ = v.Close() }()
		_ = v.SetDeadline(time.Now().Add(20 * time.Second))
		large := strings.Repeat("x", 1400)
		packet := func(s string) string { return string(binary.BigEndian.AppendUint16(nil, uint16(len(s)))) + s } //nolint:gosec // short
		if _, err := io.WriteString(v, w.ticket+" voice\n"+packet("hello")+packet("")+packet(large)); err != nil {
			return err
		}
		want := "\x00" + strings.Repeat(packet("hello"), 2) + strings.Repeat(packet(""), 2) + strings.Repeat(packet(large), 2)
		got := make([]byte, len(want))
		if _, err := io.ReadFull(v, got); err != nil || string(got) != want {
			return fmt.Errorf("got %.40q: %w", got, err)
		}
		return nil
	}
	if err := talks(ticket(owner)[0]); err != nil { // nor does voice chat, over either relay
		t.Fatal(err)
	}
	if err := talks(ticket(owner)[1]); err != nil {
		t.Fatal(err)
	}
	if err := talks(way{w[0].address, w[0].pin, "made-up"}); err == nil {
		t.Fatal("voice chat without a ticket")
	}

	// Cut off from ModKitsu, players stay in; afterwards they still count.
	wire.pull()
	talk(t, c)
	until(t, 20*time.Second, "the relays did not come back", func() bool {
		nodes, players, on := online()
		return on == 2 && nodes == 2 && players == 1
	})
	refused(t, enter(owner, 2), "full")
	talk(t, c)
	_ = c.Close()
	within10s(t, "the place was not freed", func() bool { _, players, _ := online(); return players == 0 })

	// Losing the role ends the game, and an unused ticket with it.
	c = enter(friend, 2)
	echoed(t, c, 2)
	late := ticket(friend)[0]
	a.want(t, owner, "DELETE", path+"/members/"+friend.ID.String(), "", 204, "")
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.ReadAll(c); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("a removed player is still in")
	}
	refused(t, through(t, late.address, late.pin, late.ticket, 2), "no longer valid")

	// Draining: no new players here.
	a.want(t, admin, "PATCH", "/v1/admin/fleet/relays/"+first.id, `{"draining":true}`, 204, "")
	if w := ticket(owner); len(w) != 1 || w[0].address != second.address {
		t.Fatalf("a draining relay is handed out: %+v", w)
	}
	// It comes back after a restart, with the keys it kept.
	_ = second.process.Process.Kill()
	_ = second.process.Wait()
	within10s(t, "a dead relay is still online", func() bool { _, _, on := online(); return on == 1 })
	a.want(t, owner, "POST", path+"/relay-ticket", "", 409, "not_connected")
	second.start("")
	until(t, 45*time.Second, "the node did not find the relay again", func() bool { nodes, _, _ := online(); return nodes == 2 })
	c = enter(owner, 2)
	echoed(t, c, 2)
	_ = c.Close()
	within10s(t, "the place was not freed", func() bool { _, players, _ := online(); return players == 0 })

	// Nobody but a node of ModKitsu gets a relay to talk to it.
	conn, err := net.Dial("tcp", second.address)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if b, _ := io.ReadAll(conn); strings.Contains(string(b), "HTTP/1.1 200") {
		t.Fatalf("the relay answers HTTP: %q", b)
	}

	_ = game.Close()
	within10s(t, "nobody says that the server is down", func() bool {
		w := ticket(owner)[0]
		c := through(t, w.address, w.pin, w.ticket, 2)
		b, _ := io.ReadAll(c)
		return strings.Contains(string(b), "not running")
	})

	a.want(t, owner, "PATCH", path, `{"relay":false}`, 200, "")
	within10s(t, "the node stays at the relays without need", func() bool { nodes, _, _ := online(); return nodes == 0 })
	a.want(t, admin, "DELETE", "/v1/admin/fleet/relays/"+first.id, "", 204, "")
	listens := func(r *running) bool {
		c, err := net.Dial("tcp", r.address)
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	}
	within10s(t, "a removed relay goes on", func() bool { return !listens(first) })
	// It waits for a person instead of being started again and again.
	if err := first.process.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("a removed relay exits: %v", err)
	}

	// Its machine still has the old keys. With the code of another relay it is that one.
	again := a.want(t, admin, "POST", "/v1/admin/fleet/relays", `{"name":"again","address":"`+first.address+`"}`, 201, "")
	relays := "/v1/admin/fleet/relays/" + again.S("id")
	a.want(t, owner, "GET", relays, "", 403, "")
	if got := a.want(t, admin, "GET", relays, "", 200, "").S("token"); got != again.S("token") {
		t.Fatalf("the code to copy is %q", got)
	}
	a.want(t, owner, "POST", relays+"/token", "", 403, "")
	a.want(t, admin, "POST", "/v1/admin/fleet/relays/"+first.id+"/token", "", 404, "")
	fresh := a.want(t, admin, "POST", relays+"/token", "", 201, "").S("token")
	enroll := `","sign_key":"` + strings.Repeat("A", 43) + `=","pin":"` + strings.Repeat("a", 64) + `"}`
	a.want(t, nil, "POST", "/v1/relay/enroll", `{"token":"`+again.S("token")+enroll, 401, "invalid_token")
	_ = first.process.Process.Kill()
	_ = first.process.Wait()
	first.process = first.start(fresh)
	on := func() bool {
		is := a.want(t, admin, "GET", relays, "", 200, "")
		return is.Body["online"] == true && is.Body["token"] == nil
	}
	within10s(t, "a relay with a new code did not come online", on)

	// Started again with a code that is used by now, it is still the same relay.
	_ = first.process.Process.Kill()
	_ = first.process.Wait()
	within10s(t, "a stopped relay stays online", func() bool { return !on() })
	first.process = first.start(fresh)
	within10s(t, "a relay did not come back with its keys", on)
	_ = first.process.Process.Kill()
	_ = first.process.Wait()
	within10s(t, "a stopped relay stays online", func() bool { return !on() })
	first.process = first.start("made-up")
	within10s(t, "a wrong code cost a relay its keys", on)

	// Another machine takes its place.
	other := a.want(t, admin, "POST", relays+"/token", "", 201, "").S("token")
	if a.want(t, admin, "GET", relays, "", 200, "").Body["online"] != true {
		t.Fatal("a new code cut off a relay")
	}
	a.want(t, nil, "POST", "/v1/relay/enroll", `{"token":"`+other+enroll, 201, "")
	within10s(t, "the machine before goes on", func() bool { return !listens(first) })
}

// linkOf is the relay link of a node, which on a real one is a program of its own.
func linkOf(ctx context.Context, s link.State) func(players.Routes) {
	l := &players.Link{Key: s.Sign}
	return func(r players.Routes) { l.Use(ctx, r) }
}
