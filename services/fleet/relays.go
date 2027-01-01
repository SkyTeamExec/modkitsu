package main

// Relays: which there are, who may use them, and how many players do.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const ticketLife = time.Minute // the launcher asks for one for each connection

type relay struct {
	ID       uuid.UUID     `json:"id"`
	Name     string        `json:"name"`
	Country  string        `json:"country"`                          // two letters; empty: not known
	Fixed    bool          `json:"country_fixed" db:"country_fixed"` // chosen by an admin
	Address  string        `json:"address"`
	Version  string        `json:"version"`
	Draining bool          `json:"draining"`
	Enrolled bool          `json:"enrolled"`
	Token    *string       `json:"token"` // what registers it, until it is used or too old
	Until    *time.Time    `json:"token_until" db:"token_until"`
	LastSeen *time.Time    `json:"last_seen_at" db:"last_seen_at"`
	Created  time.Time     `json:"created_at" db:"created_at"`
	Online   bool          `json:"online" db:"-"`
	Nodes    int           `json:"nodes" db:"-"`
	Players  int           `json:"players" db:"-"`
	Figures  *relayFigures `json:"figures" db:"-"`
	Peers    []distance    `json:"peers" db:"-"` // relays it is connected to
}

type relayFigures struct {
	CPU           float64 `json:"cpu_percent"`
	MemoryMB      int     `json:"memory_mb"`
	MemoryTotalMB int     `json:"memory_total_mb"`
	LatencyMS     float64 `json:"latency_ms"` // to ModKitsu; 0: not measured
}

type distance struct {
	ID        uuid.UUID `json:"id"`
	LatencyMS float64   `json:"latency_ms"`
}

// codeLife is long enough to set up a machine first.
const codeLife = 7 * 24 * time.Hour

// relayCode is a new code for a relay to register with, and what it is looked up by.
func relayCode() (code string, hash []byte) {
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	code = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(code))
	return code, sum[:]
}

const relayColumns = "id, name, country, country_fixed, address, version, draining, sign_key IS NOT NULL AS enrolled, CASE WHEN token_until > now() THEN token END AS token, token_until, last_seen_at, created_at"

type ticket struct {
	server, user uuid.UUID
	until        time.Time
	// world says that server is one of the worlds; host, that this opens it.
	world, host bool
}

// slot is a player in a server; owner is whose plan it counts for.
type slot struct {
	nodeproto.Slot
	relay, node, owner uuid.UUID
}

type relayLink struct {
	conn  *websocket.Conn
	nodes map[uuid.UUID]bool // connected to it
	// country is where it connects from, and figures what it said last; nil: nothing yet.
	country string
	figures *nodeproto.Figures
}

// relayHub is what goes on in the relays now. Relays say it again when they
// reconnect, so a restart of fleet loses nothing but unused tickets.
// It shares the lock and the single replica of hub.
type relayHub struct {
	links   map[uuid.UUID]*relayLink
	tickets map[string]ticket
	slots   map[uuid.UUID]slot
	worlds  map[uuid.UUID]world
}

func newRelayHub() relayHub {
	return relayHub{links: map[uuid.UUID]*relayLink{}, tickets: map[string]ticket{}, slots: map[uuid.UUID]slot{}, worlds: map[uuid.UUID]world{}}
}

// fill adds what a relay does now. It expects the lock of hub.
func (h *relayHub) fill(r *relay) {
	r.Peers = []distance{}
	if l := h.links[r.ID]; l != nil {
		r.Online, r.Nodes = true, len(l.nodes)
		if f := l.figures; f != nil {
			r.Figures = &relayFigures{f.CPUPercent, f.MemoryMB, f.MemoryTotalMB, f.LatencyMS}
			for id, ms := range f.PeerMS {
				if h.links[id] != nil {
					r.Peers = append(r.Peers, distance{id, bounded(ms, 60_000)})
				}
			}
			slices.SortFunc(r.Peers, func(x, y distance) int { return slices.Compare(x.ID[:], y.ID[:]) })
		}
	}
	for _, s := range h.slots {
		if s.relay == r.ID {
			r.Players++
		}
	}
}

// kick ends the connections of the players that match.
func (h *hub) kick(match func(slot) bool) {
	h.mu.Lock()
	ended := map[*websocket.Conn][]nodeproto.Slot{}
	for _, s := range h.relays.slots {
		if l := h.relays.links[s.relay]; l != nil && match(s) {
			ended[l.conn] = append(ended[l.conn], s.Slot)
		}
	}
	h.mu.Unlock()
	for c, slots := range ended {
		go tellRelay(c, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, Slots: slots})
	}
}

// dropNode makes every relay hang up on a node that was removed.
func (h *hub) dropNode(node uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, l := range h.relays.links {
		if l.nodes[node] {
			go tellRelay(l.conn, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, Node: &node})
		}
	}
}

func tellRelay(c *websocket.Conn, m nodeproto.RelayMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c, m); err != nil {
		slog.WarnContext(ctx, "relay not told", "type", m.Type, "error", err)
	}
}

// relayed is what a node is told to hand to the relays: nothing if none of its
// servers uses them, so it then connects to none.
func (a *api) relayed(ctx context.Context, node uuid.UUID) (out nodeproto.Relayed, err error) {
	rows, _ := a.pool.Query(ctx, "SELECT id FROM servers WHERE node_id = $1 AND relay", node)
	if out.Servers, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil || len(out.Servers) == 0 {
		return out, err
	}
	rows, _ = a.pool.Query(ctx, "SELECT id, address, pin FROM relays WHERE sign_key IS NOT NULL ORDER BY id")
	out.Relays, err = pgx.CollectRows(rows, pgx.RowToStructByPos[nodeproto.Relay])
	return out, err
}

// tellRelayed sends a node, or all connected ones, what relayed says now.
func (a *api) tellRelayed(ctx context.Context, nodes ...uuid.UUID) {
	ctx = context.WithoutCancel(ctx)
	if len(nodes) == 0 {
		a.hub.mu.Lock()
		for id := range a.hub.nodes {
			nodes = append(nodes, id)
		}
		a.hub.mu.Unlock()
	}
	for _, node := range nodes {
		c := a.hub.conn(node)
		if c == nil {
			continue // told when it connects
		}
		out, err := a.relayed(ctx, node)
		if err == nil {
			write, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = wsjson.Write(write, c, nodeproto.Message{Type: nodeproto.TypeRelays, Relayed: &out})
			cancel()
		}
		if err != nil {
			slog.WarnContext(ctx, "node not told of relays", "node", node, "error", err)
		}
	}
}

// tellPeers names all relays to each connected one, or to those given.
func (a *api) tellPeers(ctx context.Context, relays ...uuid.UUID) {
	ctx = context.WithoutCancel(ctx)
	rows, _ := a.pool.Query(ctx, "SELECT id, address, pin FROM relays WHERE sign_key IS NOT NULL ORDER BY id")
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[nodeproto.Relay])
	if err != nil {
		slog.ErrorContext(ctx, "relays not told of each other", "error", err)
		return
	}
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	for id, l := range a.hub.relays.links {
		if len(relays) == 0 || slices.Contains(relays, id) {
			go tellRelay(l.conn, nodeproto.RelayMessage{Type: nodeproto.TypePeers, Peers: all})
		}
	}
}

// entry is a relay to join through, and how far the server is behind it.
type entry struct {
	nodeproto.Relay
	OnwardMS float64 `json:"onward_ms"`
}

// joinServer gives whoever may play a ticket and the relays to use it at, the
// least busy first. The launcher adds its own way to each and takes the shortest.
func (a *api) joinServer(w http.ResponseWriter, r *http.Request) error {
	s, err := a.joinable(r)
	if err != nil {
		return err
	}
	if !s.Relay {
		return httpx.Conflict("relay_off", "this server does not use the relay; join it at its address")
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT id, address, pin FROM relays WHERE sign_key IS NOT NULL AND NOT draining ORDER BY id")
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[nodeproto.Relay])
	if err != nil {
		return err
	}
	draining, err := a.draining(r.Context())
	if err != nil {
		return err
	}
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	until := time.Now().Add(ticketLife)

	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	h := &a.hub.relays
	players := map[uuid.UUID]int{}
	for _, s := range h.slots {
		players[s.relay]++
	}
	var relays []entry
	for _, x := range all {
		if ways, ms := h.ways(x.ID, s.NodeID, draining); len(ways) > 0 {
			relays = append(relays, entry{x, ms})
		}
	}
	if len(relays) == 0 {
		return httpx.Conflict("not_connected", "the server is not connected to a relay right now")
	}
	slices.SortStableFunc(relays, func(x, y entry) int { return players[x.ID] - players[y.ID] })
	for k, t := range h.tickets {
		if time.Now().After(t.until) {
			delete(h.tickets, k)
		}
	}
	h.tickets[token] = ticket{server: s.ID, user: caller(r).UserID, until: until}
	// A voice chat mod sends the player's packets to this port, where the launcher waits for them.
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"ticket": token, "expires_at": until, "relays": relays, "port": s.Port})
	return nil
}

const staleTicket = "This way in is no longer valid. Join again from the ModKitsu launcher."

// redeem says where a ticket leads. A login also takes one of the places that the
// plan of the server's owner has, across all relays.
func (a *api) redeem(ctx context.Context, relay uuid.UUID, m nodeproto.RelayMessage) (out nodeproto.RelayMessage, err error) {
	a.hub.mu.Lock()
	t, ok := a.hub.relays.tickets[m.Ticket]
	delete(a.hub.relays.tickets, m.Ticket)
	a.hub.mu.Unlock()
	if !ok || time.Now().After(t.until) {
		return nodeproto.RelayMessage{Error: staleTicket}, nil
	}
	if t.world {
		return a.redeemWorld(ctx, relay, t, m)
	}
	s := slot{relay: relay, Slot: nodeproto.Slot{Server: t.server, User: t.user}}
	var on bool
	err = a.pool.QueryRow(ctx, "SELECT node_id, owner_id, relay FROM servers WHERE id = $1", t.server).Scan(&s.node, &s.owner, &on)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !on {
		return nodeproto.RelayMessage{Error: staleTicket}, nil
	}
	if err != nil {
		return out, err
	}
	// Someone may have lost their role since they got the ticket.
	may, err := a.mayJoin(ctx, gameServer{ID: t.server, NodeID: s.node, OwnerID: s.owner}, t.user)
	if err != nil {
		return out, err
	}
	if !may {
		return nodeproto.RelayMessage{Error: staleTicket}, nil
	}
	draining, err := a.draining(ctx)
	if err != nil {
		return out, err
	}
	a.hub.mu.Lock()
	ways, _ := a.hub.relays.ways(relay, s.node, draining)
	a.hub.mu.Unlock()
	out = nodeproto.RelayMessage{Node: &s.node, Server: &t.server, Ways: ways}
	if !m.Login {
		return out, nil
	}
	if m.Session != nil {
		// Of this user only: knowing the session of somebody else is worth nothing.
		s.Session = uuid.NewSHA1(t.user, m.Session[:])
	}
	return a.takePlace(ctx, s, out)
}

// takePlace gives a player one of the places that the plan of s.owner has, across
// all relays, and says no where they are all taken.
func (a *api) takePlace(ctx context.Context, s slot, out nodeproto.RelayMessage) (nodeproto.RelayMessage, error) {
	p, err := a.planFor(ctx, a.pool, s.owner)
	if err != nil {
		return out, err
	}
	if s.ID, err = uuid.NewV7(); err != nil {
		return out, err
	}
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	if s.Session != uuid.Nil {
		// They come back over another way, so the place they had is this one.
		for k, old := range a.hub.relays.slots {
			if old.Session == s.Session && old.Server == s.Server {
				a.hub.dropSlot(k, old)
			}
		}
	}
	if limit := p.Limits.RelayPlayers; limit != nil {
		have := 0
		for _, other := range a.hub.relays.slots {
			if other.owner == s.owner {
				have++
			}
		}
		if have >= *limit {
			return nodeproto.RelayMessage{Error: fmt.Sprintf("The server is full: its owner's plan has room for %d players through the relay.", *limit)}, nil
		}
	}
	a.hub.relays.slots[s.ID] = s
	out.Slot, out.Slots = &s.ID, []nodeproto.Slot{s.Slot}
	return out, nil
}

// dropSlot expects the lock.
func (h *hub) dropSlot(k uuid.UUID, s slot) {
	delete(h.relays.slots, k)
	if l := h.relays.links[s.relay]; l != nil {
		go tellRelay(l.conn, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, Slots: []nodeproto.Slot{s.Slot}})
	}
}

// deaf is how long a relay may be silent: shorter than a node, as players wait for
// another way.
const deaf = 15 * time.Second

// countryOf is where a request came from, as Cloudflare says; empty: not known.
func countryOf(r *http.Request) string {
	if country := r.Header.Get("CF-IPCountry"); countryCode.MatchString(country) && country != "XX" {
		return country
	}
	return ""
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// serveRelay is the endpoint a relay keeps open.
func (a *api) serveRelay(w http.ResponseWriter, r *http.Request) error {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil // already answered
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(4 << 20)
	ctx := context.WithoutCancel(r.Context())
	country := countryOf(r)
	id, err := a.signInRelay(ctx, c, country)
	if err != nil {
		slog.InfoContext(ctx, "relay refused", "error", err)
		_ = c.Close(websocket.StatusPolicyViolation, "not signed in")
		return nil
	}
	event.Tell(ctx, event.LiveFleet, nil)
	defer event.Tell(ctx, event.LiveFleet, nil)
	defer func() {
		a.hub.mu.Lock()
		defer a.hub.mu.Unlock()
		if l := a.hub.relays.links[id]; l != nil && l.conn == c {
			a.hub.forgetRelay(id)
		}
	}()
	a.tellPeers(ctx, id)
	for {
		var m nodeproto.RelayMessage
		read, cancel := context.WithTimeout(ctx, deaf)
		err := wsjson.Read(read, c, &m)
		cancel()
		if err != nil {
			return nil
		}
		switch {
		case m.Type == nodeproto.TypeHeartbeat:
			tag, err := a.pool.Exec(ctx, "UPDATE relays SET last_seen_at = now() WHERE id = $1", id)
			if err != nil {
				slog.ErrorContext(ctx, "relay heartbeat", "error", err)
			} else if tag.RowsAffected() == 0 {
				_ = c.Close(nodeproto.RevokedStatus, "removed")
				return nil
			}
			if m.Figures != nil {
				if err := a.measured(ctx, id, *m.Figures); err != nil {
					slog.ErrorContext(ctx, "relay figures", "error", err)
				}
				event.Tell(ctx, event.LiveFleet, nil)
			}
		case m.Type == nodeproto.TypeNode:
			go a.answerRelay(ctx, c, m, func(ctx context.Context) (out nodeproto.RelayMessage, err error) {
				var node uuid.UUID
				err = a.pool.QueryRow(ctx, "SELECT id FROM nodes WHERE sign_key = $1 AND revoked_at IS NULL", m.Key).Scan(&node)
				if errors.Is(err, pgx.ErrNoRows) {
					return nodeproto.RelayMessage{Error: "unknown node"}, nil
				}
				if err != nil {
					return out, err
				}
				a.hub.mu.Lock()
				defer a.hub.mu.Unlock()
				if l := a.hub.relays.links[id]; l != nil && l.conn == c {
					l.nodes[node] = true
				}
				return nodeproto.RelayMessage{Node: &node}, nil
			})
		case m.Type == nodeproto.TypeRedeem:
			go a.answerRelay(ctx, c, m, func(ctx context.Context) (nodeproto.RelayMessage, error) { return a.redeem(ctx, id, m) })
		case m.Type == nodeproto.TypeGone && m.Node != nil:
			a.hub.mu.Lock()
			if l := a.hub.relays.links[id]; l != nil && l.conn == c {
				delete(l.nodes, *m.Node)
			}
			a.hub.mu.Unlock()
		case m.Type == nodeproto.TypeGone && m.World != nil:
			a.hub.mu.Lock()
			if a.hub.relays.worlds[*m.World].relay == id {
				a.hub.dropWorld(*m.World)
			}
			a.hub.mu.Unlock()
		case m.Type == nodeproto.TypeLeft && m.Slot != nil:
			a.hub.mu.Lock()
			if a.hub.relays.slots[*m.Slot].relay == id {
				delete(a.hub.relays.slots, *m.Slot)
			}
			a.hub.mu.Unlock()
		}
	}
}

// forgetRelay expects the lock. The players of a relay that is only cut off from
// fleet stay in; it says who they are when it is back.
func (h *hub) forgetRelay(id uuid.UUID) {
	delete(h.relays.links, id)
	for k, s := range h.relays.slots {
		if s.relay == id {
			delete(h.relays.slots, k)
		}
	}
}

// elsewhere says that a player went on over another relay since held was given; ids
// of slots grow with time. It expects the lock.
func (h *relayHub) elsewhere(held nodeproto.Slot) bool {
	for _, s := range h.slots {
		if held.Session != uuid.Nil && s.Session == held.Session && s.Server == held.Server && slices.Compare(s.ID[:], held.ID[:]) > 0 {
			return true
		}
	}
	return false
}

func (a *api) answerRelay(ctx context.Context, c *websocket.Conn, m nodeproto.RelayMessage, find func(context.Context) (nodeproto.RelayMessage, error)) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := find(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "relay question", "type", m.Type, "error", err)
		out = nodeproto.RelayMessage{Error: "ModKitsu has a problem right now. Try again soon."}
	}
	out.Type, out.Ask = nodeproto.TypeAnswer, m.Ask
	if err := wsjson.Write(ctx, c, out); err != nil {
		slog.WarnContext(ctx, "relay not answered", "error", err)
	}
}

func (a *api) signInRelay(ctx context.Context, c *websocket.Conn, country string) (id uuid.UUID, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce)
	if err := wsjson.Write(ctx, c, nodeproto.RelayMessage{Type: nodeproto.TypeChallenge, Nonce: nonce}); err != nil {
		return id, err
	}
	var m nodeproto.RelayMessage
	if err := wsjson.Read(ctx, c, &m); err != nil {
		return id, err
	}
	if m.Type != nodeproto.TypeAuth || m.RelayID == nil || !text(m.Version, 0, 60) {
		return id, errors.New("no sign in")
	}
	id = *m.RelayID
	var key []byte
	err = a.pool.QueryRow(ctx, "SELECT sign_key FROM relays WHERE id = $1 AND sign_key IS NOT NULL", id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = c.Close(nodeproto.RevokedStatus, "removed")
		return id, errors.New("removed relay")
	}
	if err != nil {
		return id, err
	}
	if !nodeproto.VerifyRelay(key, id, nonce, m.Signature) {
		return id, errors.New("wrong signature")
	}
	if _, err := a.pool.Exec(ctx, `UPDATE relays SET version = $2, last_seen_at = now(),
		country = CASE WHEN country_fixed OR $3::text = '' THEN country ELSE $3 END WHERE id = $1`, id, m.Version, country); err != nil {
		return id, err
	}
	// What it still carries; servers that are gone meanwhile are dropped.
	servers := make([]uuid.UUID, len(m.Slots))
	for i, s := range m.Slots {
		servers[i] = s.Server
	}
	rows, _ := a.pool.Query(ctx, "SELECT id, node_id, owner_id FROM servers WHERE id = ANY($1) AND relay", servers)
	known := map[uuid.UUID]slot{}
	var server uuid.UUID
	var s slot
	if _, err := pgx.ForEachRow(rows, []any{&server, &s.node, &s.owner}, func() error { known[server] = s; return nil }); err != nil {
		return id, err
	}
	rows, _ = a.pool.Query(ctx, "SELECT id FROM nodes WHERE id = ANY($1) AND revoked_at IS NULL", m.Nodes)
	nodes, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return id, err
	}

	a.hub.mu.Lock()
	old := a.hub.relays.links[id]
	a.hub.forgetRelay(id)
	link := &relayLink{conn: c, nodes: map[uuid.UUID]bool{}, country: country}
	for _, n := range nodes {
		link.nodes[n] = true
	}
	// The worlds it still holds stay open; any other of this relay is over.
	for k, w := range a.hub.relays.worlds {
		if w.relay == id {
			if slices.Contains(m.Worlds, k) {
				known[k] = slot{owner: w.owner}
			} else {
				delete(a.hub.relays.worlds, k)
			}
		}
	}
	var stale []nodeproto.Slot
	for _, held := range m.Slots {
		s, ok := known[held.Server]
		if !ok || a.hub.relays.elsewhere(held) {
			stale = append(stale, held)
			continue
		}
		s.Slot, s.relay = held, id
		a.hub.relays.slots[held.ID] = s
	}
	a.hub.relays.links[id] = link
	a.hub.mu.Unlock()
	if old != nil {
		_ = old.conn.CloseNow()
	}
	if err := wsjson.Write(ctx, c, nodeproto.RelayMessage{Type: nodeproto.TypeWelcome}); err != nil {
		return id, err
	}
	for _, n := range m.Nodes {
		if !link.nodes[n] {
			tellRelay(c, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, Node: &n})
		}
	}
	for _, held := range m.Worlds {
		if _, ok := known[held]; !ok { // ModKitsu has restarted since: its host opens it again
			tellRelay(c, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, World: &held})
		}
	}
	if len(stale) > 0 {
		tellRelay(c, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, Slots: stale})
	}
	return id, nil
}

// enrollRelay is called by a relay with the token an admin was given.
func (a *api) enrollRelay(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Token   string `json:"token"`
		SignKey []byte `json:"sign_key"`
		Pin     string `json:"pin"`
	}](w, r)
	if !ok {
		return nil
	}
	if len(in.SignKey) != 32 || len(in.Pin) != 2*sha256.Size {
		return httpx.Invalid("invalid_relay", "the relay sent something this version does not understand")
	}
	hash := sha256.Sum256([]byte(in.Token))
	var id uuid.UUID
	err := a.pool.QueryRow(r.Context(), `UPDATE relays SET sign_key = $2, pin = $3, token = NULL, token_hash = NULL, token_until = NULL
		WHERE token_hash = $1 AND token_until > now() RETURNING id`, hash[:], in.SignKey, in.Pin).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return &httpx.Error{Status: http.StatusUnauthorized, Code: "invalid_token", Detail: "this token is used, expired or unknown; make a new one"}
	}
	if err != nil {
		return err
	}
	a.hangUp(id) // the keys it had before are worth nothing now
	a.tellRelayed(r.Context())
	a.tellPeers(r.Context())
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"relay_id": id})
	return nil
}

func (a *api) listRelays(w http.ResponseWriter, r *http.Request) error {
	// Admins make relays by hand: a page of them is all there will be.
	rows, _ := a.pool.Query(r.Context(), "SELECT "+relayColumns+" FROM relays ORDER BY created_at LIMIT 200")
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[relay])
	if err != nil {
		return err
	}
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	for i := range items {
		a.hub.relays.fill(&items[i])
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

type relayInput struct {
	Name     *string `json:"name"`
	Country  *string `json:"country"` // empty: where it connects from
	Address  *string `json:"address"`
	Draining *bool   `json:"draining"`
}

func (in *relayInput) check() error {
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if !text(*in.Name, 1, 60) {
			return httpx.Invalid("invalid_name", "name must be 1 to 60 characters")
		}
	}
	if in.Country != nil && *in.Country != "" && !countryCode.MatchString(*in.Country) {
		return httpx.Invalid("invalid_country", "country is two letters, such as ID")
	}
	if in.Address != nil {
		host, port, err := net.SplitHostPort(strings.TrimSpace(*in.Address))
		n, bad := strconv.Atoi(port)
		if err != nil || bad != nil || n < 1 || n > 65535 || host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\@?#%") {
			return httpx.Invalid("invalid_address", "address is host:port, as players and nodes reach the relay")
		}
		*in.Address = net.JoinHostPort(host, port)
	}
	return nil
}

func (a *api) createRelay(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[relayInput](w, r)
	if !ok {
		return nil
	}
	if in.Name == nil || in.Address == nil {
		return httpx.Invalid("invalid_relay", "name and address are required")
	}
	if err := in.check(); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	token, hash := relayCode()
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO relays (id, name, country, country_fixed, address, token, token_hash, token_until)
			VALUES ($1, $2, coalesce($3, ''), coalesce($3, '') <> '', $4, $5, $6, now() + $7::interval)`, id, in.Name, in.Country, in.Address, token, hash, codeLife); err != nil {
			return err
		}
		return audit(ctx, tx, caller(r).UserID, "relay.create", id, nil)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "token": token})
	return nil
}

// recodeRelay makes a new code; the one before it no longer works. A relay that is
// connected stays so until the code is used, such as by another machine.
func (a *api) recodeRelay(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	token, hash := relayCode()
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE relays SET token = $2, token_hash = $3, token_until = now() + $4::interval WHERE id = $1", id, token, hash, codeLife)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit(ctx, tx, caller(r).UserID, "relay.code", id, nil)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "token": token})
	return nil
}

// hangUp ends the connection of a relay that is removed or registered anew.
func (a *api) hangUp(id uuid.UUID) {
	a.hub.mu.Lock()
	l := a.hub.relays.links[id]
	a.hub.forgetRelay(id)
	a.hub.mu.Unlock()
	if l != nil {
		go func() { _ = l.conn.Close(nodeproto.RevokedStatus, "removed") }()
	}
}

func (a *api) patchRelay(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[relayInput](w, r)
	if !ok {
		return nil
	}
	if err := in.check(); err != nil {
		return err
	}
	ctx := r.Context()
	seen := "" // where it connects from, if it is connected
	a.hub.mu.Lock()
	if l := a.hub.relays.links[id]; l != nil {
		seen = l.country
	}
	a.hub.mu.Unlock()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE relays SET name = coalesce($2, name),
			country = CASE $3::text WHEN '' THEN $6 ELSE coalesce($3, country) END, country_fixed = coalesce($3 <> '', country_fixed),
			address = coalesce($4, address), draining = coalesce($5, draining) WHERE id = $1`, id, in.Name, in.Country, in.Address, in.Draining, seen)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit(ctx, tx, caller(r).UserID, "relay.update", id, nil)
	})
	if err != nil {
		return err
	}
	if in.Address != nil {
		a.tellRelayed(ctx)
		a.tellPeers(ctx)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) deleteRelay(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM relays WHERE id = $1", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit(ctx, tx, caller(r).UserID, "relay.delete", id, nil)
	})
	if err != nil {
		return err
	}
	a.hangUp(id)
	a.tellRelayed(ctx)
	a.tellPeers(ctx)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
