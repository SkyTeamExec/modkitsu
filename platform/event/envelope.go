// Package event delivers events at least once through a transactional outbox and NATS JetStream.
package event

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Envelope is the wire format of every event. Its Type is also the NATS subject.
type Envelope struct {
	ID         uuid.UUID       `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	TraceID    string          `json:"trace_id"`
	Data       json.RawMessage `json:"data"`
}

// Handler processes one event. Its writes through tx commit together with the
// record that the event was processed.
type Handler func(ctx context.Context, tx pgx.Tx, e Envelope) error

const (
	dlqStream = "DLQ"
	dlqPrefix = "dlq."
)

// Connect returns even if NATS is down, and keeps trying for as long as the
// process lives.
func Connect(url string) (*nats.Conn, jetstream.JetStream, error) {
	nc, err := nats.Connect(url, nats.MaxReconnects(-1), nats.RetryOnFailedConnect(true))
	if err != nil {
		return nil, nil, fmt.Errorf("connect nats: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("open jetstream: %w", err)
	}
	return nc, js, nil
}

var streamName = strings.NewReplacer(".", "_", "*", "any", ">", "all")

// EnsureStreams creates one stream per subject, so services cannot overwrite each
// other's configuration, plus the dead-letter stream. Safe to call repeatedly.
func EnsureStreams(ctx context.Context, js jetstream.JetStream, subjects []string) error {
	// ponytail: streams keep messages forever; set MaxAge once disk use is measured.
	configs := []jetstream.StreamConfig{{Name: dlqStream, Subjects: []string{dlqPrefix + ">"}}}
	for _, s := range subjects {
		configs = append(configs, jetstream.StreamConfig{Name: streamName.Replace(s), Subjects: []string{s}})
	}
	for _, c := range configs {
		if _, err := js.CreateOrUpdateStream(ctx, c); err != nil {
			return fmt.Errorf("ensure stream %s: %w", c.Name, err)
		}
	}
	return nil
}
