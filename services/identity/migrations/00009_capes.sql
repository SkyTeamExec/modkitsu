-- +goose Up
-- A cape is kept like a skin. One of each is worn at a time.
ALTER TABLE user_skins ADD COLUMN cape boolean NOT NULL DEFAULT false;
DROP INDEX user_skins_active;
CREATE UNIQUE INDEX user_skins_active ON user_skins (user_id, cape) WHERE active;
