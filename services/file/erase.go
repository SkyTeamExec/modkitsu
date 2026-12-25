package main

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// eraseUser cuts the link between a deleted account and its uploads. The files
// stay: they belong to a project's versions.
func eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	if _, err := tx.Exec(ctx, "UPDATE uploads SET user_id = gen_random_uuid() WHERE user_id = $1", user); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM idempotency_keys WHERE user_id = $1", user)
	return err
}
