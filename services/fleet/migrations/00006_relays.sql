-- +goose Up
-- A relay has no key until the machine it runs on used the token.
CREATE TABLE relays (
  id           uuid PRIMARY KEY,
  name         text NOT NULL,
  region       text NOT NULL DEFAULT '',
  address      text NOT NULL,
  token_hash   bytea UNIQUE,
  token_until  timestamptz,
  sign_key     bytea UNIQUE,
  pin          text NOT NULL DEFAULT '',
  version      text NOT NULL DEFAULT '',
  draining     boolean NOT NULL DEFAULT false,
  last_seen_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE servers ADD COLUMN relay boolean NOT NULL DEFAULT false;

-- A player may join and nothing else.
ALTER TABLE members DROP CONSTRAINT members_role_check;
ALTER TABLE members ADD CONSTRAINT members_role_check CHECK (role IN ('admin', 'operator', 'viewer', 'player'));
