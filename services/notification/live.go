package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// liveChannel of Postgres holds the news of a transaction until it is committed. The service
// realtime takes them on from there to the open pages.
const liveChannel = "live"

// announce tells whoever follows these topics once tx is committed.
func announce(ctx context.Context, tx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, topics ...string) error {
	_, err := tx.Exec(ctx, "SELECT pg_notify($1, topic) FROM unnest($2::text[]) topic", liveChannel, topics)
	return err
}

func topicsOf(kind string, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = kind + "." + id
	}
	return out
}

// onProjectChanged comes from catalog, after what changed can be read there.
func onProjectChanged(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[versionData](e)
	if err != nil {
		return err
	}
	return announce(ctx, tx, "project."+d.ProjectID.String())
}

func onQueueChanged(ctx context.Context, tx pgx.Tx, _ event.Envelope) error {
	return announce(ctx, tx, event.LiveModeration)
}

// passOn hands the news to NATS until ctx ends. Every replica does: a page that hears twice reads once.
func passOn(ctx context.Context, pool *pgxpool.Pool, nc *nats.Conn) {
	for ctx.Err() == nil {
		// shortcut: news during a lost connection are missed until the next ones, tell "missed" then if it matters
		if err := passOnce(ctx, pool, nc); ctx.Err() == nil {
			slog.WarnContext(ctx, "live news interrupted", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}

func passOnce(ctx context.Context, pool *pgxpool.Pool, nc *nats.Conn) error {
	pooled, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := pooled.Hijack() // LISTEN must not go back into the pool
	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(cctx)
	}()
	if _, err := conn.Exec(ctx, "LISTEN "+liveChannel); err != nil {
		return err
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if err := nc.Publish(event.LiveSubject+n.Payload, nil); err != nil {
			return err
		}
	}
}
