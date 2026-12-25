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
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	relayInterval = 500 * time.Millisecond
	relayBatch    = 100
	rejectedDelay = time.Minute // before an unpublishable row is tried again
	ioTimeout     = 5 * time.Second
	scope         = "github.com/UnknowUser0/modkitsu/platform/event"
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
	reg, err := observePending(pool)
	if err != nil {
		return fmt.Errorf("register outbox metric: %w", err)
	}
	defer func() { _ = reg.Unregister() }()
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

// observePending reports the unpublished outbox rows as outbox_pending, and how
// long the oldest has waited as outbox_oldest_pending_seconds.
func observePending(pool *pgxpool.Pool) (metric.Registration, error) {
	m := otel.Meter(scope)
	g, err := m.Int64ObservableGauge("outbox_pending")
	if err != nil {
		return nil, err
	}
	age, err := m.Int64ObservableGauge("outbox_oldest_pending_seconds")
	if err != nil {
		return nil, err
	}
	return m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, ioTimeout)
		defer cancel()
		var n, seconds int64
		if err := pool.QueryRow(ctx, `SELECT count(*), coalesce(extract(epoch FROM now() - min(created_at)), 0)::bigint
			FROM outbox WHERE published_at IS NULL`).Scan(&n, &seconds); err != nil {
			return fmt.Errorf("count outbox: %w", err)
		}
		o.ObserveInt64(g, n)
		o.ObserveInt64(age, seconds)
		return nil
	}, g, age)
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
	defer func() { _ = tx.Rollback(done) }()

	rows, err := tx.Query(ctx, `SELECT id, subject, payload, traceparent FROM outbox
		WHERE published_at IS NULL AND next_attempt_at <= now()
		ORDER BY next_attempt_at, created_at LIMIT $1 FOR UPDATE SKIP LOCKED`, relayBatch)
	if err != nil {
		return 0, fmt.Errorf("select outbox: %w", err)
	}
	batch, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
	if err != nil {
		return 0, fmt.Errorf("read outbox: %w", err)
	}

	var sent, rejected []uuid.UUID
	var pubErr error
	for _, p := range batch {
		err := publish(ctx, js, p)
		if err == nil {
			sent = append(sent, p.ID)
			continue
		}
		pubErr = fmt.Errorf("publish %s: %w", p.Subject, err)
		if unavailable(err) {
			break
		}
		// NATS refused this row; push it back so it cannot starve the others.
		rejected = append(rejected, p.ID)
	}

	mctx, cancel := context.WithTimeout(done, ioTimeout)
	defer cancel()
	if _, err := tx.Exec(mctx, "UPDATE outbox SET published_at = now() WHERE id = ANY($1)", sent); err != nil {
		return 0, fmt.Errorf("mark published: %w", err)
	}
	if _, err := tx.Exec(mctx, "UPDATE outbox SET next_attempt_at = now() + $2 WHERE id = ANY($1)", rejected, rejectedDelay); err != nil {
		return 0, fmt.Errorf("defer rejected: %w", err)
	}
	if err := tx.Commit(mctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return len(sent) + len(rejected), pubErr
}

// unavailable reports whether NATS itself, not the message, made publishing fail.
func unavailable(err error) bool {
	for _, target := range []error{
		context.Canceled, context.DeadlineExceeded, nats.ErrTimeout, nats.ErrDisconnected,
		nats.ErrConnectionClosed, nats.ErrConnectionDraining, nats.ErrNoServers, nats.ErrReconnectBufExceeded,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// publish sends one row under a span that continues the trace of its Enqueue.
func publish(ctx context.Context, js jetstream.JetStream, p pending) error {
	w3c := propagation.TraceContext{}
	if p.Traceparent != nil {
		ctx = w3c.Extract(ctx, propagation.MapCarrier{"traceparent": *p.Traceparent})
	}
	ctx, span := otel.Tracer(scope).Start(ctx, "publish "+p.Subject, trace.WithSpanKind(trace.SpanKindProducer))
	defer span.End()

	carrier := propagation.MapCarrier{}
	w3c.Inject(ctx, carrier)
	msg := &nats.Msg{Subject: p.Subject, Data: p.Payload, Header: nats.Header{}}
	if tp := carrier.Get("traceparent"); tp != "" {
		msg.Header.Set("traceparent", tp)
	}
	pctx, cancel := context.WithTimeout(ctx, ioTimeout)
	defer cancel()
	_, err := js.PublishMsg(pctx, msg, jetstream.WithMsgID(p.ID.String()))
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}
