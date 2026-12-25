package main

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// eraseUser anonymises what a deleted account submitted, reported and appealed.
// The records stay. Decisions cannot be edited; a moderator is in them by an id
// that identity no longer connects to anybody.
func eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	for _, query := range []string{
		"UPDATE review_items SET submitted_by = NULL WHERE submitted_by = $1",
		"UPDATE reports SET reporter_id = gen_random_uuid() WHERE reporter_id = $1",
		"UPDATE appeals SET user_id = gen_random_uuid() WHERE user_id = $1",
		"DELETE FROM idempotency_keys WHERE user_id = $1",
	} {
		if _, err := tx.Exec(ctx, query, user); err != nil {
			return err
		}
	}
	return nil
}
