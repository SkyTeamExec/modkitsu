package main

// What people are told about their servers when they are not looking.

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const alertRaised = "fleet.alert.raised.v1"

const (
	alertCrashed   = "crashed"
	alertInstalled = "installed"
	alertNotDone   = "install_failed"
	alertOffline   = "node_offline"

	alertAsked    = "join_request"
	alertAccepted = "join_accepted"

	alertPlanDue     = "plan_due"
	alertPlanOverdue = "plan_overdue"
	alertPlanEnded   = "plan_ended"
)

// alert names nothing but ids: events are kept, and names are the owner's to delete.
type alert struct {
	Alert    string      `json:"alert"`
	ServerID *uuid.UUID  `json:"server_id,omitempty"`
	Reason   string      `json:"reason,omitempty"` // of a crash
	UserIDs  []uuid.UUID `json:"user_ids"`
}

// viewers are all who may see a server, or a node with what runs on it.
func (a *api) viewers(ctx context.Context, id uuid.UUID) []uuid.UUID {
	rows, _ := a.pool.Query(ctx, `WITH on_it AS (SELECT id, node_id, owner_id FROM servers WHERE $1 IN (id, node_id))
		SELECT owner_id FROM on_it UNION SELECT owner_id FROM nodes WHERE id = $1 OR id IN (SELECT node_id FROM on_it)
		UNION SELECT user_id FROM members WHERE accepted_at IS NOT NULL
			AND (scope_id = $1 OR scope_id IN (SELECT id FROM on_it UNION SELECT node_id FROM on_it))`, id)
	people, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		slog.WarnContext(ctx, "open pages are not told of a change", "error", err)
	}
	return people
}

// crashed tells the owner and those who can start the server again, once.
func (a *api) crashed(ctx context.Context, server uuid.UUID, reason string) error {
	var told []uuid.UUID
	var name string
	if reason != nodeproto.CrashMemory {
		reason = nodeproto.CrashError
	}
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `WITH told AS (
				UPDATE servers SET crash_told_at = now() WHERE id = $1 AND crash_told_at IS NULL RETURNING id, node_id, owner_id)
			SELECT owner_id FROM told UNION SELECT m.user_id FROM told JOIN members m ON m.scope_id IN (told.id, told.node_id)
				AND m.accepted_at IS NOT NULL AND m.role IN ('admin', 'operator')`, server)
		people, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil || len(people) == 0 {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT name FROM servers WHERE id = $1", server).Scan(&name); err != nil {
			return err
		}
		told = people
		_, err = event.Enqueue(ctx, tx, alertRaised, alert{Alert: alertCrashed, ServerID: &server, Reason: reason, UserIDs: people})
		return err
	})
	if err == nil && told != nil {
		why := "stopped with an error"
		if reason == nodeproto.CrashMemory {
			why = "ran out of memory"
		}
		a.notify(ctx, told, alertCrashed, fmt.Sprintf("Your server %s %s.", name, why))
	}
	return err
}

// tellOffline tells the owners of nodes that have said nothing for that long.
func (a *api) tellOffline(ctx context.Context, silent time.Duration) error {
	type gone struct {
		Owner uuid.UUID
		Name  string
	}
	var quiet []gone
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE nodes SET offline_told = true WHERE revoked_at IS NULL AND NOT maintenance
			AND NOT offline_told AND last_seen_at < now() - $1::interval RETURNING owner_id, name`, silent)
		var err error
		if quiet, err = pgx.CollectRows(rows, pgx.RowToStructByPos[gone]); err != nil {
			return err
		}
		for _, node := range quiet {
			if _, err := event.Enqueue(ctx, tx, alertRaised, alert{Alert: alertOffline, UserIDs: []uuid.UUID{node.Owner}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, node := range quiet {
			a.notify(ctx, []uuid.UUID{node.Owner}, alertOffline, fmt.Sprintf("Your node %s has gone quiet.", node.Name))
		}
	}
	return err
}

// watch looks after what no request triggers, until ctx ends.
func (a *api) watch(ctx context.Context) {
	// The first look comes after a full wait: a restart of fleet cuts every node
	// off for a moment, and that is not news.
	tick := time.NewTicker(a.offlineAfter)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		tick.Reset(min(a.offlineAfter, 30*time.Second))
		if err := a.tellOffline(ctx, a.offlineAfter); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "offline nodes", "error", err)
		}
		if err := a.bill(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "invoices", "error", err)
		}
		a.metrics.prune(time.Now())
		if err := a.pruneRelaySamples(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "old relay samples", "error", err)
		}
	}
}
