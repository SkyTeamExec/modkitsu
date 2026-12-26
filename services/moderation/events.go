package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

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
	NewCreator  bool      `json:"new_creator"`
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
}

type item struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	ProjectID   uuid.UUID  `json:"project_id"`
	VersionID   *uuid.UUID `json:"version_id"`
	SubmittedBy *uuid.UUID `json:"submitted_by"`
	NewCreator  bool       `json:"new_creator"`
	Files       []file     `json:"files"`
	Status      string     `json:"status"`
	Outcome     *string    `json:"outcome"`
}

const itemColumns = "id, kind, project_id, version_id, submitted_by, new_creator, files, status, outcome"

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
	if _, err := tx.Exec(ctx, `INSERT INTO review_items (kind, project_id, version_id, submitted_by, new_creator, files, status)
		VALUES ('version', $1, $2, $3, $4, $5, 'scanning') ON CONFLICT DO NOTHING`,
		d.ProjectID, d.VersionID, submitter, d.NewCreator, d.Files); err != nil {
		return err
	}
	// Asked again, because it needs no review after all: the scan alone decides.
	if !d.NewCreator {
		if _, err := tx.Exec(ctx, `UPDATE review_items SET new_creator = false, status = 'scanning'
			WHERE kind = 'version' AND version_id = $1 AND new_creator AND outcome IS NULL`, d.VersionID); err != nil {
			return err
		}
	}
	items, err := loadItems(ctx, tx, "kind = 'version' AND version_id = $1", d.VersionID)
	if err != nil {
		return err
	}
	return evaluate(ctx, tx, items[0], false, false)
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
	judged := complete(it.Files, found)
	switch {
	case (bad || has(found, malicious)) && !taken:
		return decide(ctx, tx, it, nil, rejected, "automatic: a file is malicious")
	case it.Status == "scanning" && judged && (it.NewCreator || has(found, suspicious)):
		return open(ctx, tx, it, found)
	case it.Status == "scanning" && judged:
		return decide(ctx, tx, it, nil, approved, "automatic: no known threats found")
	case newSuspicion && it.Status == "closed" && !taken:
		// Stays published while someone looks.
		_, err := tx.Exec(ctx, "UPDATE review_items SET status = 'open' WHERE id = $1", it.ID)
		return err
	}
	return nil
}

func open(ctx context.Context, tx pgx.Tx, it item, found []fileVerdict) error {
	if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'open' WHERE id = $1", it.ID); err != nil {
		return err
	}
	return announce(ctx, tx, it, decisionData{Decision: inReview, Files: found})
}

func announce(ctx context.Context, tx pgx.Tx, it item, d decisionData) error {
	d.ItemID, d.ProjectID, d.VersionID = it.ID, it.ProjectID, it.VersionID
	_, err := event.Enqueue(ctx, tx, decisionMade, d)
	return err
}

// decide records a decision, closes the item and tells the others. A dismissed
// report changes nothing elsewhere. Nothing is approved unless every file has a
// verdict and none is malicious, whoever asks.
func decide(ctx context.Context, tx pgx.Tx, it item, moderator *uuid.UUID, decision, reason string) error {
	if decision == approved {
		found, err := verdicts(ctx, tx, it.Files)
		if err != nil {
			return err
		}
		switch {
		case has(found, malicious):
			// A false positive needs "scan unblock" and a rescan first.
			return httpx.Conflict("malicious_file", "a file of this version is malicious; it cannot be published")
		case len(it.Files) == 0 || !complete(it.Files, found):
			return httpx.Conflict("not_scanned", "a file of this version has no scan result yet")
		}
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
