package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	relayInterval = 500 * time.Millisecond
	relayBatch    = 100
	ioTimeout     = 5 * time.Second
)

// Enqueue stores an event in the outbox as part of tx.
func Enqueue(ctx context.Context, tx pgx.Tx, eventType string, data any) (uuid.UUID, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return uuid.Nil, fmt.Errorf("encode event data: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("new event id: %w", err)
	}
	e := Envelope{ID: id, Type: eventType, OccurredAt: time.Now().UTC(), Data: raw}
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		e.TraceID = sc.TraceID().String()
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return uuid.Nil, fmt.Errorf("encode event: %w", err)
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	_, err = tx.Exec(ctx,
		"INSERT INTO outbox (id, subject, payload, traceparent) VALUES ($1, $2, $3, NULLIF($4, ''))",
		id, eventType, payload, carrier.Get("traceparent"))
	if err != nil {
		return uuid.Nil, fmt.Errorf("enqueue event: %w", err)
	}
	return id, nil
}

// RunRelay publishes outbox rows until ctx is cancelled. Several relays may share
// one database. A crash between publish and commit republishes the row, which
// JetStream deduplication and processed_events absorb.
func RunRelay(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) error {
	tick := time.NewTicker(relayInterval)
	defer tick.Stop()
	for ctx.Err() == nil {
		n, err := relayOnce(ctx, pool, js)
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "outbox relay", "error", err)
		}
		if n == relayBatch {
			continue // more is probably waiting
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	return nil
}

type pending struct {
	ID          uuid.UUID
	Subject     string
	Payload     []byte
	Traceparent *string
}

func relayOnce(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	// Rows already published must be marked even if ctx is cancelled mid-batch.
	done := context.WithoutCancel(ctx)
	defer tx.Rollback(done)

	rows, err := tx.Query(ctx, `SELECT id, subject, payload, traceparent FROM outbox
		WHERE published_at IS NULL ORDER BY created_at LIMIT $1 FOR UPDATE SKIP LOCKED`, relayBatch)
	if err != nil {
		return 0, fmt.Errorf("select outbox: %w", err)
	}
	batch, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
	if err != nil {
		return 0, fmt.Errorf("read outbox: %w", err)
	}

	var sent []uuid.UUID
	var pubErr error
	for _, p := range batch {
		msg := &nats.Msg{Subject: p.Subject, Data: p.Payload, Header: nats.Header{}}
		if p.Traceparent != nil {
			msg.Header.Set("traceparent", *p.Traceparent)
		}
		pctx, cancel := context.WithTimeout(ctx, ioTimeout)
		_, err := js.PublishMsg(pctx, msg, jetstream.WithMsgID(p.ID.String()))
		cancel()
		if err == nil {
			sent = append(sent, p.ID)
			continue
		}
		pubErr = fmt.Errorf("publish %s: %w", p.Subject, err)
		// A subject without a stream must not hold back the others; anything
		// else means NATS is unavailable.
		// ponytail: 100 unroutable rows would still fill the batch; add an attempts column if it happens.
		if !errors.Is(err, jetstream.ErrNoStreamResponse) {
			break
		}
	}

	if len(sent) > 0 {
		mctx, cancel := context.WithTimeout(done, ioTimeout)
		defer cancel()
		if _, err := tx.Exec(mctx, "UPDATE outbox SET published_at = now() WHERE id = ANY($1)", sent); err != nil {
			return 0, fmt.Errorf("mark published: %w", err)
		}
		if err := tx.Commit(mctx); err != nil {
			return 0, fmt.Errorf("commit: %w", err)
		}
	}
	return len(sent), pubErr
}
