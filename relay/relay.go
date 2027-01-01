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
	peers   map[uuid.UUID]*quic.Conn // connected relays
	known   map[uuid.UUID]known      // relays there are
	players map[uuid.UUID]player     // by slot
	worlds  map[uuid.UUID]*hostLine
	coming  map[string]chan arrival // lines of hosts on their way, by what they were asked with
}

type player struct {
	nodeproto.Slot
	conn net.Conn
}

func newRelay(s state) (*relay, error) {
	cert, err := s.certificate()
	return &relay{state: s, cert: cert, beat: 5 * time.Second, answers: map[uint64]chan nodeproto.RelayMessage{},
		nodes: map[uuid.UUID]*quic.Conn{}, peers: map[uuid.UUID]*quic.Conn{}, known: map[uuid.UUID]known{}, players: map[uuid.UUID]player{}, worlds: map[uuid.UUID]*hostLine{}, coming: map[string]chan arrival{}}, err
}

// serve runs until ctx ends or the relay is removed.
func (r *relay) serve(ctx context.Context, address string) error {
	tcp, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer func() { _ = tcp.Close() }()
	udp, err := quic.ListenAddr(tcp.Addr().String(), &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{tunnel.ALPN, tunnel.RelayALPN},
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
			if c.ConnectionState().TLS.NegotiatedProtocol == tunnel.RelayALPN {
				go r.called(ctx, c)
			} else {
				go r.node(ctx, c)
			}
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

var errRemoved = errors.New("this relay was removed from ModKitsu, or registered anew on another machine")

// keep holds the connection to ModKitsu. Players who are in stay in without it.
func (r *relay) keep(ctx context.Context) error {
	for attempt := 0; ; attempt++ {
		started := time.Now()
		err := r.link(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if websocket.CloseStatus(err) == nodeproto.RevokedStatus {
			return errRemoved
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
	life := ctx // the other relays stay without ModKitsu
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
	for id := range r.worlds {
		auth.Worlds = append(auth.Worlds, id)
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
		var g gauge
		g.start()
		for {
			figures, sent := g.read()
			figures.LatencyMS = r.ping(ctx, c)
			figures.NodeMS, figures.PeerMS = r.latencies()
			if wsjson.Write(ctx, c, nodeproto.RelayMessage{Type: nodeproto.TypeHeartbeat, Figures: &figures}) != nil {
				break
			}
			sent()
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
		if m.Type == nodeproto.TypePeers {
			r.meet(life, m.Peers)
			continue
		}
		r.mu.Lock()
		switch m.Type {
		case nodeproto.TypeAnswer:
			if answer := r.answers[m.Ask]; answer != nil {
				answer <- m
				delete(r.answers, m.Ask)
			}
		case nodeproto.TypeDrop:
			if m.Node != nil && r.nodes[*m.Node] != nil {
				go func(c *quic.Conn) { _ = c.CloseWithError(0, "removed") }(r.nodes[*m.Node])
			}
			if m.World != nil && r.worlds[*m.World] != nil {
				go func(c net.Conn) { _ = c.Close() }(r.worlds[*m.World].conn)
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

// Answers to a launcher that comes with a session. Words for the player follow the
// last two.
const (
	comeIn    byte = 0
	refused   byte = 1
	elsewhere byte = 2 // another relay may do better
)

// arrive takes a launcher: its ticket on one line, then the player's connection. With
// the id of a session behind the ticket, what follows is that: see tunnel.Session. With
// the word voice, it is packets of a voice chat: see tunnel.Packets. Those take no place.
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
	ticket, name, resumable := strings.Cut(strings.TrimSpace(string(line)), " ")
	question := nodeproto.RelayMessage{Type: nodeproto.TypeRedeem, Ticket: ticket, Login: true}
	var first []byte
	var call tunnel.Call
	voice := name == "voice"
	if name == "for" {
		r.answerGuest(ticket, c, in, inside)
		return
	}
	if name == "host" {
		question.Host, question.Login = true, false
	} else if voice {
		call.Session, question.Login = tunnel.Voice, false
	} else if resumable {
		session, err := uuid.Parse(name)
		if err != nil || session == uuid.Nil || session == tunnel.Voice {
			return
		}
		question.Session = &session
	} else if first, question.Login, err = handshake(in); err != nil {
		return
	}
	login := question.Login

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
	m, err := r.ask(question, func(m nodeproto.RelayMessage) {
		if m.Slot != nil && len(m.Slots) == 1 {
			call.Session = m.Slots[0].Session
			slot = *m.Slot
			r.players[slot] = player{m.Slots[0], c}
		}
	})
	inside()
	// refuse tells the player why. The server list has no place for it.
	refuse := func(code byte, why string) {
		if login || voice {
			_ = c.SetDeadline(time.Now().Add(hello))
			if resumable {
				_, _ = c.Write(append([]byte{code}, why...))
			} else {
				_, _ = c.Write(disconnect(why))
			}
			_ = c.CloseWrite()
			_, _ = io.Copy(io.Discard, io.LimitReader(in, 1<<16)) // closing on unread bytes would lose the message
		}
	}
	if question.Host && (err != nil || m.Error != "" || m.World == nil) {
		why := m.Error
		if err != nil {
			why = "The relay cannot reach ModKitsu right now. Try again soon."
		}
		_, _ = c.Write(append([]byte{refused}, why...))
		return
	}
	switch {
	case err == nil && m.Error == "" && m.World != nil:
		if question.Host {
			r.hold(*m.World, c, in)
		} else {
			r.visit(*m.World, c, in, first, login, refuse)
		}
		return
	case err != nil:
		refuse(elsewhere, "The relay cannot reach ModKitsu right now. Try again soon.")
		return
	case m.Error != "":
		refuse(refused, m.Error)
		return
	case m.Node == nil || m.Server == nil || login && slot == uuid.Nil || resumable != (call.Session != uuid.Nil):
		refuse(elsewhere, "The server's machine is not connected to this relay right now.")
		return
	}
	call.Server = *m.Server
	s, err := r.reach(ctx, *m.Node, m.Ways, call)
	if errors.Is(err, errNotRunning) {
		refuse(refused, "The server is not running.")
		return
	}
	if err != nil {
		refuse(elsewhere, "The server's machine is not connected to this relay right now.")
		return
	}
	if resumable {
		if _, err := c.Write([]byte{comeIn}); err != nil {
			_ = s.Close()
			return
		}
	}
	// What was read ahead goes first.
	ahead, _ := in.Peek(in.Buffered())
	if _, err := s.Write(append(first, ahead...)); err != nil {
		_ = s.Close()
		return
	}
	if login || voice {
		_ = c.SetDeadline(time.Time{})
	} else {
		_ = c.SetDeadline(time.Now().Add(looking))
	}
	tunnel.Pipe(c, s)
}
