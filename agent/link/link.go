// Package link is the agent's end of the connection to fleet. The node only dials
// out; nothing has to be opened on it.
package link

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/agent/players"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// State is what a node keeps after enrolling. The private keys never leave it.
type State struct {
	URL    string             `json:"url"` // of ModKitsu, as in https://modkitsu.com
	NodeID uuid.UUID          `json:"node_id"`
	Sign   ed25519.PrivateKey `json:"sign_key"`
	Box    []byte             `json:"box_key"` // X25519, to open secrets sealed to this node
}

// ErrRevoked means the owner removed the node: there is nothing left to connect to.
var ErrRevoked = errors.New("this node was removed from ModKitsu")

// Secure refuses to talk to ModKitsu in the clear, except on this machine.
func Secure(base string) error {
	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	switch h := u.Hostname(); {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1" || h == "::1"):
		return nil
	}
	return fmt.Errorf("%q is not an https address", base)
}

// Enroll makes the keys of this node and registers their public halves with the
// one-time token.
func Enroll(ctx context.Context, base, token string, hello nodeproto.Hello) (State, error) {
	base = strings.TrimSuffix(base, "/")
	if err := Secure(base); err != nil {
		return State{}, err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return State{}, err
	}
	box, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return State{}, err
	}
	body, err := json.Marshal(map[string]any{"token": token, "sign_key": []byte(public),
		"box_key": box.PublicKey().Bytes(), "hello": hello})
	if err != nil {
		return State{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/agent/enroll", bytes.NewReader(body))
	if err != nil {
		return State{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return State{}, err
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		NodeID uuid.UUID `json:"node_id"`
		Detail string    `json:"detail"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out); err != nil {
		return State{}, fmt.Errorf("enroll: %s", res.Status)
	}
	if res.StatusCode != http.StatusCreated {
		return State{}, fmt.Errorf("enroll: %s: %s", res.Status, out.Detail)
	}
	return State{URL: base, NodeID: out.NodeID, Sign: private, Box: box.Bytes()}, nil
}

// Save writes the state readable by its owner only.
func (s State) Save(path string) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Load reads what Save wrote.
func Load(path string) (s State, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("read %s: %w", path, err)
	}
	if len(s.Sign) != ed25519.PrivateKeySize {
		return s, fmt.Errorf("%s holds no key", path)
	}
	return s, Secure(s.URL)
}

// Client keeps a node connected.
type Client struct {
	State State
	Hello func() nodeproto.Hello
	Usage func() nodeproto.Usage
	// Handle does one command. It must only know typed kinds.
	Handle func(ctx context.Context, c nodeproto.Command) (any, error)
	// Files reads and writes what transfers carry.
	Files Files
	// Logs follows the console of a server until ctx ends.
	Logs func(ctx context.Context, server uuid.UUID, line func(string)) error
	// Connected is told of every successful sign in.
	Connected func()
	Heartbeat time.Duration // 0: 5 seconds

	mu   sync.Mutex
	done map[uuid.UUID]*nodeproto.Result // nil while the command runs
	ids  []uuid.UUID                     // oldest first, to forget
	last map[uuid.UUID]chan struct{}     // closed when the latest command of a server is done

	// Routes is told what to carry players to, for the program that does (agent/players).
	Routes func(players.Routes)

	ports   map[uuid.UUID]int // of the servers here; nil until the first heartbeat
	relayed *nodeproto.Relayed
	routes  players.Routes // as last told
}

// publish tells the routes, once both halves of them are known.
func (c *Client) publish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Routes == nil || c.relayed == nil || c.ports == nil {
		return
	}
	now := players.Routes{Servers: map[uuid.UUID]int{}}
	for _, r := range c.relayed.Relays {
		now.Relays = append(now.Relays, players.Relay(r))
	}
	for _, id := range c.relayed.Servers {
		now.Servers[id] = c.ports[id]
	}
	if !reflect.DeepEqual(now, c.routes) {
		c.routes = now
		c.Routes(now)
	}
}

// Run connects, and reconnects with growing pauses, until ctx ends or the node is
// removed.
func (c *Client) Run(ctx context.Context) error {
	for attempt := 0; ; attempt++ {
		started := time.Now()
		err := c.serve(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if websocket.CloseStatus(err) == nodeproto.RevokedStatus {
			return ErrRevoked
		}
		slog.WarnContext(ctx, "connection to ModKitsu lost", "error", err)
		if time.Since(started) > time.Minute {
			attempt = 0
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(time.Duration(math.Pow(2, float64(min(attempt, 10))))*time.Second, time.Minute)):
		}
	}
}

func (c *Client) serve(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	dial, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	conn, _, err := websocket.Dial(dial, "ws"+strings.TrimPrefix(c.State.URL, "http")+"/v1/agent", nil)
	if err != nil {
		return err
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(4 << 20)
	var m nodeproto.Message
	if err := wsjson.Read(dial, conn, &m); err != nil {
		return err
	}
	if m.Type != nodeproto.TypeChallenge || len(m.Nonce) < 16 {
		return errors.New("no challenge")
	}
	hello := c.Hello()
	if err := wsjson.Write(dial, conn, nodeproto.Message{Type: nodeproto.TypeAuth, NodeID: &c.State.NodeID,
		Signature: nodeproto.Sign(c.State.Sign, c.State.NodeID, m.Nonce), Hello: &hello}); err != nil {
		return err
	}
	if err := wsjson.Read(dial, conn, &m); err != nil {
		return err
	}
	if m.Type != nodeproto.TypeWelcome {
		return errors.New("not welcomed")
	}
	if c.Connected != nil {
		c.Connected()
	}

	go c.beat(ctx, conn)
	// Consoles being read over this connection; they end with it.
	streams := map[uuid.UUID]context.CancelFunc{}
	for {
		var m nodeproto.Message
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return err
		}
		switch {
		case m.Type == nodeproto.TypeWatch && m.Stream != nil && m.Server != nil && c.Logs != nil && len(streams) < maxStreams:
			watch, stop := context.WithCancel(ctx)
			streams[*m.Stream] = stop
			go c.follow(watch, conn, *m.Stream, *m.Server)
		case m.Type == nodeproto.TypeUnwatch && m.Stream != nil:
			if stop := streams[*m.Stream]; stop != nil {
				stop()
				delete(streams, *m.Stream)
			}
		}
		if m.Type == nodeproto.TypeRelays && m.Relayed != nil {
			c.mu.Lock()
			c.relayed = m.Relayed
			c.mu.Unlock()
			c.publish()
		}
		if m.Type == nodeproto.TypeCommand && m.Command != nil {
			// Taken here, in the order the commands arrive.
			before, done := c.turn(m.Command.Server)
			go func(cmd nodeproto.Command) {
				defer done()
				<-before
				c.do(ctx, conn, cmd)
			}(*m.Command)
		}
	}
}

const maxStreams = 20

// follow sends the console of a server, gathering what comes close together.
func (c *Client) follow(ctx context.Context, conn *websocket.Conn, stream, server uuid.UUID) {
	lines := make(chan string, 1000)
	go func() {
		defer close(lines)
		err := c.Logs(ctx, server, func(l string) {
			select {
			case lines <- l:
			case <-ctx.Done():
			}
		})
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "console", "server", server, "error", err)
		}
	}()
	for first := range lines {
		batch := []string{first}
		for wait := time.After(100 * time.Millisecond); wait != nil && len(batch) < 200; {
			select {
			case l, open := <-lines:
				if !open {
					wait = nil
					break
				}
				batch = append(batch, l)
			case <-wait:
				wait = nil
			}
		}
		if ctx.Err() != nil || wsjson.Write(ctx, conn, nodeproto.Message{Type: nodeproto.TypeLines, Stream: &stream, Lines: batch}) != nil {
			return
		}
	}
	if ctx.Err() == nil {
		_ = wsjson.Write(ctx, conn, nodeproto.Message{Type: nodeproto.TypeEnded, Stream: &stream})
	}
}

func (c *Client) beat(ctx context.Context, conn *websocket.Conn) {
	every := c.Heartbeat
	if every == 0 {
		every = 5 * time.Second
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		var usage nodeproto.Usage
		if c.Usage != nil {
			usage = c.Usage()
			ports := map[uuid.UUID]int{}
			for _, s := range usage.Servers {
				ports[s.ID] = s.Port
			}
			c.mu.Lock()
			c.ports = ports
			c.mu.Unlock()
			c.publish()
		}
		if wsjson.Write(ctx, conn, nodeproto.Message{Type: nodeproto.TypeHeartbeat, Usage: &usage}) != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// turn queues behind the commands of the same server. Those of different servers,
// and those of the node itself, do not wait for each other.
func (c *Client) turn(server *uuid.UUID) (before <-chan struct{}, done func()) {
	mine := make(chan struct{})
	free := make(chan struct{})
	close(free)
	if server == nil {
		return free, func() {}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[uuid.UUID]chan struct{}{}
	}
	previous := c.last[*server]
	c.last[*server] = mine
	if previous == nil {
		previous = free
	}
	return previous, func() { close(mine) }
}

// do runs a command once. Asked again, it repeats the answer.
func (c *Client) do(ctx context.Context, conn *websocket.Conn, cmd nodeproto.Command) {
	c.mu.Lock()
	result, seen := c.done[cmd.ID]
	if !seen {
		if c.done == nil {
			c.done = map[uuid.UUID]*nodeproto.Result{}
		}
		c.done[cmd.ID] = nil
		c.ids = append(c.ids, cmd.ID)
		if len(c.ids) > 1000 {
			delete(c.done, c.ids[0])
			c.ids = c.ids[1:]
		}
	}
	c.mu.Unlock()
	if !seen {
		result = c.run(ctx, cmd)
		c.mu.Lock()
		c.done[cmd.ID] = result
		c.mu.Unlock()
	}
	if result != nil {
		if err := wsjson.Write(ctx, conn, nodeproto.Message{Type: nodeproto.TypeResult, Result: result}); err != nil {
			slog.WarnContext(ctx, "result not sent", "command", cmd.ID, "error", err)
		}
	}
}

func (c *Client) run(ctx context.Context, cmd nodeproto.Command) *nodeproto.Result {
	out := &nodeproto.Result{ID: cmd.ID}
	if time.Now().After(cmd.Deadline) {
		out.Error = "expired before it reached the node"
		return out
	}
	// The command outlives a lost connection: half of a change is worse than a late answer.
	ctx, cancel := context.WithDeadline(context.WithoutCancel(ctx), cmd.Deadline)
	defer cancel()
	var data any
	var err error
	if slices.Contains([]string{nodeproto.FileSend, nodeproto.FileReceive, nodeproto.SnapshotSend}, cmd.Kind) && c.Files != nil {
		err = c.transfer(ctx, cmd)
	} else {
		data, err = c.Handle(ctx, cmd)
	}
	if err == nil && data != nil {
		out.Data, err = json.Marshal(data)
	}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}
