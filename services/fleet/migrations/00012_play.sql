-- +goose Up
-- What others see of a server, and the code of its invitation.
ALTER TABLE servers
  ADD COLUMN code        text NOT NULL UNIQUE DEFAULT substr(replace(gen_random_uuid()::text, '-', ''), 1, 12), -- the random half of it
  ADD COLUMN public      boolean NOT NULL DEFAULT false,
  ADD COLUMN hidden      boolean NOT NULL DEFAULT false, -- an admin took it off the list
  ADD COLUMN title       text NOT NULL DEFAULT '',
  ADD COLUMN description text NOT NULL DEFAULT '',
  ADD COLUMN address     text NOT NULL DEFAULT '', -- where players go without the relay
  ADD COLUMN discord     text NOT NULL DEFAULT '',
  ADD COLUMN website     text NOT NULL DEFAULT '',
  ADD COLUMN links       text[] NOT NULL DEFAULT '{}',
  -- What its node said last.
  ADD COLUMN online_mode  boolean NOT NULL DEFAULT true,
  ADD COLUMN players      int NOT NULL DEFAULT 0,
  ADD COLUMN players_most int NOT NULL DEFAULT 0,
  ADD COLUMN player_names text[] NOT NULL DEFAULT '{}',
  ADD COLUMN since        timestamptz;
CREATE INDEX servers_public ON servers (players DESC) WHERE public;

ALTER TABLE nodes ADD COLUMN country text NOT NULL DEFAULT ''; -- two letters, from where it connects

CREATE TABLE server_pictures (
  server_id uuid NOT NULL REFERENCES servers ON DELETE CASCADE,
  kind      text NOT NULL CHECK (kind IN ('icon', 'banner')),
  version   text NOT NULL,
  jpeg      bytea NOT NULL,
  PRIMARY KEY (server_id, kind)
);

-- What a file is, by its content. An empty source: nobody knew it at that time.
CREATE TABLE known_files (
  sha512      text PRIMARY KEY,
  source      text NOT NULL,
  project_id  text NOT NULL DEFAULT '',
  version_id  text NOT NULL DEFAULT '',
  title       text NOT NULL DEFAULT '',
  icon        text NOT NULL DEFAULT '',
  slug        text NOT NULL DEFAULT '',
  version     text NOT NULL DEFAULT '',
  client_side text NOT NULL DEFAULT '',
  url         text NOT NULL DEFAULT '', -- where it is downloaded; empty if its site does not let others
  seen_at     timestamptz NOT NULL DEFAULT now()
);
