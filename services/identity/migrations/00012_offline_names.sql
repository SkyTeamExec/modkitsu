-- +goose Up
-- Names that people played offline with before they took another user name. Offline servers know a
-- player by nothing but the name, so each stays with the person whose worlds it opens.
CREATE TABLE former_offline_names (
  name    text PRIMARY KEY, -- in lower case
  user_id uuid NOT NULL REFERENCES users
);
