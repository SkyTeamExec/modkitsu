package link

// The way in for players of servers that no port was opened for: this node dials
// the relays, and they hand it one stream for each player.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/quic-go/quic-go"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

type relays struct {
	mu      sync.Mutex
	servers []uuid.UUID
	open    map[nodeproto.Relay]context.CancelFunc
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
			go c.keepRelay(tunnels, to)
		}
	}
}

func (c *Client) keepRelay(ctx context.Context, to nodeproto.Relay) {
	for attempt := 0; ; attempt++ {
		started := time.Now()
		err := c.tunnel(ctx, to)
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "relay lost", "relay", to.Address, "error", err)
		if time.Since(started) > time.Minute {
			attempt = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(time.Duration(math.Pow(2, float64(min(attempt, 10))))*time.Second, time.Minute)):
		}
	}
}

func (c *Client) tunnel(ctx context.Context, to nodeproto.Relay) error {
	me, err := tunnel.Certificate(c.State.Sign) // the relay asks ModKitsu whose key this is
	if err != nil {
		return err
	}
	conn, err := quic.DialAddr(ctx, to.Address, &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{tunnel.ALPN},
		Certificates: []tls.Certificate{me},
		// Not less strict: exactly the one certificate that ModKitsu named is right.
		InsecureSkipVerify: true, //nolint:gosec // VerifyPeerCertificate below
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 || nodeproto.Pin(raw[0]) != to.Pin {
				return errors.New("this is not the relay ModKitsu named")
			}
			return nil
		}}, tunnel.Config())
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

// player connects one stream to the server it names.
func (c *Client) player(ctx context.Context, s tunnel.Stream) {
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	var id uuid.UUID
	if _, err := io.ReadFull(s, id[:]); err != nil {
		_ = s.Close()
		return
	}
	server, err := c.local(ctx, id)
	answer := tunnel.Ready
	if err != nil {
		answer = tunnel.NotRunning
	}
	if _, wrote := s.Write([]byte{answer}); wrote != nil || err != nil {
		_ = s.Close()
		if server != nil {
			_ = server.Close()
		}
		return
	}
	_ = s.SetDeadline(time.Time{})
	tunnel.Pipe(server, s)
}

// local connects to a server on this machine, if it is one that uses the relay.
func (c *Client) local(ctx context.Context, id uuid.UUID) (*net.TCPConn, error) {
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
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	return conn.(*net.TCPConn), nil
}
