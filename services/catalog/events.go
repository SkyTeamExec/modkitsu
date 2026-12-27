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
	// When the approval was made, which file compares with later rejections.
	DecidedAt *time.Time `json:"decided_at"`
	// Approved with its project: the Discord bot announces one version, not all.
	WithProject bool `json:"with_project,omitempty"`
}

// republish announces the published versions of a project again after it was
// hidden, so file puts them back. restored tells notification to stay quiet.
func republish(ctx context.Context, tx pgx.Tx, projectID uuid.UUID) error {
	versions, err := loadVersions(ctx, tx, "project_id = $1 AND status = 'published' ORDER BY id", projectID)
	if err != nil {
		return err
	}
	for _, v := range versions {
		var decidedAt *time.Time
		if err := tx.QueryRow(ctx, "SELECT decided_at FROM versions WHERE id = $1", v.ID).Scan(&decidedAt); err != nil {
			return err
		}
		if _, err := event.Enqueue(ctx, tx, versionPublished, publishedData{projectID, v.ID, v.Files, true, decidedAt, false}); err != nil {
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
	// Heard of after the account was deleted: the file stays, under nobody's id.
	// Asked before any row is locked, in the order event.Erase takes them.
	if gone, err := event.Erased(ctx, tx, d.UploaderID); err != nil {
		return err
	} else if gone {
		d.UploaderID = uuid.New()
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

// setVerdict records a scan result found at a time. See the migration for how
// results and unblocks combine in any order.
func setVerdict(ctx context.Context, tx pgx.Tx, v fileVerdict, at time.Time) error {
	if err := lockHash(ctx, tx, v.SHA512); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO file_verdicts AS f (sha512, last, last_at, malicious_at)
		VALUES ($1, NULLIF($2::text, 'malicious'), CASE WHEN $2::text = 'malicious' THEN '-infinity' ELSE $3::timestamptz END,
			CASE WHEN $2::text = 'malicious' THEN $3::timestamptz ELSE '-infinity' END)
		ON CONFLICT (sha512) DO UPDATE SET
			last = CASE WHEN EXCLUDED.last_at > f.last_at THEN EXCLUDED.last ELSE f.last END,
			last_at = GREATEST(f.last_at, EXCLUDED.last_at),
			malicious_at = GREATEST(f.malicious_at, EXCLUDED.malicious_at)`, v.SHA512, v.Verdict, at); err != nil {
		return err
	}
	return applyVerdict(ctx, tx, v.SHA512)
}

// applyVerdict copies the verdict in force to the files with the hash.
func applyVerdict(ctx context.Context, tx pgx.Tx, sha string) error {
	if _, err := tx.Exec(ctx, `UPDATE version_files SET verdict = coalesce((SELECT verdict FROM file_verdicts WHERE sha512 = $1), 'pending')
		WHERE sha512 = $1`, sha); err != nil {
		return err
	}
	// Whoever downloaded it has to hear. Said more than once; notification
	// tells each person once.
	rows, _ := tx.Query(ctx, `SELECT v.project_id, v.id FROM versions v JOIN version_files f ON f.version_id = v.id
		WHERE f.sha512 = $1 AND f.verdict = 'malicious' AND v.published_at IS NOT NULL`, sha)
	blocked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		ProjectID uuid.UUID `json:"project_id"`
		VersionID uuid.UUID `json:"version_id"`
	}])
	if err != nil {
		return err
	}
	for _, v := range blocked {
		if _, err := event.Enqueue(ctx, tx, versionBlocked, v); err != nil {
			return err
		}
	}
	return nil
}

func recordScan(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var v fileVerdict
	if err := json.Unmarshal(e.Data, &v); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	return setVerdict(ctx, tx, v, e.OccurredAt)
}

type decisionData struct {
	ProjectID   uuid.UUID     `json:"project_id"`
	VersionID   *uuid.UUID    `json:"version_id"`
	Decision    string        `json:"decision"` // in_review, approved, rejected, returned, hidden or restored
	ModeratorID *uuid.UUID    `json:"moderator_id"`
	Files       []fileVerdict `json:"files"`
	WithProject bool          `json:"with_project"`
}

// applyDecision is the only way a version gets published or rejected.
func applyDecision(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d decisionData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	// Project before version, the lock order of every transaction here.
	var visibility string
	err := tx.QueryRow(ctx, "SELECT visibility FROM projects WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", d.ProjectID).Scan(&visibility)
	if isNoRows(err) {
		return nil // a report about something that does not exist
	} else if err != nil {
		return err
	}
	at := e.OccurredAt.Truncate(time.Microsecond) // what the database keeps
	if d.Decision == "hidden" || d.Decision == "restored" {
		return setHidden(ctx, tx, d, visibility, at)
	}
	if d.VersionID == nil {
		return reviewed(ctx, tx, d, visibility)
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
	// A late or redelivered decision must not undo a newer one.
	if decidedAt != nil && !at.After(*decidedAt) {
		return nil
	}
	for _, f := range d.Files {
		if err := setVerdict(ctx, tx, f, at); err != nil {
			return err
		}
	}
	switch {
	case d.Decision == "in_review" && (status == "scanning" || status == "rejected"): // after an appeal, the latter
		_, err = tx.Exec(ctx, "UPDATE versions SET status = 'in_review' WHERE id = $1", d.VersionID)
		if err != nil {
			return err
		}
		// Only for the pages that show it: nothing about the project was updated.
		_, err = event.Enqueue(ctx, tx, projectChanged, projectData{d.ProjectID})
		return err
	case d.Decision == "approved" && status != "draft" && status != "withdrawn":
		// Also when already published: file may have seen the rejection that
		// this approval overrides.
		return publishVersion(ctx, tx, d, visibility, at, status == "published")
	case d.Decision == "rejected" && status != "draft" && status != "withdrawn":
		// The time is kept even if nothing else changes: an older approval may
		// still be on its way.
		if _, err := tx.Exec(ctx, "UPDATE versions SET status = 'rejected', decided_at = $2 WHERE id = $1",
			d.VersionID, at); err != nil {
			return err
		}
		return changed(ctx, tx, d.ProjectID)
	}
	return nil
}

// reviewed applies what a moderator said about a whole project. Its versions are
// published one by one, each with a decision of its own.
func reviewed(ctx context.Context, tx pgx.Tx, d decisionData, visibility string) error {
	switch {
	case d.Decision == "approved" && visibility == "draft":
		if _, err := tx.Exec(ctx, "UPDATE projects SET visibility = 'public' WHERE id = $1", d.ProjectID); err != nil {
			return err
		}
	case d.Decision == "returned":
		// The team changes something and sends them again.
		if _, err := tx.Exec(ctx, "UPDATE versions SET status = 'draft' WHERE project_id = $1 AND status IN ('scanning', 'in_review')", d.ProjectID); err != nil {
			return err
		}
	default:
		return nil
	}
	return changed(ctx, tx, d.ProjectID)
}

func publishVersion(ctx context.Context, tx pgx.Tx, d decisionData, visibility string, at time.Time, again bool) error {
	tag, err := tx.Exec(ctx, `UPDATE versions SET status = 'published', published_at = coalesce(published_at, now()),
		decided_at = $2 WHERE id = $1
		AND NOT EXISTS (SELECT 1 FROM version_files WHERE version_id = $1 AND verdict IN ('pending', 'malicious'))`, d.VersionID, at)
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
	_, err = event.Enqueue(ctx, tx, versionPublished, publishedData{d.ProjectID, v[0].ID, v[0].Files, again, &at, d.WithProject})
	return err
}

func setHidden(ctx context.Context, tx pgx.Tx, d decisionData, from string, at time.Time) error {
	tag, err := tx.Exec(ctx, "UPDATE projects SET hidden_changed_at = $2 WHERE id = $1 AND hidden_changed_at < $2", d.ProjectID, at)
	if err != nil || tag.RowsAffected() == 0 {
		return err // a newer hide or restore is in force
	}
	if (d.Decision == "hidden") == (from == "hidden") {
		return nil
	}
	to := "hidden"
	if d.Decision == "restored" {
		// As before, but nothing shows without a published version.
		if err := tx.QueryRow(ctx, `SELECT CASE WHEN EXISTS (SELECT 1 FROM versions WHERE project_id = $1 AND status = 'published')
			THEN coalesce(visibility_before, 'public') ELSE 'draft' END FROM projects WHERE id = $1`, d.ProjectID).Scan(&to); err != nil {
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
	ProjectID uuid.UUID `json:"project_id"` // of the organization for organization_icon
	SHA512    string    `json:"sha512"`
	Purpose   string    `json:"purpose"` // icon, gallery or organization_icon
}

func attachImage(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d imageData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if d.Purpose == "organization_icon" {
		_, err := tx.Exec(ctx, "UPDATE organizations SET icon_blob = $2 WHERE id = $1", d.ProjectID, d.SHA512)
		return err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", d.ProjectID).Scan(&id)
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

// forgetVerdict lets a scan newer than the block decide again.
func forgetVerdict(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var v fileVerdict
	if err := json.Unmarshal(e.Data, &v); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := lockHash(ctx, tx, v.SHA512); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO file_verdicts AS f (sha512, unblocked_at) VALUES ($1, $2)
		ON CONFLICT (sha512) DO UPDATE SET unblocked_at = GREATEST(f.unblocked_at, EXCLUDED.unblocked_at)`,
		v.SHA512, e.OccurredAt); err != nil {
		return err
	}
	return applyVerdict(ctx, tx, v.SHA512)
}

type dayData struct {
	Day      string `json:"day"`
	Projects []struct {
		ProjectID uuid.UUID `json:"project_id"`
		Downloads int64     `json:"downloads"`
	} `json:"projects"`
}

// addDownloads adds the downloads of a closed day to the projects. analytics
// announces a day once, and each announcement is handled once.
func addDownloads(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d dayData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	for _, p := range d.Projects {
		if p.Downloads <= 0 {
			continue
		}
		// Not updated_at: being downloaded is not an update.
		tag, err := tx.Exec(ctx, "UPDATE projects SET downloads = downloads + $2 WHERE id = $1", p.ProjectID, p.Downloads)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO recent_downloads (project_id, day, downloads) VALUES ($1, $2::text::date, $3)
			ON CONFLICT (day, project_id) DO UPDATE SET downloads = recent_downloads.downloads + excluded.downloads`,
			p.ProjectID, d.Day, p.Downloads); err != nil {
			return err
		}
		if _, err := event.Enqueue(ctx, tx, projectChanged, projectData{p.ProjectID}); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "DELETE FROM recent_downloads WHERE day < (now() AT TIME ZONE 'UTC')::date - 14")
	return err
}
