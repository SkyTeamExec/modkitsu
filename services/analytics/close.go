package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// Who opens more than this in a day is a crawler. A download counts once per
// version, a view once per project, for each visitor and day.
const (
	maxViewed     = 200  // projects
	maxDownloaded = 1000 // versions; a large modpack has a few hundred
)

const (
	batch            = 5000
	projectsPerEvent = 2000 // in one closed-day event, well under the message limit
)

type counter struct {
	ch         clickhouse
	closeAfter time.Duration
	tick       time.Duration
}

// run writes the buffer to ClickHouse and closes finished days until ctx ends.
func (c *counter) run(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) {
	tick := time.NewTicker(c.tick)
	defer tick.Stop()
	var ready bool
	var closedAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !ready {
			if err := c.ch.schema(ctx); err != nil {
				slog.WarnContext(ctx, "clickhouse is not ready", "error", err)
				continue
			}
			ready = true
		}
		if _, err := c.flush(ctx, pool); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "write events", "error", err)
			continue
		}
		// Looking for days to close need not happen every tick.
		if time.Since(closedAt) < 30*c.tick {
			continue
		}
		closedAt = time.Now()
		if err := c.closeDue(ctx, pool, js); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "close days", "error", err)
		}
	}
}

type pending struct {
	ID                           uuid.UUID
	Kind                         string
	OccurredAt                   time.Time
	ProjectID                    uuid.UUID
	VersionID                    *uuid.UUID
	Country, Source, VisitorHash string
}

// flush moves one batch of the buffer to ClickHouse and says how large it was.
// A batch that was written and then not removed is written again, with the same
// event ids.
func (c *counter) flush(ctx context.Context, pool *pgxpool.Pool) (n int, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `SELECT id, kind, occurred_at, project_id, version_id, country, source, visitor_hash
			FROM pending_events ORDER BY occurred_at LIMIT $1 FOR UPDATE SKIP LOCKED`, batch)
		events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
		if err != nil || len(events) == 0 {
			return err
		}
		tables := map[string][]map[string]any{}
		ids := make([]uuid.UUID, len(events))
		for i, e := range events {
			ids[i] = e.ID
			row := map[string]any{"event_id": e.ID, "occurred_at": e.OccurredAt.UTC().Format(clickhouseTime),
				"project_id": e.ProjectID, "country": e.Country, "source": e.Source, "visitor_hash": e.VisitorHash}
			if e.Kind == "download" {
				row["version_id"] = e.VersionID
			}
			tables[e.Kind+"_events"] = append(tables[e.Kind+"_events"], row)
		}
		for table, rows := range tables {
			if err := c.ch.insert(ctx, table, rows); err != nil {
				return err
			}
		}
		n = len(events)
		_, err = tx.Exec(ctx, "DELETE FROM pending_events WHERE id = ANY($1)", ids)
		return err
	})
	return n, err
}

func today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// closeDue closes every day since the service started whose time has come.
func (c *counter) closeDue(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) error {
	if _, err := pool.Exec(ctx, "INSERT INTO started (day) VALUES ($1) ON CONFLICT DO NOTHING", today()); err != nil {
		return err
	}
	// The newest day that has been over for closeAfter.
	last := time.Now().Add(-c.closeAfter).UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	rows, _ := pool.Query(ctx, `SELECT d::date FROM started, generate_series(started.day, $1::date, '1 day') d
		WHERE NOT EXISTS (SELECT 1 FROM closed_days c WHERE c.day = d::date) ORDER BY d`, last)
	days, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return err
	}
	if len(days) == 0 {
		return nil
	}
	// After an outage longer than closeAfter the downloads of a day may still
	// be on their way, and a closed day takes no more.
	if ok, err := event.CaughtUp(ctx, js, "analytics", downloadRecorded); err != nil {
		return err
	} else if !ok {
		slog.WarnContext(ctx, "download events are still waiting, days stay open")
		return nil
	}
	for _, day := range days {
		if err := c.closeDay(ctx, pool, day); err != nil {
			return fmt.Errorf("close %s: %w", day.Format(time.DateOnly), err)
		}
	}
	return nil
}

var errPending = errors.New("events of the day are still being written")

// closeDay counts a day, keeps the counts and announces them, once. What arrives
// for the day afterwards is stored but not counted: the numbers are final.
func (c *counter) closeDay(ctx context.Context, pool *pgxpool.Pool, day time.Time) error {
	for {
		n, err := c.flush(ctx, pool)
		if err != nil {
			return err
		}
		if n < batch {
			break
		}
	}
	end := day.AddDate(0, 0, 1)
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('analytics-close', 0))"); err != nil {
			return err
		}
		var closed, waiting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM closed_days WHERE day = $1),
			EXISTS (SELECT 1 FROM pending_events WHERE occurred_at >= $2 AND occurred_at < $3)`, day, day, end).Scan(&closed, &waiting); err != nil {
			return err
		}
		if closed {
			return nil
		}
		if waiting {
			return errPending
		}
		downloads, err := c.ch.counts(ctx, "download_events", "version_id", maxDownloaded, day, end)
		if err != nil {
			return err
		}
		views, err := c.ch.counts(ctx, "view_events", "project_id", maxViewed, day, end)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO closed_days (day) VALUES ($1)", day); err != nil {
			return err
		}
		all := map[string]bool{}
		for _, m := range []map[string]int64{downloads, views} {
			for id := range m {
				all[id] = true
			}
		}
		type project struct {
			ProjectID string `json:"project_id"`
			Downloads int64  `json:"downloads"`
			Views     int64  `json:"views"`
		}
		projects := []project{}
		for _, id := range slices.Sorted(maps.Keys(all)) {
			projects = append(projects, project{id, downloads[id], views[id]})
			if _, err := tx.Exec(ctx, "INSERT INTO daily_stats (project_id, day, downloads, views) VALUES ($1, $2, $3, $4)",
				id, day, downloads[id], views[id]); err != nil {
				return err
			}
		}
		// A day without events is announced too: whoever waits for it must know.
		parts := max(1, (len(projects)+projectsPerEvent-1)/projectsPerEvent)
		for part := range parts {
			chunk := projects[part*projectsPerEvent : min((part+1)*projectsPerEvent, len(projects))]
			if _, err := event.Enqueue(ctx, tx, dayClosed, map[string]any{
				"day": day.Format(time.DateOnly), "part": part + 1, "parts": parts, "projects": chunk,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

const usage = "usage: analytics close <first day> [last day], as 2027-07-01"

// closeCommand closes days by hand: those before the service started counting,
// or one that should not wait. It cannot be undone.
func (c *counter) closeCommand(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	if len(args) < 1 {
		return errors.New(usage)
	}
	first, err := time.Parse(time.DateOnly, args[0])
	last := first
	if err == nil && len(args) > 1 {
		last, err = time.Parse(time.DateOnly, args[len(args)-1])
	}
	if err != nil || last.Before(first) || last.After(today()) {
		return errors.New(usage)
	}
	if err := c.ch.schema(ctx); err != nil {
		return err
	}
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		err := c.closeDay(ctx, pool, day)
		// The running service may be writing the last events of the day.
		for i := 0; errors.Is(err, errPending) && i < 50; i++ {
			time.Sleep(100 * time.Millisecond)
			err = c.closeDay(ctx, pool, day)
		}
		if err != nil {
			return fmt.Errorf("close %s: %w", day.Format(time.DateOnly), err)
		}
	}
	return nil
}
