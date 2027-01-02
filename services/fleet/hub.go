package main

// The connections of the agents and the commands sent over them.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const silence = 30 * time.Second // a node that says nothing this long is gone

var errOffline = httpx.Conflict("node_offline", "the node is not connected")

var errTimeout = &httpx.Error{Status: http.StatusGatewayTimeout, Code: "node_timeout", Detail: "the node did not answer in time"}

// hub knows the connected nodes.
// ponytail: in memory, so fleet runs as one replica; split the gateway off and
// route through NATS when one is not enough.
type hub struct {
	mu      sync.Mutex
	nodes   map[uuid.UUID]*websocket.Conn
	waiting map[uuid.UUID]chan nodeproto.Result // by command
	streams map[uuid.UUID]*stream               // consoles being read
	carried map[string]*carry                   // files on their way, by token
	relays  relayHub
}

func newHub() *hub {
	return &hub{nodes: map[uuid.UUID]*websocket.Conn{}, waiting: map[uuid.UUID]chan nodeproto.Result{},
		streams: map[uuid.UUID]*stream{}, carried: map[string]*carry{}, relays: newRelayHub()}
}

func (h *hub) conn(node uuid.UUID) *websocket.Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.nodes[node]
}

// connected are the nodes that are; never nil, which SQL would take for "not known".
func (h *hub) connected() []uuid.UUID {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.AppendSeq(make([]uuid.UUID, 0, len(h.nodes)), maps.Keys(h.nodes))
}

// join makes c the connection of node; a node has one.
func (h *hub) join(node uuid.UUID, c *websocket.Conn) {
	h.mu.Lock()
	old := h.nodes[node]
	h.nodes[node] = c
	if old != nil {
		h.drop(node)
	}
	h.mu.Unlock()
	if old != nil {
		_ = old.CloseNow()
	}
}

func (h *hub) leave(node uuid.UUID, c *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.nodes[node] == c {
		delete(h.nodes, node)
		h.drop(node)
	}
}

// revoke tells a connected node that it was removed.
func (h *hub) revoke(node uuid.UUID) {
	h.mu.Lock()
	c := h.nodes[node]
	delete(h.nodes, node)
	h.drop(node)
	h.mu.Unlock()
	if c != nil {
		// Close waits for the other end to answer; the request need not.
		go func() { _ = c.Close(nodeproto.RevokedStatus, "removed") }()
	}
}

// agent is the endpoint a node keeps open.
func (a *api) agent(w http.ResponseWriter, r *http.Request) error {
	// Accept refuses other origins, so no web page can speak as a node.
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil // already answered
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(1 << 20)
	// The request context says nothing once the connection is hijacked.
	ctx := context.WithoutCancel(r.Context())

	node, err := a.signIn(ctx, c, countryOf(r))
	if err != nil {
		slog.InfoContext(ctx, "agent refused", "error", err)
		_ = c.Close(websocket.StatusPolicyViolation, "not signed in")
		return nil
	}
	a.hub.join(node, c)
	event.Changed(ctx, a.viewers(ctx, node)...)
	event.Tell(ctx, event.LiveFleet, nil)
	defer func() {
		a.hub.leave(node, c)
		event.Changed(ctx, a.viewers(ctx, node)...)
		event.Tell(ctx, event.LiveFleet, nil)
	}()
	a.deliverQueued(ctx, node, c)
	a.tellRelayed(ctx, node)
	a.autoUpdate(ctx, node)

	for {
		var m nodeproto.Message
		read, cancel := context.WithTimeout(ctx, silence)
		err := wsjson.Read(read, c, &m)
		cancel()
		if err != nil {
			return nil
		}
		switch {
		case m.Type == nodeproto.TypeHeartbeat:
			tag, err := a.pool.Exec(ctx, "UPDATE nodes SET last_seen_at = now(), offline_told = false, usage = $2 WHERE id = $1 AND revoked_at IS NULL", node, figures(m.Usage))
			if err != nil {
				slog.ErrorContext(ctx, "heartbeat", "error", err)
			} else if tag.RowsAffected() == 0 { // removed by another path, such as an erased account
				_ = c.Close(nodeproto.RevokedStatus, "removed")
				return nil
			}
			if u := m.Usage; u != nil {
				samples := map[uuid.UUID]*sample{}
				samples[node] = a.metrics.add(node, sample{At: time.Now(), CPU: u.CPUPercent, MemoryMB: u.MemoryUsedMB,
					ReceivedBytes: u.ReceivedBytes, SentBytes: u.SentBytes, ReadBytes: u.ReadBytes, WrittenBytes: u.WrittenBytes,
					DiskMB: max(u.DiskTotalMB-u.DiskFreeMB, 0)})
				if err := a.states(ctx, node, m.Usage.Servers, samples); err != nil {
					slog.ErrorContext(ctx, "server states", "error", err)
				}
				a.tellBeat(ctx, node, figures(u), samples)
			}
		case m.Type == nodeproto.TypeLines && m.Stream != nil:
			a.hub.lines(node, *m.Stream, m.Lines)
		case m.Type == nodeproto.TypeEnded && m.Stream != nil:
			a.hub.end(node, *m.Stream)
		case m.Type == nodeproto.TypeResult && m.Result != nil:
			if err := a.finish(ctx, node, *m.Result); err != nil {
				slog.ErrorContext(ctx, "result", "error", err)
			}
		}
	}
}

func (a *api) signIn(ctx context.Context, c *websocket.Conn, country string) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce)
	if err := wsjson.Write(ctx, c, nodeproto.Message{Type: nodeproto.TypeChallenge, Nonce: nonce}); err != nil {
		return uuid.Nil, err
	}
	var m nodeproto.Message
	if err := wsjson.Read(ctx, c, &m); err != nil {
		return uuid.Nil, err
	}
	if m.Type != nodeproto.TypeAuth || m.NodeID == nil || m.Hello == nil || !sane(*m.Hello) {
		return uuid.Nil, errors.New("no sign in")
	}
	var key []byte
	var revoked bool
	err := a.pool.QueryRow(ctx, "SELECT sign_key, revoked_at IS NOT NULL FROM nodes WHERE id = $1", *m.NodeID).Scan(&key, &revoked)
	if err != nil {
		return uuid.Nil, err
	}
	if !nodeproto.Verify(key, *m.NodeID, nonce, m.Signature) {
		return uuid.Nil, errors.New("wrong signature")
	}
	if revoked {
		_ = c.Close(nodeproto.RevokedStatus, "removed")
		return uuid.Nil, errors.New("removed node")
	}
	if _, err := a.pool.Exec(ctx, "UPDATE nodes SET info = $2, last_seen_at = now(), country = coalesce(nullif($3, ''), country) WHERE id = $1", *m.NodeID, m.Hello, country); err != nil {
		return uuid.Nil, err
	}
	return *m.NodeID, wsjson.Write(ctx, c, nodeproto.Message{Type: nodeproto.TypeWelcome})
}

func (a *api) deliverQueued(ctx context.Context, node uuid.UUID, c *websocket.Conn) {
	if _, err := a.pool.Exec(ctx, "UPDATE commands SET status = 'expired' WHERE node_id = $1 AND status IN ('queued', 'sent') AND deadline < now()", node); err != nil {
		slog.ErrorContext(ctx, "expire commands", "error", err)
		return
	}
	// Sent ones are sent again: the node answers a repeated command without redoing it.
	rows, _ := a.pool.Query(ctx, `SELECT id, server_id, kind, deadline, payload FROM commands
		WHERE node_id = $1 AND status IN ('queued', 'sent') ORDER BY created_at, id`, node)
	queued, err := pgx.CollectRows(rows, pgx.RowToStructByPos[nodeproto.Command])
	if err != nil {
		slog.ErrorContext(ctx, "queued commands", "error", err)
		return
	}
	for _, cmd := range queued {
		if err := a.send(ctx, c, cmd); err != nil {
			return
		}
	}
}

func (a *api) send(ctx context.Context, c *websocket.Conn, cmd nodeproto.Command) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Marked first: the answer may come before the write returns.
	if _, err := a.pool.Exec(ctx, "UPDATE commands SET status = 'sent' WHERE id = $1 AND status = 'queued'", cmd.ID); err != nil {
		return err
	}
	return wsjson.Write(ctx, c, nodeproto.Message{Type: nodeproto.TypeCommand, Command: &cmd})
}

// queue records a command; deliver sends it once the change that asked for it is in.
func queue(ctx context.Context, tx pgx.Tx, node uuid.UUID, server *uuid.UUID, actor uuid.UUID, kind string, payload any, ttl time.Duration) (cmd nodeproto.Command, err error) {
	cmd = nodeproto.Command{Server: server, Kind: kind, Deadline: time.Now().Add(ttl)}
	if cmd.ID, err = uuid.NewV7(); err != nil {
		return cmd, err
	}
	if payload != nil {
		if cmd.Payload, err = json.Marshal(payload); err != nil {
			return cmd, err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO commands (id, node_id, server_id, kind, payload, actor_id, deadline)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, cmd.ID, node, server, cmd.Kind, cmd.Payload, actor, cmd.Deadline)
	return cmd, err
}

// deliver sends a queued command if the node is there; else it waits its turn.
func (a *api) deliver(ctx context.Context, node uuid.UUID, cmd nodeproto.Command) {
	if c := a.hub.conn(node); c != nil {
		if err := a.send(ctx, c, cmd); err != nil {
			slog.WarnContext(ctx, "command not sent", "command", cmd.ID, "error", err)
		}
	}
}

// request queues a command of the node and delivers it; its answer comes on the
// channel. done forgets it.
func (a *api) request(ctx context.Context, node, actor uuid.UUID, kind string, payload any, ttl time.Duration) (answer <-chan nodeproto.Result, done func(), err error) {
	if a.hub.conn(node) == nil {
		return nil, nil, errOffline
	}
	var cmd nodeproto.Command
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) (err error) {
		cmd, err = queue(ctx, tx, node, nil, actor, kind, payload, ttl)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	out := make(chan nodeproto.Result, 1)
	a.hub.mu.Lock()
	a.hub.waiting[cmd.ID] = out
	a.hub.mu.Unlock()
	a.deliver(ctx, node, cmd)
	return out, func() {
		a.hub.mu.Lock()
		defer a.hub.mu.Unlock()
		delete(a.hub.waiting, cmd.ID)
	}, nil
}

// ask delivers a command and waits for the answer.
func (a *api) ask(ctx context.Context, node, actor uuid.UUID, kind string, payload any, wait time.Duration) (nodeproto.Result, error) {
	answer, done, err := a.request(ctx, node, actor, kind, payload, wait)
	if err != nil {
		return nodeproto.Result{}, err
	}
	defer done()
	select {
	case r := <-answer:
		return r, nil
	case <-time.After(wait):
		return nodeproto.Result{}, errTimeout
	case <-ctx.Done():
		return nodeproto.Result{}, ctx.Err()
	}
}

// finish records the answer of a node. A node can only answer its own commands.
func (a *api) finish(ctx context.Context, node uuid.UUID, r nodeproto.Result) error {
	status := "succeeded"
	if r.Error != "" {
		status = "failed"
	}
	tag, err := a.pool.Exec(ctx, `UPDATE commands SET status = $3, error = $4, result = $5
		WHERE id = $1 AND node_id = $2 AND status IN ('queued', 'sent')`, r.ID, node, status, clip(r.Error, 500), r.Data)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if err := a.installed(ctx, r); err != nil {
		return err
	}
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	if ch := a.hub.waiting[r.ID]; ch != nil {
		ch <- r
		delete(a.hub.waiting, r.ID)
	}
	return nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
