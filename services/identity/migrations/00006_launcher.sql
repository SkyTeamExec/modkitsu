-- +goose Up
-- A name that was given up stays with its owner for a while, so that nobody can pose as
-- them. One row each: whoever holds a name back cannot give up another.
CREATE TABLE former_names (
  user_id    uuid PRIMARY KEY REFERENCES users,
  name       text NOT NULL,
  held_until timestamptz NOT NULL
);
CREATE INDEX ON former_names (name);

-- Skins never change: an edited one is another one, so their pictures can be cached for good.
CREATE TABLE user_skins (
  id         uuid PRIMARY KEY,
  user_id    uuid NOT NULL REFERENCES users,
  name       text NOT NULL,
  slim       boolean NOT NULL,
  active     boolean NOT NULL DEFAULT false,
  png        bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON user_skins (user_id);
CREATE UNIQUE INDEX user_skins_active ON user_skins (user_id) WHERE active;
