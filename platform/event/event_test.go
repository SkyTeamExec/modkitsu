package event

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel/trace"

	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

const subject = "test.thing.created.v1"

type env struct {
	pool        *pgxpool.Pool
	nc          *nats.Conn
	js          jetstream.JetStream
	stop, start func()
}

func setup(t *testing.T) env {
	t.Helper()
	retryDelays = []time.Duration{50 * time.Millisecond, 50 * time.Millisecond, 50 * time.Millisecond, 50 * time.Millisecond}
	ctx := context.Background()

	dbURL := testkit.Postgres(t)
	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{"00001_init.sql": {Data: append([]byte("-- +goose Up\n"), schema...)}}
	if err := db.Migrate(ctx, dbURL, m); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	natsURL, stop, start := testkit.NATS(t)
	nc, js, err := Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	if err := EnsureStreams(ctx, js, []string{subject}); err != nil {
		t.Fatal(err)
	}
	return env{pool, nc, js, stop, start}
}

// run starts a blocking loop and checks on cleanup that cancelling ctx ends it.
func run(t *testing.T, f func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("loop returned %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("loop ignored cancellation")
		}
	})
}

func (e env) consume(t *testing.T, h Handler) {
	run(t, func(ctx context.Context) error { return Consume(ctx, e.pool, e.js, "tester", subject, h) })
}

func (e env) relay(t *testing.T) {
	run(t, func(ctx context.Context) error { return RunRelay(ctx, e.pool, e.js) })
}

func (e env) enqueue(t *testing.T, ctx context.Context, n int) []uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		for i := range n {
			id, err := Enqueue(ctx, tx, subject, map[string]int{"n": i})
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// publish bypasses the outbox and sends no Nats-Msg-Id.
func (e env) publish(t *testing.T, id uuid.UUID) {
	t.Helper()
	b, err := json.Marshal(Envelope{ID: id, Type: subject, Data: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.js.Publish(context.Background(), subject, b); err != nil {
		t.Fatal(err)
	}
}

func (e env) count(t *testing.T, query string) (n int) {
	t.Helper()
	if err := e.pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// drained reports whether the consumer has nothing left to deliver or ack.
func (e env) drained() bool {
	s, err := e.js.StreamNameBySubject(context.Background(), subject)
	if err != nil {
		return false
	}
	c, err := e.js.Consumer(context.Background(), s, "tester")
	if err != nil {
		return false
	}
	i, err := c.Info(context.Background())
	return err == nil && i.NumPending == 0 && i.NumAckPending == 0
}

func (e env) messages(stream string) uint64 {
	s, err := e.js.Stream(context.Background(), stream)
	if err != nil {
		return 0
	}
	i, err := s.Info(context.Background())
	if err != nil {
		return 0
	}
	return i.State.Msgs
}

func eventually(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// recorder counts handler calls per event.
type recorder struct {
	mu    sync.Mutex
	calls map[uuid.UUID]int
}

func (r *recorder) add(id uuid.UUID) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.calls == nil {
		r.calls = map[uuid.UUID]int{}
	}
	r.calls[id]++
	return r.calls[id]
}

func (r *recorder) get(id uuid.UUID) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls[id]
}

func TestEnqueueRollsBack(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Enqueue(ctx, tx, subject, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "SELECT count(*) FROM outbox"); n != 0 {
		t.Fatalf("outbox has %d rows", n)
	}
}

func TestRelaySurvivesNATSOutage(t *testing.T) {
	e := setup(t)
	var r recorder
	var traced atomic.Int32
	traceID := trace.TraceID{1, 2, 3}
	e.consume(t, func(ctx context.Context, _ pgx.Tx, ev Envelope) error {
		if trace.SpanContextFromContext(ctx).TraceID() == traceID && ev.TraceID == traceID.String() {
			traced.Add(1)
		}
		r.add(ev.ID)
		return nil
	})
	e.relay(t)

	e.stop()
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled,
	}))
	ids := e.enqueue(t, ctx, 3)
	time.Sleep(time.Second) // let the relay try and fail
	e.start()

	eventually(t, 15*time.Second, "all events", func() bool {
		return r.get(ids[0]) > 0 && r.get(ids[1]) > 0 && r.get(ids[2]) > 0 &&
			e.count(t, "SELECT count(*) FROM outbox WHERE published_at IS NOT NULL") == 3
	})
	eventually(t, 5*time.Second, "drain", e.drained)
	for _, id := range ids {
		if n := r.get(id); n != 1 {
			t.Errorf("event %s handled %d times", id, n)
		}
	}
	if n := traced.Load(); n != 3 {
		t.Errorf("trace propagated to %d of 3 events", n)
	}
}

func TestDuplicateDeliveryIsIgnored(t *testing.T) {
	e := setup(t)
	var r recorder
	id := uuid.New()
	e.publish(t, id)
	e.publish(t, id)
	e.consume(t, func(_ context.Context, _ pgx.Tx, ev Envelope) error {
		r.add(ev.ID)
		return nil
	})
	eventually(t, 10*time.Second, "both deliveries", func() bool { return r.get(id) > 0 && e.drained() })
	if n := r.get(id); n != 1 {
		t.Fatalf("handled %d times", n)
	}
}

func TestPoisonEventGoesToDLQ(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// Without a DLQ stream the original must stay alive.
	if err := e.js.DeleteStream(ctx, dlqStream); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.New(), uuid.New()
	var r recorder
	e.consume(t, func(ctx context.Context, tx pgx.Tx, ev Envelope) error {
		r.add(ev.ID)
		if ev.ID == a {
			return errors.New("poison")
		}
		return nil
	})
	e.publish(t, a)
	e.publish(t, b)

	eventually(t, 10*time.Second, "B while A keeps failing", func() bool { return r.get(b) == 1 })
	eventually(t, 20*time.Second, "A surviving a failed dead-letter", func() bool { return r.get(a) > 5 })
	if err := EnsureStreams(ctx, e.js, []string{subject}); err != nil {
		t.Fatal(err)
	}
	eventually(t, 20*time.Second, "dead letter", func() bool { return e.messages(dlqStream) == 1 && e.drained() })

	s, err := e.js.Stream(ctx, dlqStream)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := s.GetLastMsgForSubject(ctx, "dlq."+subject)
	if err != nil {
		t.Fatal(err)
	}
	var got Envelope
	if err := json.Unmarshal(msg.Data, &got); err != nil || got.ID != a {
		t.Fatalf("dead letter %s: %v", msg.Data, err)
	}
	if n := e.count(t, "SELECT count(*) FROM processed_events"); n != 1 {
		t.Fatalf("processed_events has %d rows, want only B", n)
	}
}

func TestHandlerPanicIsRetried(t *testing.T) {
	e := setup(t)
	var r recorder
	id := uuid.New()
	e.consume(t, func(_ context.Context, _ pgx.Tx, ev Envelope) error {
		if r.add(ev.ID) < 5 {
			panic("boom")
		}
		return nil
	})
	e.publish(t, id)
	eventually(t, 10*time.Second, "fifth attempt", func() bool { return r.get(id) == 5 && e.drained() })
	if n := e.messages(dlqStream); n != 0 {
		t.Fatalf("dlq has %d messages", n)
	}
}

func TestTwoRelaysDoNotDoublePublish(t *testing.T) {
	e := setup(t)
	// A core subscription sees every publish, including ones JetStream would deduplicate.
	var published atomic.Int32
	if _, err := e.nc.Subscribe(subject, func(*nats.Msg) { published.Add(1) }); err != nil {
		t.Fatal(err)
	}
	e.enqueue(t, context.Background(), 500)
	e.relay(t)
	e.relay(t)
	eventually(t, 20*time.Second, "publishing", func() bool {
		return e.count(t, "SELECT count(*) FROM outbox WHERE published_at IS NULL") == 0
	})
	time.Sleep(time.Second)
	s, err := e.js.StreamNameBySubject(context.Background(), subject)
	if err != nil {
		t.Fatal(err)
	}
	if n, p := e.messages(s), published.Load(); n != 500 || p != 500 {
		t.Fatalf("stream has %d messages, %d publishes, want 500", n, p)
	}
}

func TestBootsWhileNATSIsDown(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	url := e.nc.ConnectedUrl()
	e.stop()

	nc, js, err := Connect(url)
	if err != nil {
		t.Fatalf("connect while down: %v", err)
	}
	t.Cleanup(nc.Close)
	if err := EnsureStreams(ctx, js, []string{subject}); err == nil {
		t.Fatal("EnsureStreams must fail while NATS is down")
	}

	var r recorder
	id := uuid.New()
	run(t, func(ctx context.Context) error {
		return Consume(ctx, e.pool, js, "tester", subject, func(_ context.Context, _ pgx.Tx, ev Envelope) error {
			r.add(ev.ID)
			return nil
		})
	})
	time.Sleep(7 * time.Second) // outlast the first attempt to create the consumer
	e.start()
	eventually(t, 15*time.Second, "reconnect", e.nc.IsConnected)
	e.publish(t, id)
	eventually(t, 20*time.Second, "event", func() bool { return r.get(id) == 1 })
}

func TestUnpublishableRowsDoNotStallTheRelay(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// More than a batch of rows that can never be published, all older than the good one.
	_, err := e.pool.Exec(ctx, `INSERT INTO outbox (id, subject, payload, created_at, next_attempt_at)
		SELECT gen_random_uuid(),
			CASE WHEN n % 2 = 0 THEN 'bad subject' ELSE $1 END,
			CASE WHEN n % 2 = 0 THEN '{}'::jsonb ELSE jsonb_build_object('x', repeat('a', 2000000)) END,
			now() - interval '1 hour', now() - interval '1 hour'
		FROM generate_series(1, 120) n`, subject)
	if err != nil {
		t.Fatal(err)
	}
	e.enqueue(t, ctx, 1)
	e.relay(t)
	eventually(t, 10*time.Second, "the good row", func() bool {
		return e.count(t, "SELECT count(*) FROM outbox WHERE published_at IS NOT NULL") == 1
	})
}

func TestDatabaseOutageDoesNotDeadLetter(t *testing.T) {
	e := setup(t)
	down, err := pgxpool.NewWithConfig(context.Background(), e.pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	down.Close() // every query fails, as during an outage

	var r recorder
	h := func(_ context.Context, _ pgx.Tx, ev Envelope) error {
		r.add(ev.ID)
		return nil
	}
	id := uuid.New()
	e.publish(t, id)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Consume(ctx, down, e.js, "tester", subject, h) }()
	eventually(t, 20*time.Second, "more attempts than the limit", func() bool {
		s, err := e.js.StreamNameBySubject(ctx, subject)
		if err != nil {
			return false
		}
		c, err := e.js.Consumer(ctx, s, "tester")
		if err != nil {
			return false
		}
		i, err := c.Info(ctx)
		return err == nil && i.Delivered.Consumer > 7
	})
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := e.messages(dlqStream); n != 0 {
		t.Fatalf("dlq has %d messages", n)
	}

	e.consume(t, h) // the database is back
	eventually(t, 10*time.Second, "processing", func() bool { return r.get(id) == 1 && e.drained() })
}

// A handler that takes the process with it, as an out-of-memory kill does, never
// reports a failure; the event must still end up dead-lettered.
func TestCrashingEventGoesToDLQ(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	h := func(context.Context, pgx.Tx, Envelope) error {
		calls.Add(1)
		runtime.Goexit() // the consumer is gone without settling
		return nil
	}
	restart := func() (exited chan struct{}) {
		exited = make(chan struct{})
		wg.Go(func() {
			defer close(exited)
			_ = Consume(ctx, e.pool, e.js, "tester", subject, h, 100*time.Millisecond)
		})
		return exited
	}
	e.publish(t, uuid.New())
	exited := restart()
	eventually(t, 60*time.Second, "dead letter", func() bool {
		select {
		case <-exited:
			exited = restart()
		default:
		}
		return e.messages(dlqStream) == 1
	})
	if n := calls.Load(); n != int32(len(retryDelays)+1) {
		t.Errorf("handler ran %d times", n)
	}
}
