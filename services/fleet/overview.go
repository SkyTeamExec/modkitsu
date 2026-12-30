package main

// What administrators see of the platform: how much there is, who pays, and when
// that ends. It names no address of a node and shows no console and no file.

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

type monthly struct {
	Month string `json:"month"` // 2026-12
	Cents int64  `json:"cents"`
}

type overview struct {
	Nodes          int       `json:"nodes"`
	NodesOnline    int       `json:"nodes_online" db:"-"`
	Servers        int       `json:"servers"`
	ServersRunning int       `json:"servers_running"`
	ServersCrashed int       `json:"servers_crashed"`
	MemoryMB       int       `json:"memory_mb" db:"memory_mb"`
	Owners         int       `json:"owners"`
	Relays         int       `json:"relays"`
	RelaysOnline   int       `json:"relays_online" db:"-"`
	Players        int       `json:"players" db:"-"`
	Holders        int       `json:"holders"`
	DueSoon        int       `json:"due_soon"`
	Income         []monthly `json:"income" db:"-"` // the last twelve months, oldest first
}

func (a *api) getOverview(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	rows, _ := a.pool.Query(ctx, `SELECT
		(SELECT count(*) FROM nodes WHERE revoked_at IS NULL) AS nodes,
		(SELECT count(*) FROM servers) AS servers,
		(SELECT count(*) FROM servers WHERE status = 'running') AS servers_running,
		(SELECT count(*) FROM servers WHERE status IN ('crashed', 'failed')) AS servers_crashed,
		(SELECT coalesce(sum(memory_mb), 0) FROM servers WHERE status IN ('running', 'starting')) AS memory_mb,
		(SELECT count(DISTINCT owner_id) FROM nodes WHERE revoked_at IS NULL) AS owners,
		(SELECT count(*) FROM relays) AS relays,
		(SELECT count(*) FROM user_plans WHERE expires_at IS NULL OR expires_at > now()) AS holders,
		(SELECT count(*) FROM user_plans WHERE expires_at BETWEEN now() AND now() + interval '7 days') AS due_soon`)
	o, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[overview])
	if err != nil {
		return err
	}
	rows, _ = a.pool.Query(ctx, `SELECT to_char(m, 'YYYY-MM'), coalesce(sum(p.cents), 0)
		FROM generate_series(date_trunc('month', now() AT TIME ZONE 'UTC') - interval '11 months', date_trunc('month', now() AT TIME ZONE 'UTC'), interval '1 month') m
		LEFT JOIN plan_payments p ON date_trunc('month', p.paid_at AT TIME ZONE 'UTC') = m
		GROUP BY m ORDER BY m`)
	if o.Income, err = pgx.CollectRows(rows, pgx.RowToStructByPos[monthly]); err != nil {
		return err
	}
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	o.NodesOnline, o.RelaysOnline, o.Players = len(a.hub.nodes), len(a.hub.relays.links), len(a.hub.relays.slots)
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}

type adminNode struct {
	ID        uuid.UUID        `json:"id"`
	OwnerID   uuid.UUID        `json:"owner_id"`
	Name      string           `json:"name"`
	Info      nodeproto.Hello  `json:"info"`
	Usage     *nodeproto.Usage `json:"usage"`
	Servers   int              `json:"servers"`
	LastSeen  *time.Time       `json:"last_seen_at"`
	CreatedAt time.Time        `json:"created_at"`
}

type adminServer struct {
	ID          uuid.UUID `json:"id"`
	OwnerID     uuid.UUID `json:"owner_id"`
	NodeID      uuid.UUID `json:"node_id"`
	Name        string    `json:"name"`
	Loader      string    `json:"loader"`
	GameVersion string    `json:"game_version"`
	Status      string    `json:"status"`
	MemoryMB    int       `json:"memory_mb"`
	Relay       bool      `json:"relay"`
	CreatedAt   time.Time `json:"created_at"`
}

type holder struct {
	UserID    uuid.UUID  `json:"user_id"`
	PlanID    uuid.UUID  `json:"plan_id"`
	Plan      string     `json:"plan"`
	GivenAt   time.Time  `json:"given_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type payment struct {
	ID     uuid.UUID  `json:"id"`
	UserID *uuid.UUID `json:"user_id"` // null once the account is gone
	Plan   string     `json:"plan"`
	Cents  int        `json:"cents"`
	PaidAt time.Time  `json:"paid_at"`
}

// adminList answers with a page of rows by id, newest first. sql takes the id to
// go on before as $1 and how many as $2.
func adminList[T any](a *api, sql string, id func(T) uuid.UUID) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		limit, before, err := paging(r)
		if err != nil {
			return err
		}
		rows, _ := a.pool.Query(r.Context(), sql, before, limit+1)
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
		if err != nil {
			return err
		}
		var next *uuid.UUID
		if len(items) > limit {
			items = items[:limit]
			last := id(items[limit-1])
			next = &last
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
		return nil
	}
}

func (a *api) allNodes(w http.ResponseWriter, r *http.Request) error {
	return adminList(a, `SELECT id, owner_id, name, info, usage, (SELECT count(*) FROM servers s WHERE s.node_id = nodes.id), last_seen_at, created_at
		FROM nodes WHERE revoked_at IS NULL AND id < $1 ORDER BY id DESC LIMIT $2`, func(n adminNode) uuid.UUID { return n.ID })(w, r)
}

func (a *api) allServers(w http.ResponseWriter, r *http.Request) error {
	return adminList(a, `SELECT id, owner_id, node_id, name, loader, game_version, status, memory_mb, relay, created_at
		FROM servers WHERE id < $1 ORDER BY id DESC LIMIT $2`, func(s adminServer) uuid.UUID { return s.ID })(w, r)
}

func (a *api) listPayments(w http.ResponseWriter, r *http.Request) error {
	return adminList(a, `SELECT y.id, y.user_id, p.name, y.cents, y.paid_at FROM plan_payments y JOIN plans p ON p.id = y.plan_id
		WHERE y.id < $1 ORDER BY y.id DESC LIMIT $2`, func(p payment) uuid.UUID { return p.ID })(w, r)
}

// listHolders is who has a plan that was given to them, the one that ends first on top.
func (a *api) listHolders(w http.ResponseWriter, r *http.Request) error {
	// ponytail: the 200 that end first; pages once more people pay.
	rows, _ := a.pool.Query(r.Context(), `SELECT u.user_id, u.plan_id, p.name, u.given_at, u.expires_at
		FROM user_plans u JOIN plans p ON p.id = u.plan_id
		WHERE u.expires_at IS NULL OR u.expires_at > now() - interval '30 days' ORDER BY u.expires_at NULLS LAST, u.user_id LIMIT 200`)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[holder])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}
