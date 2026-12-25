package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Waits between attempts; the failure after the last one is dead-lettered.
var retryDelays = []time.Duration{time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second}

const (
	ackWait        = 30 * time.Second
	handlerTimeout = 25 * time.Second // must end before JetStream redelivers
	runningMark    = "!running"       // suffix of the consumer name of a mark
)

// CaughtUp reports whether the consumer of name has handled everything its
// stream holds on subject. Without that consumer the answer is an error.
func CaughtUp(ctx context.Context, js jetstream.JetStream, name, subject string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, ioTimeout)
	defer cancel()
	stream, err := js.StreamNameBySubject(ctx, subject)
	if err != nil {
		return false, fmt.Errorf("find stream for %s: %w", subject, err)
	}
	c, err := js.Consumer(ctx, stream, name)
	if err != nil {
		return false, fmt.Errorf("consumer %s: %w", name, err)
	}
	info, err := c.Info(ctx)
	if err != nil {
		return false, fmt.Errorf("consumer %s: %w", name, err)
	}
	return info.NumPending == 0 && info.NumAckPending == 0, nil
}

// Consume runs h for events on subject until ctx is cancelled. Instances sharing
// name share the work. An event that keeps failing is copied to "dlq.<subject>".
// slow, if positive, replaces the default time one attempt may take.
func Consume(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream, name, subject string, h Handler, slow ...time.Duration) error {
	timeout := handlerTimeout
	if len(slow) > 0 && slow[0] > 0 {
		timeout = slow[0]
	}
	create := func() (jetstream.Consumer, error) {
		stream, err := js.StreamNameBySubject(ctx, subject)
		if err != nil {
			return nil, fmt.Errorf("find stream for %s: %w", subject, err)
		}
		// Attempts are counted here, not by MaxDeliver, so that a failed
		// dead-letter publish is redelivered instead of dropped.
		c, err := js.CreateOrUpdateConsumer(ctx, stream, jetstream.ConsumerConfig{
			Durable:       name,
			FilterSubject: subject,
			AckPolicy:     jetstream.AckExplicitPolicy,
			AckWait:       timeout + ackWait - handlerTimeout,
			MaxDeliver:    -1,
		})
		if err != nil {
			return nil, fmt.Errorf("create consumer %s: %w", name, err)
		}
		return c, nil
	}
	// pause waits before talking to an unavailable NATS again.
	pause := func(msg string, err error) {
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, msg, "consumer", name, "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}

	var cons jetstream.Consumer // nil until created, and again after a failed fetch
	for ctx.Err() == nil {
		if cons == nil {
			c, err := create()
			if err != nil {
				pause("create consumer", err)
				continue
			}
			cons = c
		}
		// One message at a time: a buffered message would burn its AckWait, and
		// so an attempt, while waiting for the ones ahead of it.
		msg, err := cons.Next(jetstream.FetchMaxWait(time.Second))
		switch {
		case err == nil && ctx.Err() != nil:
			settle(ctx, msg.Nak())
		case err == nil:
			// Cancellation must not abort, and count against, an event in flight.
			deliver(context.WithoutCancel(ctx), pool, js, name, msg, h, timeout)
		case errors.Is(err, nats.ErrTimeout):
		default:
			pause("fetch event", err)
			cons = nil
		}
	}
	return nil
}

func deliver(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream, name string, msg jetstream.Msg, h Handler, timeout time.Duration) {
	ctx = propagation.TraceContext{}.Extract(ctx,
		propagation.MapCarrier{"traceparent": msg.Headers().Get("traceparent")})
	ctx, span := otel.Tracer(scope).Start(ctx, "consume "+msg.Subject(), trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()

	// A handler that kills the process (out of memory) never reports a failure, so
	// a redelivery leaves a mark until the handler returns. Too many deliveries
	// alone would also condemn events that only waited out a database outage.
	meta, merr := msg.Metadata()
	var e Envelope
	marked := false
	if merr == nil && meta.NumDelivered > 1 && json.Unmarshal(msg.Data(), &e) == nil && e.ID != uuid.Nil {
		mctx, mcancel := context.WithTimeout(ctx, ioTimeout)
		tag, err := pool.Exec(mctx, "INSERT INTO processed_events (consumer, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING",
			name+runningMark, e.ID)
		mcancel()
		marked = err == nil // and so the database is up
		if marked && tag.RowsAffected() == 0 && int(meta.NumDelivered) > len(retryDelays)+1 {
			slog.ErrorContext(ctx, "handling never returned", "consumer", name, "subject", msg.Subject(), "attempt", meta.NumDelivered)
			span.SetStatus(codes.Error, "handling never returned")
			deadLetter(ctx, js, name, msg, meta)
			return
		}
	}

	hctx, cancel := context.WithTimeout(ctx, timeout)
	err := process(hctx, pool, name, msg.Data(), h)
	cancel()
	if marked {
		// ponytail: a database lost during the handler keeps the mark, and the event
		// is dead-lettered if the outage outlasts the retries; replay it from the DLQ.
		mctx, mcancel := context.WithTimeout(ctx, ioTimeout)
		if _, err := pool.Exec(mctx, "DELETE FROM processed_events WHERE consumer = $1 AND event_id = $2", name+runningMark, e.ID); err != nil {
			slog.WarnContext(ctx, "clear running mark", "consumer", name, "error", err)
		}
		mcancel()
	}
	if err == nil {
		settle(ctx, msg.Ack())
		return
	}

	span.SetStatus(codes.Error, err.Error())

	if merr != nil {
		slog.ErrorContext(ctx, "event metadata", "consumer", name, "error", merr)
		settle(ctx, msg.Nak())
		return
	}
	slog.ErrorContext(ctx, "handle event", "consumer", name, "subject", msg.Subject(),
		"attempt", meta.NumDelivered, "error", err)
	if n := int(meta.NumDelivered); n <= len(retryDelays) {
		settle(ctx, msg.NakWithDelay(retryDelays[n-1]))
		return
	}

	// With the database down every event fails; that says nothing about this one.
	dbctx, dbcancel := context.WithTimeout(ctx, ioTimeout)
	defer dbcancel()
	if err := pool.Ping(dbctx); err != nil {
		slog.ErrorContext(ctx, "database unavailable, keeping event", "consumer", name, "error", err)
		settle(ctx, msg.NakWithDelay(retryDelays[len(retryDelays)-1]))
		return
	}
	deadLetter(ctx, js, name, msg, meta)
}

// deadLetter copies msg to "dlq.<subject>" and stops its redelivery.
func deadLetter(ctx context.Context, js jetstream.JetStream, name string, msg jetstream.Msg, meta *jetstream.MsgMetadata) {
	dead := &nats.Msg{Subject: dlqPrefix + msg.Subject(), Data: msg.Data(), Header: nats.Header{}}
	dead.Header.Set("Consumer", name)
	dead.Header.Set("traceparent", msg.Headers().Get("traceparent"))
	pctx, cancel := context.WithTimeout(ctx, ioTimeout)
	defer cancel()
	// The ID is per consumer: two consumers may dead-letter the same message.
	id := fmt.Sprintf("%s/%s/%d", name, meta.Stream, meta.Sequence.Stream)
	if _, err := js.PublishMsg(pctx, dead, jetstream.WithMsgID(id)); err != nil {
		slog.ErrorContext(ctx, "dead-letter event", "consumer", name, "error", err)
		settle(ctx, msg.NakWithDelay(retryDelays[len(retryDelays)-1]))
		return
	}
	countDeadLetter(ctx, name)
	settle(ctx, msg.Term())
}

func countDeadLetter(ctx context.Context, consumer string) {
	c, err := otel.Meter(scope).Int64Counter("events_dead_lettered_total")
	if err != nil {
		slog.ErrorContext(ctx, "dead-letter metric", "error", err)
		return
	}
	c.Add(ctx, 1, metric.WithAttributes(attribute.String("consumer", consumer)))
}

// process runs h once per event ID; a nil result means the message can be acked.
func process(ctx context.Context, pool *pgxpool.Pool, name string, data []byte, h Handler) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("handler panic: %v\n%s", p, debug.Stack())
		}
	}()
	var e Envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if e.ID == uuid.Nil {
		return errors.New("event has no id")
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			"INSERT INTO processed_events (consumer, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", name, e.ID)
		if err != nil {
			return fmt.Errorf("record event: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil // already processed
		}
		return h(ctx, tx, e)
	})
}

// settle logs a lost acknowledgement; JetStream redelivers and dedup absorbs it.
func settle(ctx context.Context, err error) {
	if err != nil {
		slog.WarnContext(ctx, "acknowledge event", "error", err)
	}
}
