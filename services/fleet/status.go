package main

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// daysShown is how far back the status page looks; older days are kept daysKept.
const daysShown, daysKept = 30, 90

type statusDay struct {
	Day    string `json:"day"`
	Checks int    `json:"checks"`
	Up     int    `json:"up"`
}

type relayStatus struct {
	Country   string      `json:"country"`
	Online    bool        `json:"online"`
	Reaches   int         `json:"reaches"`    // how many of the other relays
	LatencyMS float64     `json:"latency_ms"` // to those, the middle one; 0: not measured
	Days      []statusDay `json:"days"`
}

// countryLinks names each two countries once. With many relays the list of who reaches whom grows by
// its square; the globe draws countries only.
func countryLinks(pairs [][2]string) [][2]string {
	links := [][2]string{}
	for _, p := range pairs {
		if p[0] > p[1] {
			p[0], p[1] = p[1], p[0]
		}
		if p[0] != "" && p[0] != p[1] {
			links = append(links, p)
		}
	}
	slices.SortFunc(links, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(links)
}

type partStatus struct {
	Part string      `json:"part"`
	Days []statusDay `json:"days"`
}

// status is for the public status page: whether each relay is up, roughly where it is, how many it
// reaches, and how each relay and part of the site did lately. No name, address or load.
func (a *api) status(w http.ResponseWriter, r *http.Request) error {
	found, err := a.relayIDs(r.Context())
	if err != nil {
		return err
	}
	days := map[string][]statusDay{}
	rows, _ := a.pool.Query(r.Context(), `SELECT part, to_char(day, 'YYYY-MM-DD'), checks, up FROM status_days
		WHERE day > (now() AT TIME ZONE 'utc')::date - $1::int ORDER BY part, day`, daysShown)
	var part string
	var d statusDay
	if _, err := pgx.ForEachRow(rows, []any{&part, &d.Day, &d.Checks, &d.Up}, func() error {
		days[part] = append(days[part], d)
		return nil
	}); err != nil {
		return err
	}
	country := map[uuid.UUID]string{}
	for _, one := range found {
		country[one.ID] = one.Country
	}
	items := []relayStatus{}
	pairs := [][2]string{}
	a.hub.mu.Lock()
	for _, one := range found {
		s := relayStatus{Country: one.Country, Days: days["relay:"+one.ID.String()]}
		if l := a.hub.relays.links[one.ID]; l != nil {
			s.Online = true
			if f := l.figures; f != nil {
				var took []float64
				for id, ms := range f.PeerMS {
					if _, listed := country[id]; listed && a.hub.relays.links[id] != nil {
						took = append(took, bounded(ms, 60_000))
						pairs = append(pairs, [2]string{one.Country, country[id]})
					}
				}
				if s.Reaches = len(took); s.Reaches > 0 {
					slices.Sort(took)
					s.LatencyMS = math.Round(took[len(took)/2])
				}
			}
		}
		if s.Days == nil {
			s.Days = []statusDay{}
		}
		items = append(items, s)
		delete(days, "relay:"+one.ID.String())
	}
	a.hub.mu.Unlock()
	parts := []partStatus{}
	for part, of := range days {
		if !strings.HasPrefix(part, "relay:") {
			parts = append(parts, partStatus{part, of})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"relays": items, "links": countryLinks(pairs), "parts": parts})
	return nil
}

type relayPlace struct {
	ID      uuid.UUID
	Country string
}

// relayIDs lists the relays the status page shows, in its order.
func (a *api) relayIDs(ctx context.Context) ([]relayPlace, error) {
	rows, _ := a.pool.Query(ctx, "SELECT id, country FROM relays WHERE sign_key IS NOT NULL OR token IS NOT NULL ORDER BY country, created_at LIMIT 200")
	return pgx.CollectRows(rows, pgx.RowToStructByPos[relayPlace])
}

// measure counts every minute who answers, until ctx ends.
func (a *api) measure(ctx context.Context) {
	tick := time.NewTicker(a.statusEvery)
	defer tick.Stop()
	for {
		if err := a.sample(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "status sample", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (a *api) sample(ctx context.Context) error {
	up := map[string]bool{"fleet": true} // it is asking
	var mu sync.Mutex
	var wait sync.WaitGroup
	client := &http.Client{Timeout: 3 * time.Second}
	for part, url := range a.statusParts {
		wait.Go(func() {
			ok := false
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/readyz", nil)
			if err == nil {
				if res, err := client.Do(req); err == nil {
					_ = res.Body.Close()
					ok = res.StatusCode == http.StatusOK
				}
			}
			mu.Lock()
			up[part] = ok
			mu.Unlock()
		})
	}
	wait.Wait()
	found, err := a.relayIDs(ctx)
	if err != nil {
		return err
	}
	a.hub.mu.Lock()
	for _, one := range found {
		up["relay:"+one.ID.String()] = a.hub.relays.links[one.ID] != nil
	}
	a.hub.mu.Unlock()
	for part, ok := range up {
		n := 0
		if ok {
			n = 1
		}
		// The minutes that fleet itself did not check are minutes it was away.
		// shortcut: they count for today and the other parts have no figure for them; an outside monitor would see those too
		if _, err := a.pool.Exec(ctx, `INSERT INTO status_days AS s (part, checks, up)
			SELECT $1, 1 + CASE WHEN $1 = 'fleet' THEN LEAST(1440, GREATEST(0, floor(extract(epoch FROM now() - max(at)) / 60)::int - 1)) ELSE 0 END, $2
			FROM status_days WHERE part = $1
			ON CONFLICT (part, day) DO UPDATE SET checks = s.checks + excluded.checks, up = s.up + excluded.up, at = now()`, part, n); err != nil {
			return err
		}
	}
	_, err = a.pool.Exec(ctx, "DELETE FROM status_days WHERE day <= (now() AT TIME ZONE 'utc')::date - $1::int", daysKept)
	return err
}
