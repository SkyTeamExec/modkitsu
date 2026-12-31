package main

// What relays measure: their machine, their traffic, and how far everything is.

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	relaySamplesKept = "30 days"
	unmeasured       = 500.0 // ms, for a connection that is too new to know
	hop              = 5.0   // ms, what a relay in between costs
)

// bounded keeps a figure of a relay to what the database and the graphs can take.
func bounded(v, most float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return min(max(v, 0), most)
}

func saneFigures(f nodeproto.Figures) nodeproto.Figures {
	f.Seconds, f.CPUPercent, f.LatencyMS = bounded(f.Seconds, 86400), bounded(f.CPUPercent, 100), bounded(f.LatencyMS, 60_000)
	f.MemoryMB, f.MemoryTotalMB = min(max(f.MemoryMB, 0), 1<<30), min(max(f.MemoryTotalMB, 0), 1<<30)
	f.ReceivedBytes, f.SentBytes = min(max(f.ReceivedBytes, 0), 1<<50), min(max(f.SentBytes, 0), 1<<50)
	return f
}

// measured keeps the figures of a heartbeat.
func (a *api) measured(ctx context.Context, id uuid.UUID, f nodeproto.Figures) error {
	f = saneFigures(f)
	players := 0
	a.hub.mu.Lock()
	if l := a.hub.relays.links[id]; l != nil {
		l.figures = &f
	}
	for _, s := range a.hub.relays.slots {
		if s.relay == id {
			players++
		}
	}
	a.hub.mu.Unlock()
	latencies := 0
	if f.LatencyMS > 0 {
		latencies = 1
	}
	_, err := a.pool.Exec(ctx, `INSERT INTO relay_samples AS s VALUES ($1, date_trunc('minute', now()), 1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (relay_id, at) DO UPDATE SET beats = s.beats + 1, seconds = s.seconds + excluded.seconds,
			cpu_percent = s.cpu_percent + excluded.cpu_percent, memory_mb = s.memory_mb + excluded.memory_mb,
			players = greatest(s.players, excluded.players), received_bytes = s.received_bytes + excluded.received_bytes,
			sent_bytes = s.sent_bytes + excluded.sent_bytes, latency_ms = s.latency_ms + excluded.latency_ms,
			latencies = s.latencies + excluded.latencies`,
		id, f.Seconds, f.CPUPercent, f.MemoryMB, players, f.ReceivedBytes, f.SentBytes, f.LatencyMS, latencies)
	return err
}

func (a *api) pruneRelaySamples(ctx context.Context) error {
	_, err := a.pool.Exec(ctx, "DELETE FROM relay_samples WHERE at < now() - interval '"+relaySamplesKept+"'")
	return err
}

// ways are the relays over which a player who enters at from reaches a node, the
// fastest first; from itself stands for the direct way. ms is what the fastest takes.
// It expects the lock of hub.
func (h *relayHub) ways(from, node uuid.UUID, draining []uuid.UUID) (ids []uuid.UUID, ms float64) {
	entry := h.links[from]
	if entry == nil {
		return nil, 0
	}
	took := func(l *relayLink, of func(*nodeproto.Figures) map[uuid.UUID]float64, to uuid.UUID) float64 {
		if l.figures != nil {
			if v := of(l.figures)[to]; v > 0 {
				return v
			}
		}
		return unmeasured
	}
	nodes := func(f *nodeproto.Figures) map[uuid.UUID]float64 { return f.NodeMS }
	peers := func(f *nodeproto.Figures) map[uuid.UUID]float64 { return f.PeerMS }
	cost := map[uuid.UUID]float64{}
	for id, l := range h.links {
		if !l.nodes[node] {
			continue
		}
		if id == from {
			cost[id] = took(l, nodes, node)
			continue
		}
		if slices.Contains(draining, id) || entry.figures == nil {
			continue
		}
		if _, connected := entry.figures.PeerMS[id]; connected {
			cost[id] = took(entry, peers, id) + hop + took(l, nodes, node)
		}
	}
	for id := range cost {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(x, y uuid.UUID) int {
		return cmp.Or(cmp.Compare(cost[x], cost[y]), slices.Compare(x[:], y[:]))
	})
	if len(ids) == 0 {
		return nil, 0
	}
	return ids[:min(len(ids), 4)], cost[ids[0]]
}

func (a *api) draining(ctx context.Context) ([]uuid.UUID, error) {
	rows, _ := a.pool.Query(ctx, "SELECT id FROM relays WHERE draining")
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

type relaySample struct {
	At            time.Time `json:"at"`
	CPU           float64   `json:"cpu_percent" db:"cpu_percent"`
	MemoryMB      float64   `json:"memory_mb" db:"memory_mb"`
	Players       int64     `json:"players"`                            // the most at once
	ReceivedBytes float64   `json:"received_bytes" db:"received_bytes"` // per second
	SentBytes     float64   `json:"sent_bytes" db:"sent_bytes"`         // per second
	LatencyMS     *float64  `json:"latency_ms" db:"latency_ms"`
}

// spans are the ranges a graph can show, each in at most 360 points.
var spans = map[string]struct{ span, step time.Duration }{
	"1h":  {time.Hour, time.Minute},
	"24h": {24 * time.Hour, 5 * time.Minute},
	"7d":  {7 * 24 * time.Hour, 30 * time.Minute},
	"30d": {30 * 24 * time.Hour, 2 * time.Hour},
}

func (a *api) relayMetrics(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	of, ok := spans[cmp.Or(r.URL.Query().Get("range"), "1h")]
	if !ok {
		return httpx.Invalid("invalid_range", "range is 1h, 24h, 7d or 30d")
	}
	ctx := r.Context()
	var received, sent int64
	err = a.pool.QueryRow(ctx, `SELECT coalesce(sum(s.received_bytes), 0)::bigint, coalesce(sum(s.sent_bytes), 0)::bigint
		FROM relays r LEFT JOIN relay_samples s ON s.relay_id = r.id AND s.at > now() - $2::interval WHERE r.id = $1 GROUP BY r.id`,
		id, of.span).Scan(&received, &sent)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	rows, _ := a.pool.Query(ctx, `SELECT date_bin($3::interval, at, 'epoch') AS at, sum(cpu_percent) / sum(beats) AS cpu_percent,
			(sum(memory_mb) / sum(beats))::float8 AS memory_mb, max(players) AS players,
			(sum(received_bytes) / greatest(sum(seconds), 1))::float8 AS received_bytes,
			(sum(sent_bytes) / greatest(sum(seconds), 1))::float8 AS sent_bytes,
			sum(latency_ms) / nullif(sum(latencies), 0) AS latency_ms
		FROM relay_samples s WHERE relay_id = $1 AND s.at > now() - $2::interval GROUP BY 1 ORDER BY 1`, id, of.span, of.step)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[relaySample])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil,
		"step_seconds": int(of.step.Seconds()), "received_total": received, "sent_total": sent})
	return nil
}

type far struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	LatencyMS float64   `json:"latency_ms"` // 0: not measured yet
}

// getRelay is one relay, with how far the nodes and the other relays are from it.
func (a *api) getRelay(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	rows, _ := a.pool.Query(ctx, "SELECT "+relayColumns+" FROM relays WHERE id = $1", id)
	one, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[relay])
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	ms := map[uuid.UUID]float64{}
	a.hub.mu.Lock()
	a.hub.relays.fill(&one)
	if l := a.hub.relays.links[id]; l != nil {
		for node := range l.nodes {
			ms[node] = 0
			if l.figures != nil {
				ms[node] = bounded(l.figures.NodeMS[node], 60_000)
			}
		}
	}
	a.hub.mu.Unlock()
	ids := []uuid.UUID{}
	for node := range ms {
		ids = append(ids, node)
	}
	rows, _ = a.pool.Query(ctx, "SELECT id, name, 0::float8 FROM nodes WHERE id = ANY($1) ORDER BY name, id LIMIT 200", ids)
	nodes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[far])
	if err != nil {
		return err
	}
	for i := range nodes {
		nodes[i].LatencyMS = ms[nodes[i].ID]
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		relay
		NodeList []far `json:"node_list"`
	}{one, nodes})
	return nil
}
