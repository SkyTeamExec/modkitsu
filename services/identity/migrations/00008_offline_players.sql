-- +goose Up
-- The name a person plays with without Microsoft, given out here so that no two people of
-- ModKitsu share one. Its UUID is the one offline servers work out from the name themselves,
-- so worlds and servers agree on who it is, and it can never be the UUID of a Microsoft account.
CREATE TABLE offline_players (
  user_id    uuid PRIMARY KEY REFERENCES users,
  name       text NOT NULL,
  uuid       uuid NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(),
  renamed_at timestamptz NOT NULL DEFAULT now()
);
-- Servers compare names without case.
CREATE UNIQUE INDEX offline_players_name ON offline_players (lower(name));
