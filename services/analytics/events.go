package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// onDownload puts a download in the buffer. processed_events keeps an event
// that is delivered twice from being put there twice.
func onDownload(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		ProjectID   uuid.UUID `json:"project_id"`
		VersionID   uuid.UUID `json:"version_id"`
		VisitorHash string    `json:"visitor_hash"`
		Country     string    `json:"country"`
		Source      string    `json:"source"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil || d.ProjectID == uuid.Nil || d.VersionID == uuid.Nil || d.VisitorHash == "" {
		return fmt.Errorf("decode %s: incomplete download", e.Type)
	}
	_, err := tx.Exec(ctx, `INSERT INTO pending_events (id, kind, occurred_at, project_id, version_id, country, source, visitor_hash)
		VALUES ($1, 'download', $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
		e.ID, e.OccurredAt, d.ProjectID, d.VersionID, d.Country, d.Source, d.VisitorHash)
	return err
}
