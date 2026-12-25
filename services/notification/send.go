package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
)

const (
	maxAttempts = 10 // about three hours with the default delay
	batch       = 20
	lease       = 5 * time.Minute // another replica leaves a claimed row alone
)

type notifier struct {
	pool       *pgxpool.Pool // for work committed apart from an event's transaction
	catalog    catalogv1.CatalogServiceClient
	community  communityv1.CommunityServiceClient
	webURL     string
	novu       *novuClient // nil without Novu
	retryDelay time.Duration
}

// send hands pending email and erasures to Novu until ctx ends.
func (n *notifier) send(ctx context.Context, pool *pgxpool.Pool) {
	if n.novu == nil {
		return
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if err := n.sendMail(ctx, pool); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "send email", "error", err)
		}
		if err := n.erase(ctx, pool); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "erase subscribers", "error", err)
		}
	}
}

func (n *notifier) sendMail(ctx context.Context, pool *pgxpool.Pool) error {
	type mail struct {
		ID, UserID          uuid.UUID
		Kind, Message, Link string
		Attempts            int
	}
	rows, _ := pool.Query(ctx, `UPDATE deliveries SET attempts = attempts + 1, next_attempt_at = now() + $1
		WHERE id IN (SELECT id FROM deliveries WHERE status = 'pending' AND next_attempt_at <= now()
			ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING id, user_id, kind, message, link, attempts`, lease, batch)
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[mail])
	if err != nil {
		return err
	}
	delay := n.retryDelay
	if delay <= 0 {
		delay = 20 * time.Second
	}
	for _, m := range due {
		state, wait := "sent", time.Duration(0)
		if err := n.novu.trigger(ctx, m.Kind, m.UserID.String(), m.ID.String(), m.Message, n.webURL+m.Link); err != nil {
			slog.WarnContext(ctx, "email not sent", "delivery", m.ID, "attempt", m.Attempts, "error", err)
			state, wait = "pending", delay<<(m.Attempts-1)
			if m.Attempts >= maxAttempts {
				state = "failed"
			}
		}
		if _, err := pool.Exec(ctx, "UPDATE deliveries SET status = $2, next_attempt_at = now() + $3 WHERE id = $1",
			m.ID, state, wait); err != nil {
			return err
		}
	}
	return nil
}

// erase is retried for as long as it takes: an erasure may not be given up.
func (n *notifier) erase(ctx context.Context, pool *pgxpool.Pool) error {
	rows, _ := pool.Query(ctx, `UPDATE novu_erasures SET next_attempt_at = now() + $1
		WHERE user_id IN (SELECT user_id FROM novu_erasures WHERE next_attempt_at <= now()
			ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING user_id`, lease, batch)
	due, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, user := range due {
		if err := n.novu.forget(ctx, user.String()); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, "DELETE FROM novu_erasures WHERE user_id = $1", user); err != nil {
			return err
		}
	}
	return nil
}
