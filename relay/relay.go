package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/quic-go/quic-go"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

const (
	hello    = 10 * time.Second // from connecting to having said what one wants
	looking  = 30 * time.Second // the server list needs one answer
	arriving = 512              // at once, before a ticket was shown
)

var errAway = errors.New("ModKitsu is not reachable")

type relay struct {
	state state
	cert  tls.Certificate
	beat  time.Duration

	mu      sync.Mutex
	fleet   *websocket.Conn // nil while away
	asked   uint64
	answers map[uint64]chan nodeproto.RelayMessage
	nodes   map[uuid.UUID]*quic.Conn
	players map[uuid.UUID]player // by slot
}

type player struct {
	nodeproto.Slot
	conn net.Conn
}

func newRelay(s state) (*relay, error) {
	cert, err := s.certificate()
	return &relay{state: s, cert: cert, beat: 5 * time.Second, answers: map[uint64]chan nodeproto.RelayMessage{},
		nodes: map[uuid.UUID]*quic.Conn{}, players: map[uuid.UUID]player{}}, err
}

// serve runs until ctx ends or the relay is removed.
func (r *relay) serve(ctx context.Context, address string) error {
	tcp, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer func() { _ = tcp.Close() }()
	udp, err := quic.ListenAddr(tcp.Addr().String(), &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{tunnel.ALPN},
		Certificates: []tls.Certificate{r.cert}, ClientAuth: tls.RequireAnyClientCert}, tunnel.Config())
	if err != nil {
		return err
	}
	defer func() { _ = udp.Close() }()
	return r.run(ctx, tcp, udp)
}

func (r *relay) run(ctx context.Context, tcp net.Listener, udp *quic.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	slog.InfoContext(ctx, "relay", "address", tcp.Addr().String(), "version", version)
	go func() {
		<-ctx.Done()
		_ = tcp.Close()
	}()
	go func() {
		for {
			c, err := udp.Accept(ctx)
			if err != nil {
				return
			}
			go r.node(ctx, c)
		}
	}()
	go func() {
		room := make(chan struct{}, arriving)
		for {
			room <- struct{}{}
			c, err := tcp.Accept()
			if ctx.Err() != nil {
				return
			}
			if err != nil { // such as too many open files: they may close again
				<-room
				time.Sleep(100 * time.Millisecond)
				continue
			}
			go r.arrive(ctx, c, sync.OnceFunc(func() { <-room }))
		}
	}()
	return r.keep(ctx)
}

// keep holds the connection to ModKitsu. Players who are in stay in without it.
func (r *relay) keep(ctx context.Context) error {
	for attempt := 0; ; attempt++ {
		started := time.Now()
		err := r.link(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if websocket.CloseStatus(err) == nodeproto.RevokedStatus {
			return errors.New("this relay was removed from ModKitsu")
		}
		slog.WarnContext(ctx, "connection to ModKitsu lost", "error", err)
		if time.Since(started) > time.Minute {
			attempt = 0
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(time.Duration(math.Pow(2, float64(min(attempt, 10))))*time.Second, 30*time.Second)):
		}
	}
}

func (r *relay) link(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dial, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	c, _, err := websocket.Dial(dial, "ws"+strings.TrimPrefix(r.state.URL, "http")+"/v1/relay", nil)
	if err != nil {
		return err
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(4 << 20)
	var m nodeproto.RelayMessage
	if err := wsjson.Read(dial, c, &m); err != nil {
		return err
	}
	if m.Type != nodeproto.TypeChallenge || len(m.Nonce) < 16 {
		return errors.New("no challenge")
	}
	auth := nodeproto.RelayMessage{Type: nodeproto.TypeAuth, RelayID: &r.state.ID, Version: version,
		Signature: nodeproto.SignRelay(r.state.Sign, r.state.ID, m.Nonce)}
	r.mu.Lock()
	// From here on nothing is added that c was not asked about: see ask.
	r.fleet = c
	for id := range r.nodes {
		auth.Nodes = append(auth.Nodes, id)
	}
	for _, p := range r.players {
		auth.Slots = append(auth.Slots, p.Slot)
	}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.fleet = nil
		for ask, answer := range r.answers {
			close(answer)
			delete(r.answers, ask)
		}
	}()
	if err := wsjson.Write(dial, c, auth); err != nil {
		return err
	}
	if err := wsjson.Read(dial, c, &m); err != nil {
		return err
	}
	if m.Type != nodeproto.TypeWelcome {
		return errors.New("not welcomed")
	}
	slog.InfoContext(ctx, "connected to ModKitsu")
	go func() {
		tick := time.NewTicker(r.beat)
		defer tick.Stop()
		for wsjson.Write(ctx, c, nodeproto.RelayMessage{Type: nodeproto.TypeHeartbeat}) == nil {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
		_ = c.CloseNow()
	}()
	for {
		var m nodeproto.RelayMessage
		if err := wsjson.Read(ctx, c, &m); err != nil {
			return err
		}
		r.mu.Lock()
		switch {
		case m.Type == nodeproto.TypeAnswer:
			if answer := r.answers[m.Ask]; answer != nil {
				answer <- m
				delete(r.answers, m.Ask)
			}
		case m.Type == nodeproto.TypeDrop:
			if m.Node != nil && r.nodes[*m.Node] != nil {
				go func(c *quic.Conn) { _ = c.CloseWithError(0, "removed") }(r.nodes[*m.Node])
			}
			for _, s := range m.Slots {
				if p, ok := r.players[s.ID]; ok {
					go func() { _ = p.conn.Close() }()
				}
			}
		}
		r.mu.Unlock()
	}
}

// ask puts a question to ModKitsu. take runs with the lock held if the answer is
// good and ModKitsu still remembers having given it: after a reconnection it only
// knows what the relay held at that moment.
func (r *relay) ask(m nodeproto.RelayMessage, take func(nodeproto.RelayMessage)) (nodeproto.RelayMessage, error) {
	answer := make(chan nodeproto.RelayMessage, 1)
	r.mu.Lock()
	c := r.fleet
	r.asked++
	m.Ask = r.asked
	if c != nil {
		r.answers[m.Ask] = answer
	}
	r.mu.Unlock()
	if c == nil {
		return m, errAway
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.answers, m.Ask)
	}()
	if err := wsjson.Write(ctx, c, m); err != nil {
		return m, errAway
	}
	select {
	case out, ok := <-answer:
		if !ok {
			return m, errAway
		}
		if out.Error != "" {
			return out, nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fleet != c {
			return m, errAway
		}
		take(out)
		return out, nil
	case <-ctx.Done():
		// The answer may still come and count a player who is not here: start over.
		_ = c.CloseNow()
		return m, errAway
	}
}

func (r *relay) tell(m nodeproto.RelayMessage) {
	r.mu.Lock()
	c := r.fleet
	r.mu.Unlock()
	if c == nil {
		return // it hears what is left when it is back
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if wsjson.Write(ctx, c, m) != nil {
		_ = c.CloseNow()
	}
}

// node keeps the connection of a node, once ModKitsu says whose key it holds. TLS
// has proven by now that it does hold it.
func (r *relay) node(ctx context.Context, c *quic.Conn) {
	key, ok := c.ConnectionState().TLS.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
	if !ok {
		_ = c.CloseWithError(1, "not a node")
		return
	}
	var old *quic.Conn
	m, err := r.ask(nodeproto.RelayMessage{Type: nodeproto.TypeNode, Key: key}, func(m nodeproto.RelayMessage) {
		if m.Node != nil {
			old = r.nodes[*m.Node]
			r.nodes[*m.Node] = c
		}
	})
	if err != nil || m.Error != "" || m.Node == nil {
		_ = c.CloseWithError(1, "not accepted")
		return
	}
	if old != nil {
		_ = old.CloseWithError(0, "replaced")
	}
	slog.InfoContext(ctx, "node connected", "node", *m.Node)
	select {
	case <-c.Context().Done():
	case <-ctx.Done():
		_ = c.CloseWithError(0, "")
	}
	r.mu.Lock()
	gone := r.nodes[*m.Node] == c
	if gone {
		delete(r.nodes, *m.Node)
	}
	r.mu.Unlock()
	if gone {
		r.tell(nodeproto.RelayMessage{Type: nodeproto.TypeGone, Node: m.Node})
	}
}

// arrive takes a launcher: its ticket on one line, then the player's connection.
func (r *relay) arrive(ctx context.Context, raw net.Conn, inside func()) {
	defer inside()
	c := tls.Server(raw, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{r.cert}})
	defer func() { _ = c.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(hello))
	in := bufio.NewReaderSize(c, 4096)
	line, err := in.ReadSlice('\n')
	if err != nil || len(line) > 100 {
		return
	}
	ticket := strings.TrimSpace(string(line))
	first, login, err := handshake(in)
	if err != nil {
		return
	}

	var slot uuid.UUID
	defer func() {
		if slot == uuid.Nil {
			return
		}
		r.mu.Lock()
		delete(r.players, slot)
		r.mu.Unlock()
		r.tell(nodeproto.RelayMessage{Type: nodeproto.TypeLeft, Slot: &slot})
	}()
	var node *quic.Conn
	m, err := r.ask(nodeproto.RelayMessage{Type: nodeproto.TypeRedeem, Ticket: ticket, Login: login}, func(m nodeproto.RelayMessage) {
		if m.Node != nil {
			node = r.nodes[*m.Node]
		}
		if m.Slot != nil && len(m.Slots) == 1 {
			slot = *m.Slot
			r.players[slot] = player{m.Slots[0], c}
		}
	})
	inside()
	// refuse tells the player why. The server list has no place for it.
	refuse := func(why string) {
		if login {
			_ = c.SetDeadline(time.Now().Add(hello))
			_, _ = c.Write(disconnect(why))
			_ = c.CloseWrite()
			_, _ = io.Copy(io.Discard, io.LimitReader(in, 1<<16)) // closing on unread bytes would lose the message
		}
	}
	switch {
	case err != nil:
		refuse("The relay cannot reach ModKitsu right now. Try again soon.")
		return
	case m.Error != "":
		refuse(m.Error)
		return
	case node == nil || m.Server == nil || login && slot == uuid.Nil:
		refuse("The server's machine is not connected to this relay right now.")
		return
	}
	s, err := r.open(ctx, node, *m.Server)
	if err != nil {
		refuse("The server is not running.")
		return
	}
	// What was read ahead goes first.
	ahead, _ := in.Peek(in.Buffered())
	if _, err := s.Write(append(first, ahead...)); err != nil {
		_ = s.Close()
		return
	}
	if login {
		_ = c.SetDeadline(time.Time{})
	} else {
		_ = c.SetDeadline(time.Now().Add(looking))
	}
	tunnel.Pipe(c, s)
}

// open gets a stream to a server through its node.
func (r *relay) open(ctx context.Context, node *quic.Conn, server uuid.UUID) (tunnel.Stream, error) {
	ctx, cancel := context.WithTimeout(ctx, hello)
	defer cancel()
	raw, err := node.OpenStreamSync(ctx)
	if err != nil {
		return tunnel.Stream{}, err
	}
	s := tunnel.Stream{Stream: raw}
	_ = s.SetDeadline(time.Now().Add(hello))
	answer := []byte{tunnel.NotRunning}
	if _, err = s.Write(server[:]); err == nil {
		_, err = io.ReadFull(s, answer)
	}
	if err == nil && answer[0] != tunnel.Ready {
		err = errors.New("not running")
	}
	if err != nil {
		_ = s.Close()
		return s, err
	}
	return s, s.SetDeadline(time.Time{})
}
