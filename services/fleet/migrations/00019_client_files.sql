-- +goose Up
-- Whether players get the scripts and settings of the server along with its mods.
ALTER TABLE servers ADD COLUMN share_files boolean NOT NULL DEFAULT false;
