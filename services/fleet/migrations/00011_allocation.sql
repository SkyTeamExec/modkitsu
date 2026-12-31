-- +goose Up
-- What of the node's disk belongs to this server; 0: it shares what the others leave, as cpu_percent does.
ALTER TABLE servers ADD COLUMN disk_mb int NOT NULL DEFAULT 0;
