-- +goose Up
-- Launchers refuse a lease of an older epoch than the one they have. Raise it with every change of a name.
ALTER TABLE offline_players ADD COLUMN epoch bigint NOT NULL DEFAULT 1;
