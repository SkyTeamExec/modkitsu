-- +goose Up
-- Set while a crash has been told; cleared once the server ran again, but not
-- sooner than ten minutes later, so a crash loop is not a flood of messages.
ALTER TABLE servers ADD COLUMN crash_told_at timestamptz;
ALTER TABLE nodes ADD COLUMN offline_told boolean NOT NULL DEFAULT false;
