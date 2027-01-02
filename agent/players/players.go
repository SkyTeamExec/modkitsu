// Package players is the way in for players of servers that no port was opened for: the
// node dials the relays, and they hand it one stream for each player.
//
// It runs as a program of its own (modkitsu-link.service), so that the agent can be
// replaced while people play. It knows only what the agent wrote down for it, and it
// imports as little as it can: it restarts only when something in here changes.
package players

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

// Relay is one to connect to.
type Relay struct {
	ID      uuid.UUID `json:"id"`
	Address string    `json:"address"`
	Pin     string    `json:"pin"`
}

// Routes are the relays, and the servers to hand to players with the port of each. A
// port of 0 is not known: the server takes no players meanwhile.
type Routes struct {
	Relays  []Relay           `json:"relays"`
	Servers map[uuid.UUID]int `json:"servers"`
}

// Save writes the routes whole, readable by their owner only.
func Save(path string, r Routes) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

func load(path string) (r Routes, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

// Link holds the connections to the relays.
type Link struct {
	Key ed25519.PrivateKey // of the node

	playing atomic.Int64 // streams of players

	mu      sync.Mutex
	servers map[uuid.UUID]int
	open    map[Relay]context.CancelFunc
	// The players who came with a session, and which of the ways they took is the latest.
	sessions map[tunnel.Call]*held
}

type held struct {
	*tunnel.Session
	turn int
}

// Follow keeps to the routes in the file at path until ctx ends.
func (l *Link) Follow(ctx context.Context, path string) {
	var last []byte
	for {
		if b, err := os.ReadFile(path); err == nil && !bytes.Equal(b, last) {
			var r Routes
			if err := json.Unmarshal(b, &r); err != nil {
				slog.WarnContext(ctx, "routes", "error", err)
			} else {
				l.Use(ctx, r)
			}
			last = b
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// MayStepAside tells whether this program, of version mine, should end so that the installed
// one takes over: nobody plays through it, or waits to come back.
func (l *Link) MayStepAside(mine, installed string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return installed != "" && installed != mine && l.playing.Load() == 0 && len(l.sessions) == 0
}

// Use makes the connections those that are named, and leaves the ones that stay.
func (l *Link) Use(ctx context.Context, now Routes) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.servers = now.Servers
	if l.open == nil {
		l.open = map[Relay]context.CancelFunc{}
	}
	for to, stop := range l.open {
		if !slices.Contains(now.Relays, to) {
			stop()
			delete(l.open, to)
		}
	}
	for _, to := range now.Relays {
		if l.open[to] == nil {
			tunnels, stop := context.WithCancel(ctx)
			l.open[to] = stop
			go tunnel.Keep(tunnels, to.Address, func(ctx context.Context) error { return l.dial(ctx, to) })
		}
	}
}

func (l *Link) dial(ctx context.Context, to Relay) error {
	me, err := tunnel.Certificate(l.Key) // the relay asks ModKitsu whose key this is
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
		go l.player(ctx, tunnel.Stream{Stream: s})
	}
}

// away is how long a player's connection to the server is kept for when they come back
// over another relay. Minecraft itself gives up after 30 seconds of silence.
const away = 30 * time.Second

// player connects one stream to the server it names.
func (l *Link) player(ctx context.Context, s tunnel.Stream) {
	defer func() { _ = s.Close() }()
	l.playing.Add(1)
	defer l.playing.Add(-1)
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	var call tunnel.Call
	if err := binary.Read(s, binary.BigEndian, &call); err != nil {
		return
	}
	if call.Session != uuid.Nil && call.Session != tunnel.Voice {
		l.resume(ctx, s, call)
		return
	}
	network := "tcp"
	if call.Session == tunnel.Voice {
		network = "udp"
	}
	server, err := l.local(ctx, network, call.Server)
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
func (l *Link) resume(ctx context.Context, way tunnel.Stream, call tunnel.Call) {
	r := l
	r.mu.Lock()
	known := r.sessions[call] != nil
	r.mu.Unlock()
	var server net.Conn
	if !known {
		var err error
		if server, err = l.local(ctx, "tcp", call.Server); err != nil {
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
func (l *Link) local(ctx context.Context, network string, id uuid.UUID) (net.Conn, error) {
	l.mu.Lock()
	port := l.servers[id]
	l.mu.Unlock()
	if port == 0 {
		return nil, errors.New("no such server")
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	return d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}
