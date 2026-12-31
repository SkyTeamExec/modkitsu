package main

// What administrators see of the platform: how much there is, who pays, and when
// that ends. It names no address of a node and shows no console and no file.

import (
	"net/http"
	"strconv"
	"strings"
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
		(SELECT count(*) FROM servers WHERE status = 'running' AND node_id = ANY($1)) AS servers_running,
		(SELECT count(*) FROM servers WHERE status IN ('crashed', 'failed')) AS servers_crashed,
		(SELECT coalesce(sum(memory_mb), 0) FROM servers WHERE status IN ('running', 'starting') AND node_id = ANY($1)) AS memory_mb,
		(SELECT count(DISTINCT owner_id) FROM nodes WHERE revoked_at IS NULL) AS owners,
		(SELECT count(*) FROM relays) AS relays,
		(SELECT count(*) FROM user_plans WHERE expires_at IS NULL OR expires_at > now()) AS holders,
		(SELECT count(*) FROM user_plans WHERE expires_at BETWEEN now() AND now() + interval '7 days') AS due_soon`, a.hub.connected())
	o, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[overview])
	if err != nil {
		return err
	}
	rows, _ = a.pool.Query(ctx, `SELECT to_char(m, 'YYYY-MM'), coalesce(sum(p.cents) FILTER (WHERE p.refunded_at IS NULL), 0)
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
	Online    bool             `json:"online"`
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
	// Online is whether PayPal took it; else somebody wrote it down.
	Online     bool       `json:"online"`
	RefundedAt *time.Time `json:"refunded_at"`
}

// filters narrow a list: ?q= in the name, ?status= (several with commas), ?node_id=,
// ?owner_id= and ?online=. A list ignores those that it does not have.
type filters struct {
	q, status   string
	node, owner *uuid.UUID
	online      *bool
	connected   []uuid.UUID // the nodes that are
}

func (a *api) filters(r *http.Request) (f filters, err error) {
	q := r.URL.Query()
	f.q, f.status = strings.TrimSpace(q.Get("q")), q.Get("status")
	if !text(f.q, 0, 60) || !text(f.status, 0, 100) {
		return f, httpx.Invalid("invalid_filter", "q is at most 60 characters")
	}
	for name, to := range map[string]**uuid.UUID{"node_id": &f.node, "owner_id": &f.owner} {
		if v := q.Get(name); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return f, httpx.Invalid("invalid_filter", name+" is not an id")
			}
			*to = &id
		}
	}
	if v := q.Get("online"); v != "" {
		on, err := strconv.ParseBool(v)
		if err != nil {
			return f, httpx.Invalid("invalid_filter", "online is true or false")
		}
		f.online = &on
	}
	f.connected = a.hub.connected()
	return f, nil
}

// adminList answers with a page of rows by id, newest first. sql takes the id to
// go on before as $1, how many as $2, and then more.
func adminList[T any](a *api, sql string, id func(T) uuid.UUID, more ...any) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		limit, before, err := paging(r)
		if err != nil {
			return err
		}
		rows, _ := a.pool.Query(r.Context(), sql, append([]any{before, limit + 1}, more...)...)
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
	f, err := a.filters(r)
	if err != nil {
		return err
	}
	return adminList(a, `SELECT id, owner_id, name, info, usage, id = ANY($5::uuid[]), (SELECT count(*) FROM servers s WHERE s.node_id = nodes.id), last_seen_at, created_at
		FROM nodes WHERE revoked_at IS NULL AND id < $1 AND ($3 = '' OR strpos(lower(name), lower($3)) > 0)
		AND ($4::boolean IS NULL OR (id = ANY($5)) = $4) AND ($6::uuid IS NULL OR owner_id = $6) AND ($7::uuid IS NULL OR id = $7)
		ORDER BY id DESC LIMIT $2`, func(n adminNode) uuid.UUID { return n.ID }, f.q, f.online, f.connected, f.owner, f.node)(w, r)
}

func (a *api) allServers(w http.ResponseWriter, r *http.Request) error {
	f, err := a.filters(r)
	if err != nil {
		return err
	}
	return adminList(a, `SELECT id, owner_id, node_id, name, loader, game_version, `+shownStatus("$7")+`, memory_mb, relay, created_at
		FROM servers WHERE id < $1 AND ($3 = '' OR strpos(lower(name), lower($3)) > 0) AND ($4 = '' OR `+shownStatus("$7")+` = ANY(string_to_array($4, ',')))
		AND ($5::uuid IS NULL OR owner_id = $5) AND ($6::uuid IS NULL OR node_id = $6)
		ORDER BY id DESC LIMIT $2`, func(s adminServer) uuid.UUID { return s.ID }, f.q, f.status, f.owner, f.node, f.connected)(w, r)
}

func (a *api) listPayments(w http.ResponseWriter, r *http.Request) error {
	return adminList(a, `SELECT y.id, y.user_id, p.name, y.cents, y.paid_at, y.invoice_id IS NOT NULL, y.refunded_at FROM plan_payments y JOIN plans p ON p.id = y.plan_id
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
