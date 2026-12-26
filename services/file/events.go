package main

import (
	"context"
	"encoding/json"
	"errors"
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
	DecidedAt time.Time       `json:"decided_at"` // when the approval was made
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

// lockVersion records a decision about a version unless a newer one is known,
// and returns whether the version is withdrawn. Holding the row serializes
// publishing and withdrawing it.
func lockVersion(ctx context.Context, tx pgx.Tx, id uuid.UUID, withdrawn bool, at time.Time) (bool, error) {
	err := tx.QueryRow(ctx, `INSERT INTO version_state AS s (version_id, withdrawn, changed_at) VALUES ($1, $2, $3)
		ON CONFLICT (version_id) DO UPDATE SET
			withdrawn = CASE WHEN EXCLUDED.changed_at > s.changed_at THEN EXCLUDED.withdrawn ELSE s.withdrawn END,
			changed_at = GREATEST(s.changed_at, EXCLUDED.changed_at)
		RETURNING withdrawn`, id, withdrawn, at).Scan(&withdrawn)
	return withdrawn, err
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
	if d.DecidedAt.IsZero() {
		d.DecidedAt = e.OccurredAt
	}
	if withdrawn, err := lockVersion(ctx, tx, d.VersionID, false, d.DecidedAt); err != nil || withdrawn {
		return err
	}
	// Blobs are locked in one order everywhere.
	slices.SortFunc(d.Files, func(a, b publishedFile) int { return strings.Compare(a.SHA512, b.SHA512) })
	for _, f := range d.Files {
		var blocked bool
		if err := tx.QueryRow(ctx, "SELECT blocked FROM blobs WHERE sha512 = $1 FOR UPDATE", f.SHA512).Scan(&blocked); err != nil {
			return fmt.Errorf("blob %.16s of version %s: %w", f.SHA512, d.VersionID, err)
		}
		// Kept for a blocked hash too: the unblock may still be on its way here.
		if _, err := tx.Exec(ctx, "INSERT INTO public_refs (sha512, version_id, project_id, filename) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING",
			f.SHA512, d.VersionID, d.ProjectID, f.Filename); err != nil {
			return err
		}
		if blocked {
			continue
		}
		if err := s.put(ctx, f.SHA512, f.Filename); err != nil {
			return err
		}
	}
	return nil
}

// put copies a blob to the public bucket. An object that exists keeps the name
// it was first published under.
func (s *store) put(ctx context.Context, sha, filename string) error {
	if public, err := s.published(ctx, sha); err != nil || public {
		return err
	}
	return s.copy(ctx, "blobs/"+sha, s.bucket, sha, download(filename))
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

// forget removes the pictures of a deleted project that nothing else shows. Its files
// went with catalog.project.hidden.v1.
func (s *store) forget(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		ProjectID uuid.UUID `json:"project_id"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	rows, _ := tx.Query(ctx, `DELETE FROM uploads u WHERE project_id = $1 AND purpose IN ('icon', 'gallery') RETURNING CASE WHEN status = 'completed'
		AND NOT EXISTS (SELECT 1 FROM uploads o WHERE o.sha512 = u.sha512 AND o.project_id <> $1 AND o.purpose <> 'file' AND o.status = 'completed')
		THEN sha512 END`, d.ProjectID)
	pictures, err := pgx.CollectRows(rows, pgx.RowTo[*string])
	if err != nil {
		return err
	}
	for _, sha := range pictures {
		if sha == nil {
			continue
		}
		if err := s.remove(ctx, s.bucket, "img/"+*sha); err != nil {
			return err
		}
	}
	return nil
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

// block marks a malicious hash and takes it out of the public bucket, except
// for versions approved after this result: those were judged again.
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
	if _, err := tx.Exec(ctx, "UPDATE blobs SET malicious_at = GREATEST(malicious_at, $2) WHERE sha512 = $1",
		d.SHA512, e.OccurredAt); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public_refs r WHERE sha512 = $1 AND NOT EXISTS
		(SELECT 1 FROM version_state v WHERE v.version_id = r.version_id AND v.changed_at > $2)`, d.SHA512, e.OccurredAt); err != nil {
		return err
	}
	var keep bool
	if err := tx.QueryRow(ctx, `SELECT NOT blocked AND EXISTS (SELECT 1 FROM public_refs r WHERE r.sha512 = b.sha512)
		FROM blobs b WHERE sha512 = $1`, d.SHA512).Scan(&keep); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if keep {
		return nil
	}
	return s.remove(ctx, s.bucket, d.SHA512)
}

// withdraw removes the files of a rejected version, which may have been public.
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
	if withdrawn, err := lockVersion(ctx, tx, *d.VersionID, true, e.OccurredAt); err != nil || !withdrawn {
		return err // approved again since
	}
	return s.unpublish(ctx, tx, "version_id", *d.VersionID)
}

// unblock lifts the blocks made before an operator found them wrong. Versions
// that were rejected come back through a rescan and an appeal.
func (s *store) unblock(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		SHA512 string `json:"sha512"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	var blocked bool
	err := tx.QueryRow(ctx, "UPDATE blobs SET unblocked_at = GREATEST(unblocked_at, $2) WHERE sha512 = $1 RETURNING blocked",
		d.SHA512, e.OccurredAt).Scan(&blocked)
	if errors.Is(err, pgx.ErrNoRows) || blocked {
		return nil
	} else if err != nil {
		return err
	}
	// Publications that arrived while the block still held.
	var filename string
	err = tx.QueryRow(ctx, "SELECT filename FROM public_refs WHERE sha512 = $1 ORDER BY version_id LIMIT 1", d.SHA512).Scan(&filename)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	return s.put(ctx, d.SHA512, filename)
}
