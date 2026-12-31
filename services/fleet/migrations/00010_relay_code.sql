-- +goose Up
-- The code itself, so that an admin can copy it again until a relay used it. It is good for
-- one registration and is emptied by it.
ALTER TABLE relays ADD COLUMN token text;
