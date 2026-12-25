package main

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// target is what file reports about an upload, and what a rescan repeats.
type target struct {
	UploadID  uuid.UUID `json:"upload_id"`
	VersionID uuid.UUID `json:"version_id"`
	ProjectID uuid.UUID `json:"project_id"`
	SHA512    string    `json:"sha512"` // object "blobs/<sha512>" in quarantine
	Filename  string    `json:"filename"`
	Size      int64     `json:"size_bytes"`
}

type completedData struct {
	UploadID  uuid.UUID `json:"upload_id"`
	VersionID uuid.UUID `json:"version_id"`
	ProjectID uuid.UUID `json:"project_id"`
	SHA512    string    `json:"sha512"`
	Verdict   string    `json:"verdict"`
	Findings  []finding `json:"findings"`
}

type worker struct {
	scanner
	s3     *minio.Client
	bucket string // quarantine
	pool   *pgxpool.Pool
}

// handle scans one file. An error leaves it without a verdict, and so in
// quarantine; the event is redelivered and at last dead-lettered.
func (w *worker) handle(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var t target
	if err := json.Unmarshal(e.Data, &t); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	// Outside tx, so the row survives a failure and rescan can find it.
	if _, err := w.pool.Exec(ctx, `INSERT INTO scans (upload_id, version_id, project_id, sha512, filename, size_bytes)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
		t.UploadID, t.VersionID, t.ProjectID, t.SHA512, t.Filename, t.Size); err != nil {
		return err
	}
	var blocked bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM hash_verdicts WHERE sha512 = $1 AND verdict = 'malicious')",
		t.SHA512).Scan(&blocked); err != nil {
		return err
	}
	verdict, findings := verdictMalicious, []finding{{"hashes", "blocked_hash", verdictMalicious, "this file is already known as malicious"}}
	if !blocked {
		var err error
		if verdict, findings, err = w.fetchAndScan(ctx, t); err != nil {
			return fmt.Errorf("scan upload %s: %w", t.UploadID, err)
		}
	}
	if findings == nil {
		findings = []finding{}
	}
	slog.InfoContext(ctx, "scanned", "upload", t.UploadID, "verdict", verdict)
	if _, err := tx.Exec(ctx, "UPDATE scans SET status = 'done', verdict = $2, finished_at = now() WHERE upload_id = $1",
		t.UploadID, verdict); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM scan_findings WHERE upload_id = $1", t.UploadID); err != nil {
		return err
	}
	for _, f := range findings {
		if _, err := tx.Exec(ctx, "INSERT INTO scan_findings (upload_id, engine, rule, severity, detail) VALUES ($1, $2, $3, $4, $5)",
			t.UploadID, f.Engine, f.Rule, f.Severity, f.Detail); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hash_verdicts AS h (sha512, verdict) VALUES ($1, $2)
		ON CONFLICT (sha512) DO UPDATE SET verdict = EXCLUDED.verdict, updated_at = now() WHERE h.verdict <> 'malicious'`,
		t.SHA512, verdict); err != nil {
		return err
	}
	_, err := event.Enqueue(ctx, tx, scanCompleted,
		completedData{t.UploadID, t.VersionID, t.ProjectID, t.SHA512, verdict, findings})
	return err
}

// fetchAndScan downloads to a file of our own naming, never one from the upload.
func (w *worker) fetchAndScan(ctx context.Context, t target) (string, []finding, error) {
	obj, err := w.s3.GetObject(ctx, w.bucket, "blobs/"+t.SHA512, minio.GetObjectOptions{})
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = obj.Close() }()
	f, err := os.CreateTemp("", "upload-")
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	h := sha512.New()
	// One byte over the limit is enough for scan to reject it.
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(obj, w.maxBytes+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return "", nil, fmt.Errorf("download: %w", err)
	}
	if n <= w.maxBytes && hex.EncodeToString(h.Sum(nil)) != t.SHA512 {
		return "", nil, errors.New("the object does not have the hash of the upload")
	}
	return w.scan(ctx, f.Name(), t.Filename)
}

// rescan queues every known file again, after rules or signatures changed. It
// also picks up files whose attempts ran out.
func rescan(ctx context.Context, pool *pgxpool.Pool, _ []string) error {
	var n int
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, "SELECT upload_id, version_id, project_id, sha512, filename, size_bytes FROM scans ORDER BY created_at")
		targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[target])
		if err != nil {
			return err
		}
		n = len(targets)
		for _, t := range targets {
			if _, err := event.Enqueue(ctx, tx, rescanRequested, t); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		fmt.Printf("queued %d files for scanning; the running service picks them up\n", n)
	}
	return err
}

type unblockedData struct {
	SHA512 string `json:"sha512"`
}

// unblock is "scan unblock <sha512> <reason>": it lifts the block on a false
// positive here and tells the other services to do the same.
func unblock(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
		return errors.New(`usage: scan unblock <sha512> "<reason>"`)
	}
	sum, reason := args[0], args[1]
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM hash_verdicts WHERE sha512 = $1 AND verdict = 'malicious'", sum)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("that hash is not blocked")
		}
		if _, err := tx.Exec(ctx, "INSERT INTO audit_log (action, sha512, reason) VALUES ('hash.unblock', $1, $2)", sum, reason); err != nil {
			return err
		}
		_, err = event.Enqueue(ctx, tx, hashUnblocked, unblockedData{sum})
		return err
	})
	if err == nil {
		fmt.Println("unblocked; fix the rule, then run \"scan rescan\" to judge the file again")
	}
	return err
}
