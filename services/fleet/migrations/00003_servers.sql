-- +goose Up
CREATE TABLE servers (
  id               uuid PRIMARY KEY,
  node_id          uuid NOT NULL REFERENCES nodes ON DELETE CASCADE,
  owner_id         uuid NOT NULL, -- of the node
  name             text NOT NULL,
  loader           text NOT NULL,
  game_version     text NOT NULL,
  build            text NOT NULL DEFAULT '',
  runtime          text NOT NULL,
  memory_mb        int NOT NULL,
  cpu_percent      int NOT NULL DEFAULT 0,
  port             int NOT NULL,
  properties       jsonb NOT NULL DEFAULT '{}',
  auto_restart     boolean NOT NULL DEFAULT true,
  status           text NOT NULL DEFAULT 'installing',
  error            text NOT NULL DEFAULT '',
  memory_used_mb   int NOT NULL DEFAULT 0,
  install          jsonb NOT NULL,  -- what the node was told to fetch
  eula_accepted_by uuid,
  eula_accepted_at timestamptz NOT NULL DEFAULT now(),
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (node_id, port)
);
CREATE INDEX servers_owner ON servers (owner_id);
