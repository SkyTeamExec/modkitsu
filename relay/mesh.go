package main

// The other relays. All are connected to each other, so that a player enters at the
// one near them and leaves at the one near the server, and so that there is another
// way when one is gone. At most one relay lies between.

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/quic-go/quic-go"

	"github.com/UnknowUser0/modkitsu/platform/machine"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

const (
	trying   = 3 * time.Second        // how long one way to a server may take
	patience = 700 * time.Millisecond // until the next one is tried as well
)

var errNotRunning = errors.New("the server is not running")

type known struct {
	nodeproto.Relay
	stop context.CancelFunc
}

// meet makes the relays that this one knows those that ModKitsu named.
func (r *relay) meet(life context.Context, now []nodeproto.Relay) {
	r.mu.Lock()
	defer r.mu.Unlock()
	named := map[uuid.UUID]nodeproto.Relay{}
	for _, p := range now {
		named[p.ID] = p
	}
	for id, k := range r.known {
		if named[id] != k.Relay {
			k.stop()
			delete(r.known, id)
		}
	}
	for id, p := range named {
		if _, ok := r.known[id]; ok || id == r.state.ID {
			continue
		}
		ctx, stop := context.WithCancel(life)
		r.known[id] = known{p, stop}
		if r.state.ID.String() < id.String() { // one of the two calls
			go tunnel.Keep(ctx, p.Address, func(ctx context.Context) error {
				c, err := tunnel.Dial(ctx, p.Address, p.Pin, tunnel.RelayALPN, r.cert)
				if err != nil {
					return err
				}
				return r.peer(ctx, id, c)
			})
		}
	}
}

// called takes the connection of another relay, if ModKitsu named its certificate.
func (r *relay) called(ctx context.Context, c *quic.Conn) {
	pin := nodeproto.Pin(c.ConnectionState().TLS.PeerCertificates[0].Raw)
	r.mu.Lock()
	var from uuid.UUID
	for id, k := range r.known {
		if k.Pin == pin {
			from = id
		}
	}
	r.mu.Unlock()
	if from == uuid.Nil {
		_ = c.CloseWithError(1, "not a relay")
		return
	}
	_ = r.peer(ctx, from, c)
}

// peer uses the connection to another relay until it ends.
func (r *relay) peer(ctx context.Context, id uuid.UUID, c *quic.Conn) error {
	defer func() { _ = c.CloseWithError(0, "") }()
	r.mu.Lock()
	k, ok := r.known[id]
	old := r.peers[id]
	if ok {
		r.peers[id] = c
	}
	r.mu.Unlock()
	if !ok {
		return errors.New("not a relay any more")
	}
	if old != nil {
		_ = old.CloseWithError(0, "replaced")
	}
	slog.InfoContext(ctx, "relay connected", "relay", k.Address)
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.peers[id] == c {
			delete(r.peers, id)
		}
	}()
	for {
		s, err := c.AcceptStream(ctx)
		if err != nil {
			return err
		}
		go r.forward(ctx, tunnel.Stream{Stream: s})
	}
}

// onward is what a stream between relays begins with.
type onward struct {
	Node uuid.UUID
	tunnel.Call
}

// forward hands a player of another relay to a node of this one.
func (r *relay) forward(ctx context.Context, from tunnel.Stream) {
	defer func() { _ = from.Close() }()
	_ = from.SetDeadline(time.Now().Add(hello))
	var to onward
	if err := binary.Read(from, binary.BigEndian, &to); err != nil {
		return
	}
	r.mu.Lock()
	node := r.nodes[to.Node]
	r.mu.Unlock()
	s, err := open(ctx, node, to.Call)
	if err != nil {
		answer := tunnel.NoWay
		if errors.Is(err, errNotRunning) {
			answer = tunnel.NotRunning
		}
		_, _ = from.Write([]byte{answer})
		return
	}
	if _, err := from.Write([]byte{tunnel.Ready}); err != nil {
		_ = s.Close()
		return
	}
	_ = from.SetDeadline(time.Time{})
	tunnel.Pipe(from, s)
}

// reach goes the ways to a node in their order until one leads to the server. The next
// one does not wait for the one before to fail: a machine that died says nothing.
func (r *relay) reach(ctx context.Context, node uuid.UUID, ways []uuid.UUID, call tunnel.Call) (tunnel.Stream, error) {
	type result struct {
		s   tunnel.Stream
		err error
	}
	results := make(chan result, len(ways))
	open := func(through uuid.UUID) {
		r.mu.Lock()
		conn, head := r.peers[through], any(onward{node, call})
		if through == r.state.ID {
			conn, head = r.nodes[node], call
		}
		r.mu.Unlock()
		s, err := open(ctx, conn, head)
		results <- result{s, err}
	}
	started, ended := 0, 0
	defer func() {
		go func() { // those that come too late
			for ; ended < started; ended++ {
				if late := <-results; late.err == nil {
					_ = late.s.Close()
				}
			}
		}()
	}()
	err := errors.New("no way to the node")
	next := time.NewTimer(0)
	defer next.Stop()
	for started < len(ways) || ended < started {
		select {
		case <-next.C:
			if started < len(ways) {
				go open(ways[started])
				started++
				next.Reset(patience)
			}
		case one := <-results:
			ended++
			if one.err == nil || errors.Is(one.err, errNotRunning) {
				return one.s, one.err
			}
			err = one.err
			next.Reset(0)
		}
	}
	return tunnel.Stream{}, err
}

// open gets a stream to a server from a node or from another relay.
func open(ctx context.Context, conn *quic.Conn, head any) (tunnel.Stream, error) {
	if conn == nil {
		return tunnel.Stream{}, errors.New("not connected")
	}
	ctx, cancel := context.WithTimeout(ctx, trying)
	defer cancel()
	raw, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return tunnel.Stream{}, err
	}
	s := tunnel.Stream{Stream: raw}
	_ = s.SetDeadline(time.Now().Add(trying))
	answer := []byte{tunnel.NoWay}
	if err = binary.Write(s, binary.BigEndian, head); err == nil {
		_, err = io.ReadFull(s, answer)
	}
	switch {
	case err != nil:
	case answer[0] == tunnel.NotRunning:
		err = errNotRunning
	case answer[0] != tunnel.Ready:
		err = errors.New("no way")
	}
	if err != nil {
		_ = s.Close()
		return s, err
	}
	return s, s.SetDeadline(time.Time{})
}

// latencies are the round trips to the nodes and relays, as QUIC measures them.
func (r *relay) latencies() (nodes, peers map[uuid.UUID]float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	of := func(conns map[uuid.UUID]*quic.Conn) map[uuid.UUID]float64 {
		out := map[uuid.UUID]float64{}
		for id, c := range conns {
			out[id] = ms(c.ConnectionStats().SmoothedRTT)
		}
		return out
	}
	return of(r.nodes), of(r.peers)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// ping measures the way to ModKitsu; 0 when there was no answer in time.
func (r *relay) ping(ctx context.Context, c *websocket.Conn) float64 {
	ctx, cancel := context.WithTimeout(ctx, r.beat)
	defer cancel()
	began := time.Now()
	if c.Ping(ctx) != nil {
		return 0
	}
	return ms(time.Since(began))
}

// gauge says what the machine used since the last figures that arrived.
type gauge struct {
	cpu            machine.CPU
	at             time.Time
	received, sent int64
}

func (g *gauge) start() {
	g.at = time.Now()
	g.cpu.Percent()
	g.received, g.sent = machine.Traffic("self")
}

// read returns the figures; done is called once they were sent.
func (g *gauge) read() (f nodeproto.Figures, done func()) {
	now := time.Now()
	received, sent := machine.Traffic("self")
	total := machine.Memory("MemTotal:")
	f = nodeproto.Figures{Seconds: now.Sub(g.at).Seconds(), CPUPercent: g.cpu.Percent(),
		MemoryMB: total - machine.Memory("MemAvailable:"), MemoryTotalMB: total,
		ReceivedBytes: max(received-g.received, 0), SentBytes: max(sent-g.sent, 0)}
	return f, func() { g.at, g.received, g.sent = now, received, sent }
}
