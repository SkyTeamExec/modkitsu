-- +goose Up
-- A name can change once a week, and each one that was given up is still held for 30 days,
-- so one person can now hold several.
ALTER TABLE users ADD COLUMN renamed_at timestamptz;
UPDATE users u SET renamed_at = f.held_until - interval '30 days' FROM former_names f WHERE f.user_id = u.id;
DELETE FROM former_names WHERE held_until <= now();
ALTER TABLE former_names DROP CONSTRAINT former_names_pkey;
DROP INDEX former_names_name_idx;
ALTER TABLE former_names ADD PRIMARY KEY (name);
CREATE INDEX ON former_names (user_id);
