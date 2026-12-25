package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

const (
	maxFiles   = 20 // per version
	maxGallery = 20 // per project
)

type publishedData struct {
	ProjectID uuid.UUID `json:"project_id"`
	VersionID uuid.UUID `json:"version_id"`
	Files     []file    `json:"files"` // file copies these to the public bucket
	Restored  bool      `json:"restored"`
}

// republish announces the published versions of a project again after it was
// hidden, so file puts them back. restored tells notification to stay quiet.
func republish(ctx context.Context, tx pgx.Tx, projectID uuid.UUID) error {
	versions, err := loadVersions(ctx, tx, "project_id = $1 AND status = 'published' ORDER BY id", projectID)
	if err != nil {
		return err
	}
	for _, v := range versions {
		if _, err := event.Enqueue(ctx, tx, versionPublished, publishedData{projectID, v.ID, v.Files, true}); err != nil {
			return err
		}
	}
	return nil
}

type uploadedData struct {
	UploadID   uuid.UUID `json:"upload_id"`
	VersionID  uuid.UUID `json:"version_id"`
	ProjectID  uuid.UUID `json:"project_id"`
	UploaderID uuid.UUID `json:"uploader_id"`
	SHA512     string    `json:"sha512"`
	Filename   string    `json:"filename"`
	Size       int64     `json:"size_bytes"`
	Primary    bool      `json:"primary"`
}

// attachFile adds a finished upload to its version, unless that has been
// submitted meanwhile: what gets scanned and published must not change.
func attachFile(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d uploadedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	var draft bool
	err := tx.QueryRow(ctx, "SELECT status = 'draft' FROM versions WHERE id = $1 AND project_id = $2 FOR UPDATE",
		d.VersionID, d.ProjectID).Scan(&draft)
	if isNoRows(err) || (err == nil && !draft) {
		return nil
	} else if err != nil {
		return err
	}
	if d.Primary {
		if _, err := tx.Exec(ctx, "UPDATE version_files SET is_primary = false WHERE version_id = $1", d.VersionID); err != nil {
			return err
		}
	}
	// Without a primary file yet, the first one becomes it.
	_, err = tx.Exec(ctx, `INSERT INTO version_files (version_id, sha512, filename, size_bytes, uploader_id, is_primary)
		SELECT $1, $2, $3, $4, $5, NOT EXISTS (SELECT 1 FROM version_files WHERE version_id = $1 AND is_primary)
		WHERE (SELECT count(*) FROM version_files WHERE version_id = $1) < $6
		ON CONFLICT (version_id, sha512) DO UPDATE SET is_primary = EXCLUDED.is_primary OR version_files.is_primary`,
		d.VersionID, d.SHA512, d.Filename, d.Size, d.UploaderID, maxFiles)
	return err
}

type imageData struct {
	ProjectID uuid.UUID `json:"project_id"`
	SHA512    string    `json:"sha512"`
	Purpose   string    `json:"purpose"` // icon or gallery
}

func attachImage(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d imageData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id = $1 FOR UPDATE", d.ProjectID).Scan(&id)
	if isNoRows(err) {
		return nil
	} else if err != nil {
		return err
	}
	if d.Purpose == "icon" {
		_, err = tx.Exec(ctx, "UPDATE projects SET icon_blob = $2 WHERE id = $1", id, d.SHA512)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO project_gallery (project_id, sha512)
			SELECT $1, $2 WHERE (SELECT count(*) FROM project_gallery WHERE project_id = $1) < $3 ON CONFLICT DO NOTHING`,
			id, d.SHA512, maxGallery)
	}
	if err != nil {
		return err
	}
	return changed(ctx, tx, id)
}
