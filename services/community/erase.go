package main

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// eraseUser removes what a deleted account followed, collected and wrote.
func eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	for _, query := range []string{
		"DELETE FROM follows WHERE user_id = $1",
		"DELETE FROM collections WHERE owner_id = $1",
		"DELETE FROM logs WHERE owner_id = $1",
		"DELETE FROM shared_instances WHERE owner_id = $1",
		"DELETE FROM friends WHERE from_id = $1 OR to_id = $1",
		"DELETE FROM presence WHERE user_id = $1",
		"DELETE FROM blocks WHERE user_id = $1 OR blocked_id = $1",
		"DELETE FROM friend_settings WHERE user_id = $1",
		"DELETE FROM friend_invites WHERE user_id = $1",
		"DELETE FROM friend_notes WHERE user_id = $1 OR friend_id = $1",
		"DELETE FROM comments WHERE author_id = $1",
		"UPDATE comments SET deleted_by = NULL WHERE deleted_by = $1",
		"DELETE FROM idempotency_keys WHERE user_id = $1",
	} {
		if _, err := tx.Exec(ctx, query, user); err != nil {
			return err
		}
	}
	return nil
}
