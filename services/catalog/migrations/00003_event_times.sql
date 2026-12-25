-- +goose Up
-- See moderation: verdicts are kept with their times, in any order of arrival.
ALTER TABLE file_verdicts
  ADD COLUMN last         text CHECK (last IN ('clean','suspicious')),
  ADD COLUMN last_at      timestamptz NOT NULL DEFAULT '-infinity',
  ADD COLUMN malicious_at timestamptz NOT NULL DEFAULT '-infinity',
  ADD COLUMN unblocked_at timestamptz NOT NULL DEFAULT '-infinity';
UPDATE file_verdicts SET
  last = NULLIF(verdict, 'malicious'),
  last_at = CASE WHEN verdict = 'malicious' THEN '-infinity' ELSE now() END,
  malicious_at = CASE WHEN verdict = 'malicious' THEN now() ELSE '-infinity' END;
ALTER TABLE file_verdicts DROP COLUMN verdict;
ALTER TABLE file_verdicts ADD COLUMN verdict text GENERATED ALWAYS AS (
  CASE WHEN malicious_at > unblocked_at THEN 'malicious' WHEN last_at > malicious_at THEN last END) STORED;
-- When the hide or restore now in force was decided, and what to restore.
ALTER TABLE projects
  ADD COLUMN hidden_changed_at timestamptz NOT NULL DEFAULT '-infinity',
  ADD COLUMN visibility_before text CHECK (visibility_before IN ('draft','unlisted','public'));
