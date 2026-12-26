-- +goose Up
-- Pictures are copies of ours. A row without a picture means its owner removed it,
-- so signing in does not fetch the provider's again.
CREATE TABLE user_avatars (
  user_id    uuid PRIMARY KEY REFERENCES users,
  jpeg       bytea,
  updated_at timestamptz NOT NULL DEFAULT now()
);
-- From now on this is the path of our copy. The next sign-in makes one.
UPDATE users SET avatar_url = '';
-- For finding people by the start of their name.
CREATE INDEX users_username_prefix ON users (lower(username) text_pattern_ops);
