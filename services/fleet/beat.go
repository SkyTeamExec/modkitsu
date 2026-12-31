package main

// What open pages show of a node and its servers without asking again and again.

import (
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// beat goes to one person after a heartbeat, with what their roles let them see.
type beat struct {
	Node    *nodeBeat    `json:"node,omitempty"` // only for its owner
	Servers []serverBeat `json:"servers"`
}

type nodeBeat struct {
	ID     uuid.UUID        `json:"id"`
	Usage  *nodeproto.Usage `json:"usage"`
	Sample *sample          `json:"sample,omitempty"` // if the graphs got a new one
}

type serverBeat struct {
	ID       uuid.UUID `json:"id"`
	Status   string    `json:"status"`
	MemoryMB int       `json:"memory_used_mb"`
	Players  int       `json:"players"`
	Most     int       `json:"players_most"`
	Sample   *sample   `json:"sample,omitempty"`
}

// tellBeat sends what a heartbeat brought to whoever may see it. samples are the new ones, by id.
func (a *api) tellBeat(ctx context.Context, node uuid.UUID, usage *nodeproto.Usage, samples map[uuid.UUID]*sample) {
	var owner uuid.UUID
	if err := a.pool.QueryRow(ctx, "SELECT owner_id FROM nodes WHERE id = $1", node).Scan(&owner); err != nil {
		slog.WarnContext(ctx, "open pages get no figures", "error", err)
		return
	}
	rows, _ := a.pool.Query(ctx, `SELECT s.id, s.owner_id, s.status, s.memory_used_mb, s.players, s.players_most,
			m.user_id, coalesce(m.role, ''), coalesce(m.granted, '{}'), coalesce(m.revoked, '{}')
		FROM servers s LEFT JOIN members m ON m.scope_id IN (s.id, s.node_id) AND m.accepted_at IS NOT NULL
		WHERE s.node_id = $1 ORDER BY s.id`, node)
	type who struct{ user, server uuid.UUID }
	have, taken := map[who][]string{}, map[who][]string{}
	var servers []serverBeat
	out := map[uuid.UUID]*beat{owner: {Node: &nodeBeat{node, usage, samples[node]}, Servers: []serverBeat{}}}
	var s serverBeat
	var its uuid.UUID
	var user *uuid.UUID
	var role string
	var granted, revoked []string
	_, err := pgx.ForEachRow(rows, []any{&s.ID, &its, &s.Status, &s.MemoryMB, &s.Players, &s.Most, &user, &role, &granted, &revoked}, func() error {
		if len(servers) == 0 || servers[len(servers)-1].ID != s.ID {
			servers = append(servers, s)
			have[who{its, s.ID}] = ownerPermissions()
		}
		if user != nil && *user != its {
			w := who{*user, s.ID}
			have[w] = append(append(have[w], rolePermissions[role]...), granted...)
			taken[w] = append(taken[w], revoked...)
		}
		return nil
	})
	if err != nil {
		slog.WarnContext(ctx, "open pages get no figures", "error", err)
		return
	}
	for _, s := range servers {
		for w, may := range have {
			if w.server != s.ID {
				continue
			}
			may = slices.DeleteFunc(may, func(p string) bool { return slices.Contains(taken[w], p) })
			if len(may) == 0 {
				continue
			}
			if out[w.user] == nil {
				out[w.user] = &beat{}
			}
			mine := s
			if slices.Contains(may, permConsoleRead) {
				mine.Sample = samples[s.ID]
			}
			out[w.user].Servers = append(out[w.user].Servers, mine)
		}
	}
	for user, b := range out {
		event.TellUsers(ctx, []uuid.UUID{user}, b)
	}
}
