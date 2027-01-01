-- +goose Up
-- What an instance of the launcher is made of, to copy it with a short code or to have it on another computer.
-- It names projects of the sites; no file is kept.
CREATE TABLE shared_instances (
  id          uuid PRIMARY KEY,
  owner_id    uuid NOT NULL,
  code        text NOT NULL UNIQUE,
  name        text NOT NULL,
  game        text NOT NULL,
  loader      text NOT NULL,
  content     jsonb NOT NULL,
  options     text NOT NULL,
  revision    int NOT NULL DEFAULT 1,
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX shared_instances_owner ON shared_instances (owner_id, updated_at);
