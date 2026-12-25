package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

type uploadedData struct {
	UploadID   uuid.UUID  `json:"upload_id"`
	VersionID  *uuid.UUID `json:"version_id"`
	ProjectID  uuid.UUID  `json:"project_id"`
	UploaderID uuid.UUID  `json:"uploader_id"`
	SHA512     string     `json:"sha512"` // object "blobs/<sha512>" in quarantine
	Filename   string     `json:"filename"`
	Size       int64      `json:"size_bytes"`
	Primary    bool       `json:"primary"`
}

type imageData struct {
	UploadID   uuid.UUID `json:"upload_id"`
	ProjectID  uuid.UUID `json:"project_id"`
	UploaderID uuid.UUID `json:"uploader_id"`
	SHA512     string    `json:"sha512"`
	Purpose    string    `json:"purpose"`
}

type publishedFile struct {
	SHA512   string `json:"sha512"`
	Filename string `json:"filename"`
}

type publishedData struct {
	ProjectID uuid.UUID       `json:"project_id"`
	VersionID uuid.UUID       `json:"version_id"`
	Files     []publishedFile `json:"files"`
}

// lockProject records a change of visibility unless a newer one is known, and
// returns whether the project is hidden. Holding the row serializes publishing
// and hiding of one project.
func lockProject(ctx context.Context, tx pgx.Tx, id uuid.UUID, hidden bool, at time.Time) (bool, error) {
	err := tx.QueryRow(ctx, `INSERT INTO project_state AS s (project_id, hidden, changed_at) VALUES ($1, $2, $3)
		ON CONFLICT (project_id) DO UPDATE SET
			hidden = CASE WHEN EXCLUDED.changed_at > s.changed_at THEN EXCLUDED.hidden ELSE s.hidden END,
			changed_at = GREATEST(s.changed_at, EXCLUDED.changed_at)
		RETURNING hidden`, id, hidden, at).Scan(&hidden)
	return hidden, err
}

// publish copies the files of a published version into the public bucket.
func (s *store) publish(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d publishedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if hidden, err := lockProject(ctx, tx, d.ProjectID, false, e.OccurredAt); err != nil || hidden {
		return err
	}
	// Blobs are locked in one order everywhere.
	slices.SortFunc(d.Files, func(a, b publishedFile) int { return strings.Compare(a.SHA512, b.SHA512) })
	for _, f := range d.Files {
		var blocked bool
		if err := tx.QueryRow(ctx, "SELECT blocked FROM blobs WHERE sha512 = $1 FOR UPDATE", f.SHA512).Scan(&blocked); err != nil {
			return fmt.Errorf("blob %.16s of version %s: %w", f.SHA512, d.VersionID, err)
		}
		if blocked {
			continue
		}
		// The object exists and keeps the name it was first published under.
		var public bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public_refs WHERE sha512 = $1)", f.SHA512).Scan(&public); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO public_refs (sha512, version_id, project_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING",
			f.SHA512, d.VersionID, d.ProjectID); err != nil {
			return err
		}
		if public {
			continue
		}
		if err := s.copy(ctx, "blobs/"+f.SHA512, s.bucket, f.SHA512, download(f.Filename)); err != nil {
			return err
		}
	}
	return nil
}

// hide removes the files of a project from the public bucket, keeping those a
// version of another project also has.
func (s *store) hide(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		ProjectID uuid.UUID `json:"project_id"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if hidden, err := lockProject(ctx, tx, d.ProjectID, true, e.OccurredAt); err != nil || !hidden {
		return err
	}
	return s.unpublish(ctx, tx, "project_id", d.ProjectID)
}

// unpublish drops the references of a project or version, and the public objects
// nothing else refers to. column is one of our own names.
func (s *store) unpublish(ctx context.Context, tx pgx.Tx, column string, id uuid.UUID) error {
	// Uploads too: a publication that failed halfway left objects without a reference.
	rows, _ := tx.Query(ctx, `SELECT sha512 FROM blobs WHERE sha512 IN (SELECT sha512 FROM public_refs WHERE `+column+` = $1
		UNION SELECT sha512 FROM uploads WHERE `+column+` = $1 AND purpose = 'file') ORDER BY sha512 FOR UPDATE`, id)
	hashes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM public_refs WHERE "+column+" = $1", id); err != nil {
		return err
	}
	for _, sha := range hashes {
		var used bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public_refs WHERE sha512 = $1)", sha).Scan(&used); err != nil {
			return err
		}
		if used {
			continue
		}
		if err := s.remove(ctx, s.bucket, sha); err != nil {
			return err
		}
	}
	return nil
}

// block marks a malicious hash for good and takes it out of the public bucket,
// whoever refers to it.
func (s *store) block(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		SHA512  string `json:"sha512"`
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if d.Verdict != "malicious" {
		return nil
	}
	// The row lock holds off a concurrent publish, which then sees the block.
	if _, err := tx.Exec(ctx, "UPDATE blobs SET blocked = true WHERE sha512 = $1", d.SHA512); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM public_refs WHERE sha512 = $1", d.SHA512); err != nil {
		return err
	}
	return s.remove(ctx, s.bucket, d.SHA512)
}

// withdraw removes the files of a rejected version, which may have been public.
// ponytail: a publish event redelivered after this puts them back (not if
// malicious); keep a per-version state like project_state if that happens.
func (s *store) withdraw(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		VersionID *uuid.UUID `json:"version_id"`
		Decision  string     `json:"decision"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if d.Decision != "rejected" || d.VersionID == nil {
		return nil
	}
	return s.unpublish(ctx, tx, "version_id", *d.VersionID)
}

// unblock lifts the block after an operator found it to be a false positive.
// Versions come back through a rescan and an appeal.
func unblock(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		SHA512 string `json:"sha512"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	_, err := tx.Exec(ctx, "UPDATE blobs SET blocked = false WHERE sha512 = $1", d.SHA512)
	return err
}
