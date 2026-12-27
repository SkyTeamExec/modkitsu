package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// recordDay keeps the valid views of a closed day. They are final: what is
// there already stays.
func recordDay(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		Day      string `json:"day"`
		Part     int    `json:"part"`
		Parts    int    `json:"parts"`
		Projects []struct {
			ProjectID uuid.UUID `json:"project_id"`
			Views     int64     `json:"views"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	day, err := time.Parse(time.DateOnly, d.Day)
	if err != nil || d.Part < 1 || d.Part > d.Parts {
		return fmt.Errorf("decode %s: day %q part %d of %d", e.Type, d.Day, d.Part, d.Parts)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO day_parts (day, part, parts) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING", day, d.Part, d.Parts); err != nil {
		return err
	}
	for _, p := range d.Projects {
		if p.Views <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, "INSERT INTO project_views (day, project_id, views) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING",
			day, p.ProjectID, p.Views); err != nil {
			return err
		}
	}
	return nil
}

// forgetUser ends the open withdrawals of a deleted account and forgets where they
// went. The ledger keeps its rows.
func forgetUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	rows, _ := tx.Query(ctx, "SELECT id FROM payouts WHERE user_id = $1 AND status = 'requested'", user)
	open, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range open {
		if _, _, err := finish(ctx, tx, id, &user, "cancelled", ""); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE payouts SET hint = '', country = '' WHERE user_id = $1", user)
	return err
}
