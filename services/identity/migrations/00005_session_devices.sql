-- +goose Up
-- What a person needs to recognize a session: the browser and system by name, never the
-- address or the whole User-Agent. last_used_at is right to the hour.
ALTER TABLE sessions
  ADD COLUMN id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
  ADD COLUMN device text NOT NULL DEFAULT '',
  ADD COLUMN last_used_at timestamptz;
