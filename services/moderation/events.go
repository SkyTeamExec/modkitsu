package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	clean      = "clean"
	suspicious = "suspicious"
	malicious  = "malicious"

	approved = "approved"
	rejected = "rejected"
	returned = "returned" // a project whose team has to change something first
	hidden   = "hidden"
	restored = "restored"
	inReview = "in_review" // announced, not a decision
)

type file struct {
	SHA512   string `json:"sha512"`
	Filename string `json:"filename"`
	Size     int64  `json:"size_bytes"`
	Primary  bool   `json:"is_primary"`
}

type finding struct {
	Engine   string `json:"engine"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Detail   string `json:"detail"`
}

type reviewData struct {
	ProjectID   uuid.UUID `json:"project_id"`
	VersionID   uuid.UUID `json:"version_id"`
	SubmittedBy uuid.UUID `json:"submitted_by"`
	Approved    bool      `json:"approved"` // the project needs no review any more
	Files       []file    `json:"files"`
}

type scanData struct {
	SHA512   string    `json:"sha512"`
	Verdict  string    `json:"verdict"`
	Findings []finding `json:"findings"`
}

type fileVerdict struct {
	SHA512  string `json:"sha512"`
	Verdict string `json:"verdict"`
}

type decisionData struct {
	DecisionID  *uuid.UUID    `json:"decision_id"`
	ItemID      uuid.UUID     `json:"item_id"`
	ProjectID   uuid.UUID     `json:"project_id"`
	VersionID   *uuid.UUID    `json:"version_id"`
	Decision    string        `json:"decision"`
	Reason      string        `json:"reason"`
	ModeratorID *uuid.UUID    `json:"moderator_id"`
	Files       []fileVerdict `json:"files"`
	WithProject bool          `json:"with_project,omitempty"` // the approval of its project says it all
}

type item struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	ProjectID   uuid.UUID  `json:"project_id"`
	VersionID   *uuid.UUID `json:"version_id"`
	SubmittedBy *uuid.UUID `json:"submitted_by"`
	NewProject  bool       `json:"-"` // was submitted before its project had passed
	Files       []file     `json:"files"`
	Status      string     `json:"status"`
	Outcome     *string    `json:"outcome"`
	CreatedAt   time.Time  `json:"created_at"`
	WithProject bool       `json:"-" db:"-"`
}

const itemColumns = "id, kind, project_id, version_id, submitted_by, new_project, files, status, outcome, created_at"

func loadItems(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]item, error) {
	rows, _ := tx.Query(ctx, "SELECT "+itemColumns+" FROM review_items WHERE "+where, args...)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[item])
}

// serialize makes the two consumers and the moderators take turns: review
// requests and scan results arrive in any order, and each must see the other.
// ponytail: one lock for everything; lock per file hash if reviews queue up.
func serialize(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('moderation', 0))")
	return err
}

func onReviewRequested(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d reviewData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	// A request heard of after the account was deleted names nobody.
	gone, err := event.Erased(ctx, tx, d.SubmittedBy)
	if err != nil {
		return err
	}
	submitter := &d.SubmittedBy
	if gone {
		submitter = nil
	}
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	// Sent again after its team changed something, or because it needs no review after all.
	if _, err := tx.Exec(ctx, `INSERT INTO review_items AS i (kind, project_id, version_id, submitted_by, new_project, files, status)
		VALUES ('version', $1, $2, $3, $4, $5, 'scanning') ON CONFLICT (version_id) WHERE kind = 'version' DO UPDATE
			SET submitted_by = EXCLUDED.submitted_by, new_project = EXCLUDED.new_project, files = EXCLUDED.files, status = 'scanning', outcome = NULL
			WHERE i.outcome IS DISTINCT FROM 'rejected'`,
		d.ProjectID, d.VersionID, submitter, !d.Approved, d.Files); err != nil {
		return err
	}
	items, err := loadItems(ctx, tx, "kind = 'version' AND version_id = $1", d.VersionID)
	if err != nil {
		return err
	}
	if err := evaluate(ctx, tx, items[0], false, false); err != nil {
		return err
	}
	return queueProject(ctx, tx, d.ProjectID)
}

// passed reports whether the project of an item needs no review by a person any more.
func passed(ctx context.Context, tx pgx.Tx, it item) (ok bool, err error) {
	if !it.NewProject {
		return true, nil
	}
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM decisions WHERE project_id = $1 AND decision = 'approved')", it.ProjectID).Scan(&ok)
	return ok, err
}

// queueProject keeps the item of a project in step with the versions that wait for it:
// the newest is the one to test, and without any there is nothing to review yet.
func queueProject(ctx context.Context, tx pgx.Tx, project uuid.UUID) error {
	if _, err := tx.Exec(ctx, `INSERT INTO review_items AS i (kind, project_id, version_id, submitted_by, status)
		SELECT 'project', project_id, version_id, submitted_by, 'open' FROM review_items
			WHERE kind = 'version' AND project_id = $1 AND status = 'waiting' ORDER BY id DESC LIMIT 1
		ON CONFLICT (project_id) WHERE kind = 'project' DO UPDATE SET version_id = EXCLUDED.version_id, submitted_by = EXCLUDED.submitted_by,
			status = 'open', outcome = NULL, created_at = CASE WHEN i.status = 'open' THEN i.created_at ELSE now() END
			WHERE i.outcome IS DISTINCT FROM 'hidden'`, project); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE review_items SET status = 'scanning' WHERE kind = 'project' AND project_id = $1 AND status = 'open'
		AND NOT EXISTS (SELECT 1 FROM review_items WHERE kind = 'version' AND project_id = $1 AND status = 'waiting')`, project); err != nil {
		return err
	}
	return queueMoved(ctx, tx)
}

// queueMoved tells the moderators who are looking that there is something new to see.
func queueMoved(ctx context.Context, tx pgx.Tx) error {
	_, err := event.Enqueue(ctx, tx, queueChanged, struct{}{})
	return err
}

// onProjectDeleted leaves nothing to decide about a project that is gone.
func onProjectDeleted(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		ProjectID uuid.UUID `json:"project_id"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'closed', outcome = 'deleted' WHERE project_id = $1 AND status <> 'closed'", d.ProjectID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE appeals SET status = 'denied', decided_reason = 'The project was deleted.', decided_at = now()
		WHERE status = 'open' AND decision_id IN (SELECT id FROM decisions WHERE project_id = $1)`, d.ProjectID); err != nil {
		return err
	}
	return queueMoved(ctx, tx)
}

func onScanCompleted(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d scanData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	before, err := verdictOf(ctx, tx, d.SHA512)
	if err != nil {
		return err
	}
	// Findings follow the newest scan, except that a clean one does not replace
	// those of a block still in force.
	if _, err := tx.Exec(ctx, `INSERT INTO file_verdicts AS f (sha512, last, last_at, malicious_at, findings)
		VALUES ($1, NULLIF($2::text, 'malicious'), CASE WHEN $2::text = 'malicious' THEN '-infinity' ELSE $3::timestamptz END,
			CASE WHEN $2::text = 'malicious' THEN $3::timestamptz ELSE '-infinity' END, $4)
		ON CONFLICT (sha512) DO UPDATE SET
			last = CASE WHEN EXCLUDED.last_at > f.last_at THEN EXCLUDED.last ELSE f.last END,
			last_at = GREATEST(f.last_at, EXCLUDED.last_at),
			malicious_at = GREATEST(f.malicious_at, EXCLUDED.malicious_at),
			findings = CASE WHEN GREATEST(EXCLUDED.last_at, EXCLUDED.malicious_at) > GREATEST(f.last_at, f.malicious_at)
				AND (f.verdict IS DISTINCT FROM 'malicious' OR EXCLUDED.last IS NULL) THEN EXCLUDED.findings ELSE f.findings END,
			scanned_at = now()`, d.SHA512, d.Verdict, e.OccurredAt, d.Findings); err != nil {
		return err
	}
	after, err := verdictOf(ctx, tx, d.SHA512)
	if err != nil {
		return err
	}
	// A malicious result takes its versions down even if an unblock overtook it:
	// they come back through a rescan and an appeal, in whatever order this arrives.
	return reevaluate(ctx, tx, d.SHA512, d.Verdict == malicious, before == clean && after == suspicious)
}

// verdictOf returns the verdict in force, or "" if there is none.
func verdictOf(ctx context.Context, tx pgx.Tx, sha string) (v string, err error) {
	err = tx.QueryRow(ctx, "SELECT coalesce(verdict, '') FROM file_verdicts WHERE sha512 = $1", sha).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return v, err
}

// reevaluate applies the publishing rules to every version with the file.
func reevaluate(ctx context.Context, tx pgx.Tx, sha string, bad, newSuspicion bool) error {
	items, err := loadItems(ctx, tx, "kind = 'version' AND files @> $1 ORDER BY id", []map[string]string{{"sha512": sha}})
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := evaluate(ctx, tx, it, bad, newSuspicion); err != nil {
			return err
		}
		if it.NewProject {
			if err := queueProject(ctx, tx, it.ProjectID); err != nil {
				return err
			}
		}
	}
	return nil
}

func verdicts(ctx context.Context, tx pgx.Tx, files []file) ([]fileVerdict, error) {
	hashes := make([]string, len(files))
	for i, f := range files {
		hashes[i] = f.SHA512
	}
	rows, _ := tx.Query(ctx, "SELECT sha512, verdict FROM file_verdicts WHERE sha512 = ANY($1) AND verdict IS NOT NULL ORDER BY sha512", hashes)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[fileVerdict])
}

func has(v []fileVerdict, verdict string) bool {
	return slices.ContainsFunc(v, func(f fileVerdict) bool { return f.Verdict == verdict })
}

// complete reports whether every file has a verdict in found.
func complete(files []file, found []fileVerdict) bool {
	return !slices.ContainsFunc(files, func(f file) bool {
		return !slices.ContainsFunc(found, func(v fileVerdict) bool { return v.SHA512 == f.SHA512 })
	})
}

// evaluate applies the publishing rules to a version. bad means a scan just
// found one of its files malicious; newSuspicion that a rescan found something
// in a file that was clean before.
func evaluate(ctx context.Context, tx pgx.Tx, it item, bad, newSuspicion bool) error {
	found, err := verdicts(ctx, tx, it.Files)
	if err != nil {
		return err
	}
	taken := it.Outcome != nil && *it.Outcome == rejected
	if it.Outcome != nil && (*it.Outcome == returned || *it.Outcome == "deleted") {
		return nil // a draft again, or gone
	}
	judged := complete(it.Files, found)
	known, err := passed(ctx, tx, it)
	if err != nil {
		return err
	}
	switch {
	case (bad || has(found, malicious)) && !taken:
		return decide(ctx, tx, it, nil, rejected, "automatic: a file is malicious")
	case it.Status == "scanning" && judged && !known:
		return review(ctx, tx, it, "waiting", found)
	case it.Status == "scanning" && judged && has(found, suspicious):
		return review(ctx, tx, it, "open", found)
	case it.Status == "scanning" && judged:
		return decide(ctx, tx, it, nil, approved, "automatic: no known threats found")
	case newSuspicion && it.Status == "closed" && !taken:
		// Stays published while someone looks.
		if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'open' WHERE id = $1", it.ID); err != nil {
			return err
		}
		return queueMoved(ctx, tx)
	}
	return nil
}

// review leaves a version to a person: by itself ("open") or with its project ("waiting").
func review(ctx context.Context, tx pgx.Tx, it item, status string, found []fileVerdict) error {
	if _, err := tx.Exec(ctx, "UPDATE review_items SET status = $2, outcome = NULL WHERE id = $1", it.ID, status); err != nil {
		return err
	}
	if err := queueMoved(ctx, tx); err != nil {
		return err
	}
	return announce(ctx, tx, it, decisionData{Decision: inReview, Files: found})
}

func announce(ctx context.Context, tx pgx.Tx, it item, d decisionData) error {
	d.ItemID, d.ProjectID, d.VersionID, d.WithProject = it.ID, it.ProjectID, it.VersionID, it.WithProject
	_, err := event.Enqueue(ctx, tx, decisionMade, d)
	return err
}

// publishable returns the verdicts of a version, unless one is missing or malicious.
func publishable(ctx context.Context, tx pgx.Tx, it item) ([]fileVerdict, error) {
	found, err := verdicts(ctx, tx, it.Files)
	switch {
	case err != nil:
		return nil, err
	case has(found, malicious):
		// A false positive needs "scan unblock" and a rescan first.
		return nil, httpx.Conflict("malicious_file", "a file of this version is malicious; it cannot be published")
	case len(it.Files) == 0 || !complete(it.Files, found):
		return nil, httpx.Conflict("not_scanned", "a file of this version has no scan result yet")
	}
	return found, nil
}

// decideProject applies a moderator's decision to the versions that wait for it, and then
// to the project itself, which becomes public last.
func decideProject(ctx context.Context, tx pgx.Tx, it item, moderator *uuid.UUID, decision, reason string) error {
	switch decision {
	case approved:
		versions, err := loadItems(ctx, tx, "kind = 'version' AND project_id = $1 AND status = 'waiting' ORDER BY id", it.ProjectID)
		if err != nil {
			return err
		}
		for _, v := range versions {
			v.WithProject = true
			if err := decide(ctx, tx, v, moderator, approved, reason); err != nil {
				return err
			}
		}
	case returned:
		// Its drafts again, also those the scanner has not finished with.
		if _, err := tx.Exec(ctx, `UPDATE review_items SET status = 'closed', outcome = 'returned'
			WHERE kind = 'version' AND project_id = $1 AND status IN ('scanning', 'waiting')`, it.ProjectID); err != nil {
			return err
		}
	}
	return decide(ctx, tx, it, moderator, decision, reason)
}

// decide records a decision, closes the item and tells the others. A dismissed
// report changes nothing elsewhere. No version is approved unless every file has a
// verdict and none is malicious, whoever asks.
func decide(ctx context.Context, tx pgx.Tx, it item, moderator *uuid.UUID, decision, reason string) error {
	if it.Kind == "project" {
		it.VersionID = nil // only the one that was tested
	} else if decision == approved {
		if _, err := publishable(ctx, tx, it); err != nil {
			return err
		}
	}
	if err := queueMoved(ctx, tx); err != nil {
		return err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO decisions (item_id, project_id, version_id, moderator_id, decision, reason)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, it.ID, it.ProjectID, it.VersionID, moderator, decision, reason).Scan(&id); err != nil {
		return err
	}
	// Lifting a hide judges no item; see overturn.
	if decision != restored {
		if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'closed', outcome = $2 WHERE id = $1", it.ID, decision); err != nil {
			return err
		}
	}
	// A rejection through a report settles the version's own item too, or a later
	// approval or rescan would publish it again.
	if it.Kind == "report" && decision == rejected {
		if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'closed', outcome = $2 WHERE kind = 'version' AND version_id = $1",
			it.VersionID, rejected); err != nil {
			return err
		}
	}
	if decision == "dismissed" {
		return nil
	}
	// A report names a version, not its files; catalog keeps their verdicts.
	found, err := verdicts(ctx, tx, it.Files)
	if err != nil {
		return err
	}
	return announce(ctx, tx, it, decisionData{DecisionID: &id, Decision: decision, Reason: reason, ModeratorID: moderator, Files: found})
}

// onHashUnblocked lifts the blocks made before an operator found them wrong.
func onHashUnblocked(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d scanData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO file_verdicts AS f (sha512, unblocked_at, findings) VALUES ($1, $2, '[]')
		ON CONFLICT (sha512) DO UPDATE SET unblocked_at = GREATEST(f.unblocked_at, EXCLUDED.unblocked_at)`,
		d.SHA512, e.OccurredAt); err != nil {
		return err
	}
	// The rescan may have arrived first.
	return reevaluate(ctx, tx, d.SHA512, false, false)
}
