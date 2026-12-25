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
	// A full version takes nothing new, so the old primary must stay.
	var full bool
	if err := tx.QueryRow(ctx, "SELECT count(*) >= $3 AND NOT coalesce(bool_or(sha512 = $2), false) FROM version_files WHERE version_id = $1",
		d.VersionID, d.SHA512, maxFiles).Scan(&full); err != nil || full {
		return err
	}
	if d.Primary {
		if _, err := tx.Exec(ctx, "UPDATE version_files SET is_primary = false WHERE version_id = $1", d.VersionID); err != nil {
			return err
		}
	}
	if err := lockHash(ctx, tx, d.SHA512); err != nil {
		return err
	}
	// Without a primary file yet, the first one becomes it. The scanner may have
	// answered before the file was attached.
	_, err = tx.Exec(ctx, `INSERT INTO version_files (version_id, sha512, filename, size_bytes, uploader_id, verdict, is_primary)
		SELECT $1, $2, $3, $4, $5, coalesce((SELECT verdict FROM file_verdicts WHERE sha512 = $2), 'pending'), NOT EXISTS (SELECT 1 FROM version_files WHERE version_id = $1 AND is_primary)
		WHERE (SELECT count(*) FROM version_files WHERE version_id = $1) < $6
			OR EXISTS (SELECT 1 FROM version_files WHERE version_id = $1 AND sha512 = $2)
		ON CONFLICT (version_id, sha512) DO UPDATE SET is_primary = EXCLUDED.is_primary OR version_files.is_primary`,
		d.VersionID, d.SHA512, d.Filename, d.Size, d.UploaderID, maxFiles)
	return err
}

// lockHash makes attaching a file and recording its verdict take turns, so
// neither misses the other.
func lockHash(ctx context.Context, tx pgx.Tx, sha string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", sha)
	return err
}

type fileVerdict struct {
	SHA512  string `json:"sha512"`
	Verdict string `json:"verdict"`
}

// setVerdict stores a scan result. Malicious is final.
func setVerdict(ctx context.Context, tx pgx.Tx, v fileVerdict) error {
	if err := lockHash(ctx, tx, v.SHA512); err != nil {
		return err
	}
	err := tx.QueryRow(ctx, `INSERT INTO file_verdicts AS f (sha512, verdict) VALUES ($1, $2)
		ON CONFLICT (sha512) DO UPDATE SET verdict = CASE WHEN f.verdict = 'malicious' THEN f.verdict ELSE EXCLUDED.verdict END
		RETURNING verdict`, v.SHA512, v.Verdict).Scan(&v.Verdict)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE version_files SET verdict = $2 WHERE sha512 = $1", v.SHA512, v.Verdict)
	return err
}

func recordScan(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var v fileVerdict
	if err := json.Unmarshal(e.Data, &v); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	return setVerdict(ctx, tx, v)
}

type decisionData struct {
	ProjectID   uuid.UUID     `json:"project_id"`
	VersionID   *uuid.UUID    `json:"version_id"`
	Decision    string        `json:"decision"` // in_review, approved, rejected, hidden or restored
	ModeratorID *uuid.UUID    `json:"moderator_id"`
	Files       []fileVerdict `json:"files"`
}

// applyDecision is the only way a version gets published or rejected.
func applyDecision(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d decisionData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	// Project before version, the lock order of every transaction here.
	var visibility string
	err := tx.QueryRow(ctx, "SELECT visibility FROM projects WHERE id = $1 FOR UPDATE", d.ProjectID).Scan(&visibility)
	if isNoRows(err) {
		return nil // a report about something that does not exist
	} else if err != nil {
		return err
	}
	if d.Decision == "hidden" || d.Decision == "restored" {
		return setHidden(ctx, tx, d, visibility)
	}
	if d.VersionID == nil {
		return nil
	}
	var status string
	var decidedAt *time.Time
	err = tx.QueryRow(ctx, "SELECT status, decided_at FROM versions WHERE id = $1 AND project_id = $2 FOR UPDATE",
		d.VersionID, d.ProjectID).Scan(&status, &decidedAt)
	if isNoRows(err) {
		return nil
	} else if err != nil {
		return err
	}
	// A redelivered decision must not undo a newer one.
	if decidedAt != nil && !e.OccurredAt.After(*decidedAt) {
		return nil
	}
	for _, f := range d.Files {
		if err := setVerdict(ctx, tx, f); err != nil {
			return err
		}
	}
	switch {
	case d.Decision == "in_review" && status == "scanning":
		_, err = tx.Exec(ctx, "UPDATE versions SET status = 'in_review' WHERE id = $1", d.VersionID)
		return err
	case d.Decision == "approved" && (status == "scanning" || status == "in_review" || status == "rejected"):
		return publishVersion(ctx, tx, d, visibility)
	case d.Decision == "rejected" && (status == "scanning" || status == "in_review" || status == "published"):
		if _, err := tx.Exec(ctx, "UPDATE versions SET status = 'rejected', decided_at = $2 WHERE id = $1",
			d.VersionID, e.OccurredAt); err != nil {
			return err
		}
		return changed(ctx, tx, d.ProjectID)
	}
	return nil
}

func publishVersion(ctx context.Context, tx pgx.Tx, d decisionData, visibility string) error {
	tag, err := tx.Exec(ctx, `UPDATE versions SET status = 'published', published_at = coalesce(published_at, now()),
		decided_at = now() WHERE id = $1
		AND NOT EXISTS (SELECT 1 FROM version_files WHERE version_id = $1 AND verdict = 'malicious')`, d.VersionID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if err := changed(ctx, tx, d.ProjectID); err != nil {
		return err
	}
	if visibility == "hidden" {
		return nil // announced again when the project is restored
	}
	v, err := loadVersions(ctx, tx, "id = $1", d.VersionID)
	if err != nil {
		return err
	}
	_, err = event.Enqueue(ctx, tx, versionPublished, publishedData{d.ProjectID, v[0].ID, v[0].Files, false})
	return err
}

func setHidden(ctx context.Context, tx pgx.Tx, d decisionData, from string) error {
	if (d.Decision == "hidden") == (from == "hidden") {
		return nil
	}
	to := "hidden"
	if d.Decision == "restored" {
		// What it was before is not kept: public if anything was published.
		if err := tx.QueryRow(ctx, `SELECT CASE WHEN EXISTS (SELECT 1 FROM versions WHERE project_id = $1 AND status = 'published')
			THEN 'public' ELSE 'draft' END`, d.ProjectID).Scan(&to); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE projects SET visibility = $2 WHERE id = $1", d.ProjectID, to); err != nil {
		return err
	}
	if err := changed(ctx, tx, d.ProjectID); err != nil {
		return err
	}
	actor := uuid.Nil
	if d.ModeratorID != nil {
		actor = *d.ModeratorID
	}
	return moderated(ctx, tx, d.ProjectID, actor, from, to)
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

// forgetVerdict lets the next scan of an unblocked file decide again.
func forgetVerdict(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var v fileVerdict
	if err := json.Unmarshal(e.Data, &v); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := lockHash(ctx, tx, v.SHA512); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM file_verdicts WHERE sha512 = $1 AND verdict = 'malicious'", v.SHA512); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE version_files SET verdict = 'pending' WHERE sha512 = $1 AND verdict = 'malicious'", v.SHA512)
	return err
}
