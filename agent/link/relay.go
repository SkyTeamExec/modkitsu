package link

// The way in for players of servers that no port was opened for: this node dials
// the relays, and they hand it one stream for each player.

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

type relays struct {
	mu      sync.Mutex
	servers []uuid.UUID
	open    map[nodeproto.Relay]context.CancelFunc
	// The players who came with a session, and which of the ways they took is the latest.
	sessions map[tunnel.Call]*held
}

type held struct {
	*tunnel.Session
	turn int
}

// relay makes the tunnels those that ModKitsu named, and leaves the ones that stay.
func (c *Client) relay(ctx context.Context, now nodeproto.Relayed) {
	r := &c.relays
	r.mu.Lock()
	defer r.mu.Unlock()
	r.servers = now.Servers
	if r.open == nil {
		r.open = map[nodeproto.Relay]context.CancelFunc{}
	}
	for to, stop := range r.open {
		if !slices.Contains(now.Relays, to) {
			stop()
			delete(r.open, to)
		}
	}
	for _, to := range now.Relays {
		if r.open[to] == nil {
			tunnels, stop := context.WithCancel(ctx)
			r.open[to] = stop
			go tunnel.Keep(tunnels, to.Address, func(ctx context.Context) error { return c.tunnel(ctx, to) })
		}
	}
}

func (c *Client) tunnel(ctx context.Context, to nodeproto.Relay) error {
	me, err := tunnel.Certificate(c.State.Sign) // the relay asks ModKitsu whose key this is
	if err != nil {
		return err
	}
	conn, err := tunnel.Dial(ctx, to.Address, to.Pin, tunnel.ALPN, me)
	if err != nil {
		return err
	}
	defer func() { _ = conn.CloseWithError(0, "") }()
	slog.InfoContext(ctx, "relay connected", "relay", to.Address)
	for {
		s, err := conn.AcceptStream(ctx)
		if err != nil {
			return err
		}
		go c.player(ctx, tunnel.Stream{Stream: s})
	}
}

// away is how long a player's connection to the server is kept for when they come back
// over another relay. Minecraft itself gives up after 30 seconds of silence.
const away = 30 * time.Second

// player connects one stream to the server it names.
func (c *Client) player(ctx context.Context, s tunnel.Stream) {
	defer func() { _ = s.Close() }()
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	var call tunnel.Call
	if err := binary.Read(s, binary.BigEndian, &call); err != nil {
		return
	}
	if call.Session != uuid.Nil && call.Session != tunnel.Voice {
		c.resume(ctx, s, call)
		return
	}
	network := "tcp"
	if call.Session == tunnel.Voice {
		network = "udp"
	}
	server, err := c.local(ctx, network, call.Server)
	if err != nil {
		_, _ = s.Write([]byte{tunnel.NotRunning})
		return
	}
	defer func() { _ = server.Close() }()
	if _, err := s.Write([]byte{tunnel.Ready}); err != nil {
		return
	}
	if call.Session == tunnel.Voice {
		tunnel.Packets(s, server, away)
		return
	}
	_ = s.SetDeadline(time.Time{})
	tunnel.Pipe(server.(*net.TCPConn), s)
}

// resume goes on with a session, or begins it.
func (c *Client) resume(ctx context.Context, way tunnel.Stream, call tunnel.Call) {
	r := &c.relays
	r.mu.Lock()
	known := r.sessions[call] != nil
	r.mu.Unlock()
	var server net.Conn
	if !known {
		var err error
		if server, err = c.local(ctx, "tcp", call.Server); err != nil {
			_, _ = way.Write([]byte{tunnel.NotRunning})
			return
		}
	}
	greeting := tunnel.Greeting{}
	_, err := way.Write([]byte{tunnel.Ready})
	if err == nil {
		greeting, err = tunnel.ReadGreeting(way)
	}

	if err != nil { // another way was faster
		if server != nil {
			_ = server.Close()
		}
		return
	}
	r.mu.Lock()
	h := r.sessions[call]
	if h == nil && server != nil && greeting.Fresh() {
		h = &held{Session: tunnel.NewSession(server.(*net.TCPConn))}
		server = nil
		if r.sessions == nil {
			r.sessions = map[tunnel.Call]*held{}
		}
		r.sessions[call] = h
	}
	turn := 0
	if h != nil {
		h.turn++
		turn = h.turn
	}
	r.mu.Unlock()
	if server != nil {
		_ = server.Close()
	}
	if h == nil {
		_ = tunnel.Refuse(way)
		return
	}
	err = h.Answer(way, greeting)
	forget := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if h.turn == turn { // nobody came back since
			delete(r.sessions, call)
			h.Close()
		}
	}
	if h.Done() {
		forget()
		return
	}
	slog.InfoContext(ctx, "player lost their way", "server", call.Server, "error", err)
	time.AfterFunc(away, forget)
}

// local connects to a server on this machine, if it is one that uses the relay. Voice chat
// is at the same port: see host.voice.
func (c *Client) local(ctx context.Context, network string, id uuid.UUID) (net.Conn, error) {
	c.relays.mu.Lock()
	known := slices.Contains(c.relays.servers, id)
	c.relays.mu.Unlock()
	c.mu.Lock()
	port := c.ports[id]
	c.mu.Unlock()
	if !known || port == 0 {
		return nil, errors.New("no such server")
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}
