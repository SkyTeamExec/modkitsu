-- +goose Up
-- Logs of the game that somebody shares to be helped. Whoever has the link reads one, so its id is random
-- and not in the order of time. Nobody keeps it for longer than three months.
CREATE TABLE logs (
  id          uuid PRIMARY KEY,
  owner_id    uuid NOT NULL,
  title       text NOT NULL,
  body        text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  expires_at  timestamptz NOT NULL DEFAULT now() + interval '3 months'
);
CREATE INDEX logs_owner ON logs (owner_id, created_at);
CREATE INDEX logs_expires ON logs (expires_at);
