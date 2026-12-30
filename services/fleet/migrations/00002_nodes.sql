-- +goose Up
CREATE TABLE nodes (
  id           uuid PRIMARY KEY,
  owner_id     uuid NOT NULL,
  name         text NOT NULL,
  location     text NOT NULL DEFAULT '',
  description  text NOT NULL DEFAULT '',
  sign_key     bytea NOT NULL UNIQUE, -- Ed25519, proves who connects
  box_key      bytea NOT NULL,        -- X25519, to seal secrets to the node
  info         jsonb NOT NULL,        -- what the agent says it is; not trusted
  usage        jsonb,
  maintenance  boolean NOT NULL DEFAULT false,
  last_seen_at timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX nodes_owner ON nodes (owner_id) WHERE revoked_at IS NULL;

CREATE TABLE enrollments (
  token_hash bytea PRIMARY KEY,
  owner_id   uuid NOT NULL,
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE commands (
  id         uuid PRIMARY KEY,
  node_id    uuid NOT NULL REFERENCES nodes ON DELETE CASCADE,
  server_id  uuid,
  kind       text NOT NULL,
  payload    jsonb,
  status     text NOT NULL DEFAULT 'queued'
             CHECK (status IN ('queued', 'sent', 'succeeded', 'failed', 'expired')),
  actor_id   uuid,
  deadline   timestamptz NOT NULL,
  error      text NOT NULL DEFAULT '',
  result     jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX commands_node ON commands (node_id, created_at DESC);
