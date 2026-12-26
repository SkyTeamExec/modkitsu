-- +goose Up
-- The Modrinth project this one was copied from. Unique: a project is copied once.
ALTER TABLE projects ADD COLUMN modrinth_id text UNIQUE;
