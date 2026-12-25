package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrKeyReused means an Idempotency-Key came back with a different request.
var ErrKeyReused = errors.New("idempotency key reused with a different request")

// Idempotent claims key for a POST that creates id, inside the creating
// transaction. For a key already used by this user on this route it returns the
// id created then and replay true. An empty key claims nothing.
//
// The service needs the table:
//
//	CREATE TABLE idempotency_keys (user_id uuid, route text, key text,
//	  request_hash bytea NOT NULL, resource_id uuid NOT NULL,
//	  created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (user_id, route, key));
func Idempotent(ctx context.Context, tx pgx.Tx, user uuid.UUID, route, key string, request any, id uuid.UUID) (uuid.UUID, bool, error) {
	if key == "" {
		return id, false, nil
	}
	raw, err := json.Marshal(request)
	if err != nil {
		return id, false, fmt.Errorf("encode request: %w", err)
	}
	sum := sha256.Sum256(raw)
	// A concurrent request with the same key blocks here until the first commits.
	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (user_id, route, key, request_hash, resource_id)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, user, route, key, sum[:], id)
	if err != nil {
		return id, false, fmt.Errorf("claim idempotency key: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return id, false, nil
	}
	var hash []byte
	var existing uuid.UUID
	err = tx.QueryRow(ctx, "SELECT request_hash, resource_id FROM idempotency_keys WHERE user_id = $1 AND route = $2 AND key = $3",
		user, route, key).Scan(&hash, &existing)
	if err != nil {
		return id, false, fmt.Errorf("read idempotency key: %w", err)
	}
	if !bytes.Equal(hash, sum[:]) {
		return id, false, ErrKeyReused
	}
	return existing, true, nil
}
