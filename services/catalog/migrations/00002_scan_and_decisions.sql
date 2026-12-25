-- +goose Up
-- The latest scan result of each file, also for files not attached yet.
CREATE TABLE file_verdicts (
  sha512   text PRIMARY KEY,
  verdict  text NOT NULL CHECK (verdict IN ('clean','suspicious','malicious'))
);
ALTER TABLE versions ADD COLUMN decided_at timestamptz;
