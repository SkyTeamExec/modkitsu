package event

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// UserDeleted is published by identity. Every service that holds something about
// a person consumes it with Erase.
const UserDeleted = "identity.user.deleted.v1"

// Erase handles UserDeleted: it remembers the account as gone, then runs erase.
// The id is all that is kept, so that a late request or event cannot bring the
// person back. The service needs the table:
//
//	CREATE TABLE deleted_users (user_id uuid PRIMARY KEY);
func Erase(erase func(ctx context.Context, tx pgx.Tx, user uuid.UUID) error) Handler {
	return func(ctx context.Context, tx pgx.Tx, e Envelope) error {
		var d struct {
			UserID uuid.UUID `json:"user_id"`
		}
		if err := json.Unmarshal(e.Data, &d); err != nil || d.UserID == uuid.Nil {
			return fmt.Errorf("decode %s: %w", e.Type, err)
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('deleted_users', 0))"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO deleted_users (user_id) VALUES ($1) ON CONFLICT DO NOTHING", d.UserID); err != nil {
			return err
		}
		return erase(ctx, tx, d.UserID)
	}
}

// Erased reports whether any of users is deleted, and holds off Erase until tx ends.
func Erased(ctx context.Context, tx pgx.Tx, users ...uuid.UUID) (bool, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended('deleted_users', 0))"); err != nil {
		return false, err
	}
	var gone bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM deleted_users WHERE user_id = ANY($1))", users).Scan(&gone)
	return gone, err
}
