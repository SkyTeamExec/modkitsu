package main

// Worlds: a game that somebody opened to their network, which friends reach through
// a relay. Their players take places of the plan of whoever hosts, like those of a
// server. ModKitsu keeps none of it: a world is gone with the line its host holds.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

type world struct {
	owner uuid.UUID
	code  string
	relay uuid.UUID // zero: the host has not connected yet
	until time.Time // when one that never connected is forgotten
}

const noWorld = "Nobody is playing under this code."

func newTicket() string {
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// openRelays lists those a new player may be sent to.
func (a *api) openRelays(r *http.Request) ([]nodeproto.Relay, error) {
	rows, _ := a.pool.Query(r.Context(), "SELECT id, address, pin FROM relays WHERE sign_key IS NOT NULL AND NOT draining ORDER BY id")
	return pgx.CollectRows(rows, pgx.RowToStructByPos[nodeproto.Relay])
}

// hostWorld gives a code to tell friends, and a ticket for the line that keeps the
// world open. One person has one world: a new one takes its place.
func (a *api) hostWorld(w http.ResponseWriter, r *http.Request) error {
	all, err := a.openRelays(r)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	owner, token, until := caller(r).UserID, newTicket(), time.Now().Add(ticketLife)
	code := strings.ToUpper(rand.Text()[:8])

	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	h := &a.hub.relays
	var relays []entry
	for _, x := range all {
		if h.links[x.ID] != nil {
			relays = append(relays, entry{Relay: x})
		}
	}
	if len(relays) == 0 {
		return httpx.Conflict("not_connected", "no relay is reachable right now")
	}
	for k, old := range h.worlds {
		if old.owner == owner || old.relay == uuid.Nil && time.Now().After(old.until) {
			a.hub.dropWorld(k)
		}
	}
	h.worlds[id] = world{owner: owner, code: code, until: until}
	h.tickets[token] = ticket{server: id, user: owner, until: until, world: true, host: true}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"code": code, "ticket": token, "expires_at": until, "relays": relays})
	return nil
}

// joinWorld gives whoever has the code a ticket for the relay that the host is on.
func (a *api) joinWorld(w http.ResponseWriter, r *http.Request) error {
	code := strings.ToUpper(r.PathValue("code"))
	all, err := a.openRelays(r)
	if err != nil {
		return err
	}
	token, until := newTicket(), time.Now().Add(ticketLife)

	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	h := &a.hub.relays
	for id, world := range h.worlds {
		if world.code != code {
			continue
		}
		for _, x := range all {
			if x.ID != world.relay {
				continue
			}
			h.tickets[token] = ticket{server: id, user: caller(r).UserID, until: until, world: true}
			httpx.WriteJSON(w, http.StatusCreated, map[string]any{"ticket": token, "expires_at": until, "relays": []entry{{Relay: x}}})
			return nil
		}
	}
	return &httpx.Error{Status: http.StatusNotFound, Code: "no_world", Detail: noWorld}
}

// redeemWorld says where the ticket of a world leads. The host's opens it on this
// relay; a guest's takes a place of the host's plan once they join.
func (a *api) redeemWorld(ctx context.Context, relay uuid.UUID, t ticket, m nodeproto.RelayMessage) (out nodeproto.RelayMessage, err error) {
	a.hub.mu.Lock()
	w, ok := a.hub.relays.worlds[t.server]
	if ok && t.host && m.Host {
		w.relay = relay
		a.hub.relays.worlds[t.server] = w
	}
	a.hub.mu.Unlock()
	if !ok || t.host != m.Host || w.relay != relay && !t.host {
		return nodeproto.RelayMessage{Error: noWorld}, nil
	}
	out.World = &t.server
	if t.host || !m.Login {
		return out, nil
	}
	return a.takePlace(ctx, slot{relay: relay, owner: w.owner, Slot: nodeproto.Slot{Server: t.server, User: t.user}}, out)
}

// dropWorld ends a world and everybody in it. It expects the lock.
func (h *hub) dropWorld(id uuid.UUID) {
	w, ok := h.relays.worlds[id]
	if !ok {
		return
	}
	delete(h.relays.worlds, id)
	for k, s := range h.relays.slots {
		if s.Server == id {
			h.dropSlot(k, s)
		}
	}
	if l := h.relays.links[w.relay]; l != nil {
		go tellRelay(l.conn, nodeproto.RelayMessage{Type: nodeproto.TypeDrop, World: &id})
	}
}
