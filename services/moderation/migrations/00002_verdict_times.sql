-- +goose Up
-- Verdicts are kept with their times, so that the order they arrive in does not
-- matter. A malicious one holds until an unblock made after it; then the hash
-- needs a scan newer than the malicious one.
ALTER TABLE file_verdicts
  ADD COLUMN last         text CHECK (last IN ('clean','suspicious')),
  ADD COLUMN last_at      timestamptz NOT NULL DEFAULT '-infinity',
  ADD COLUMN malicious_at timestamptz NOT NULL DEFAULT '-infinity',
  ADD COLUMN unblocked_at timestamptz NOT NULL DEFAULT '-infinity';
UPDATE file_verdicts SET
  last = NULLIF(verdict, 'malicious'),
  last_at = CASE WHEN verdict = 'malicious' THEN '-infinity' ELSE scanned_at END,
  malicious_at = CASE WHEN verdict = 'malicious' THEN scanned_at ELSE '-infinity' END;
ALTER TABLE file_verdicts DROP COLUMN verdict;
ALTER TABLE file_verdicts ADD COLUMN verdict text GENERATED ALWAYS AS (
  CASE WHEN malicious_at > unblocked_at THEN 'malicious' WHEN last_at > malicious_at THEN last END) STORED;
