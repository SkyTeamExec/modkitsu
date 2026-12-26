package main

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// eraseUser removes a deleted account from teams and download records, and
// cuts the link between it and what it published.
func eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	// Organizations before projects, the lock order of every transaction here.
	if err := eraseFromOrganizations(ctx, tx, user); err != nil {
		return err
	}
	rows, _ := tx.Query(ctx, "SELECT project_id FROM project_members WHERE user_id = $1 ORDER BY project_id", user)
	projects, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, p := range projects {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM projects WHERE id = $1 FOR UPDATE", p); err != nil {
			return err
		}
		// Without another owner, the highest member who accepted takes over.
		if _, err := tx.Exec(ctx, `UPDATE project_members SET role = 'owner' WHERE project_id = $1
			AND NOT EXISTS (SELECT 1 FROM project_members WHERE project_id = $1 AND user_id <> $2 AND role = 'owner' AND accepted)
			AND user_id = (SELECT user_id FROM project_members WHERE project_id = $1 AND user_id <> $2 AND accepted
				ORDER BY CASE role WHEN 'maintainer' THEN 1 WHEN 'uploader' THEN 2 ELSE 3 END, user_id LIMIT 1)`, p, user); err != nil {
			return err
		}
		err := removeMember(ctx, tx, p, user)
		if e, ok := errors.AsType[*httpx.Error](err); ok && e.Code == "last_owner" {
			// Nobody is left to act for the project, so no invitation can stand.
			_, err = tx.Exec(ctx, "DELETE FROM project_members WHERE project_id = $1", p)
		}
		if err != nil {
			return err
		}
	}
	for _, query := range []string{
		// A new id per row: nothing ties the rows together, or to a person.
		"UPDATE versions SET author_id = gen_random_uuid() WHERE author_id = $1",
		"UPDATE version_files SET uploader_id = gen_random_uuid() WHERE uploader_id = $1",
		"DELETE FROM idempotency_keys WHERE user_id = $1",
		"DELETE FROM version_downloads WHERE user_id = $1",
	} {
		if _, err := tx.Exec(ctx, query, user); err != nil {
			return err
		}
	}
	return nil
}
