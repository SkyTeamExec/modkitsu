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
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO review_items (kind, project_id, version_id, submitted_by, new_creator, files, status)
		VALUES ('version', $1, $2, $3, $4, $5, 'scanning') ON CONFLICT DO NOTHING`,
		d.ProjectID, d.VersionID, d.SubmittedBy, d.NewCreator, d.Files); err != nil {
		return err
	}
	items, err := loadItems(ctx, tx, "kind = 'version' AND version_id = $1", d.VersionID)
	if err != nil {
		return err
	}
	return evaluate(ctx, tx, items[0], false)
}

func onScanCompleted(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d scanData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	var before string
	if err := tx.QueryRow(ctx, "SELECT verdict FROM file_verdicts WHERE sha512 = $1", d.SHA512).Scan(&before); err != nil &&
		!errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if before == malicious {
		d.Verdict = malicious // no later scan clears it
	} else if _, err := tx.Exec(ctx, `INSERT INTO file_verdicts (sha512, verdict, findings) VALUES ($1, $2, $3)
		ON CONFLICT (sha512) DO UPDATE SET verdict = EXCLUDED.verdict, findings = EXCLUDED.findings, scanned_at = now()`,
		d.SHA512, d.Verdict, d.Findings); err != nil {
		return err
	}
	items, err := loadItems(ctx, tx, "kind = 'version' AND files @> $1 ORDER BY id", []map[string]string{{"sha512": d.SHA512}})
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := evaluate(ctx, tx, it, before == clean && d.Verdict == suspicious); err != nil {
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
	rows, _ := tx.Query(ctx, "SELECT sha512, verdict FROM file_verdicts WHERE sha512 = ANY($1) ORDER BY sha512", hashes)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[fileVerdict])
}

func has(v []fileVerdict, verdict string) bool {
	return slices.ContainsFunc(v, func(f fileVerdict) bool { return f.Verdict == verdict })
}

// evaluate applies the publishing rules to a version. newSuspicion means a
// rescan found something in a file that was clean before.
func evaluate(ctx context.Context, tx pgx.Tx, it item, newSuspicion bool) error {
	found, err := verdicts(ctx, tx, it.Files)
	if err != nil {
		return err
	}
	taken := it.Outcome != nil && *it.Outcome == rejected
	complete := !slices.ContainsFunc(it.Files, func(f file) bool {
		return !slices.ContainsFunc(found, func(v fileVerdict) bool { return v.SHA512 == f.SHA512 })
	})
	switch {
	case has(found, malicious) && !taken:
		return decide(ctx, tx, it, nil, rejected, "automatic: a file is malicious")
	case it.Status == "scanning" && complete && (it.NewCreator || has(found, suspicious)):
		return open(ctx, tx, it, found)
	case it.Status == "scanning" && complete:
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
// report changes nothing elsewhere.
func decide(ctx context.Context, tx pgx.Tx, it item, moderator *uuid.UUID, decision, reason string) error {
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO decisions (item_id, project_id, version_id, moderator_id, decision, reason)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, it.ID, it.ProjectID, it.VersionID, moderator, decision, reason).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'closed', outcome = $2 WHERE id = $1", it.ID, decision); err != nil {
		return err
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

// onHashUnblocked forgets a verdict that an operator found to be wrong.
func onHashUnblocked(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d scanData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if err := serialize(ctx, tx); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM file_verdicts WHERE sha512 = $1 AND verdict = 'malicious'", d.SHA512)
	return err
}
