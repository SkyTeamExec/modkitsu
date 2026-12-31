-- +goose Up
-- Mods that only the players of a server use: they lie in a folder that the server does not load.
ALTER TABLE server_content ADD COLUMN client_only boolean NOT NULL DEFAULT false;
