-- +goose Up
CREATE TABLE outbox (
  id            uuid PRIMARY KEY,
  subject       text NOT NULL,
  payload       jsonb NOT NULL,
  traceparent   text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  published_at  timestamptz,
  next_attempt_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX outbox_pending ON outbox (next_attempt_at, created_at) WHERE published_at IS NULL;

CREATE TABLE processed_events (
  consumer  text NOT NULL,
  event_id  uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (consumer, event_id)
);

CREATE TABLE deleted_users (user_id uuid PRIMARY KEY);

-- One row. The platform stays closed to everyone but admins until it is opened.
CREATE TABLE settings (
  id   boolean PRIMARY KEY DEFAULT true CHECK (id),
  open boolean NOT NULL DEFAULT false
);
INSERT INTO settings DEFAULT VALUES;

CREATE TABLE plans (
  id          uuid PRIMARY KEY,
  name        text NOT NULL UNIQUE,
  description text NOT NULL DEFAULT '',
  limits      jsonb NOT NULL DEFAULT '{}', -- an absent key is unlimited
  is_default  boolean NOT NULL DEFAULT false,
  active      boolean NOT NULL DEFAULT true,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX plans_one_default ON plans (is_default) WHERE is_default;
INSERT INTO plans (id, name, limits, is_default)
VALUES (gen_random_uuid(), 'Free', '{"servers": 1, "nodes": 1, "relay_players": 10}', true);

CREATE TABLE user_plans (
  user_id    uuid PRIMARY KEY,
  plan_id    uuid NOT NULL REFERENCES plans,
  expires_at timestamptz,
  given_by   uuid,
  given_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE listings (
  id          uuid PRIMARY KEY,
  owner_id    uuid NOT NULL,
  name        text NOT NULL,
  address     text NOT NULL,
  description text NOT NULL DEFAULT '',
  tags        text[] NOT NULL DEFAULT '{}',
  verify_code text NOT NULL,
  verified_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (owner_id, address)
);
CREATE UNIQUE INDEX listings_one_verified ON listings (address) WHERE verified_at IS NOT NULL;
CREATE INDEX listings_tags ON listings USING gin (tags);

-- No personal data here: entries outlive deleted accounts.
CREATE TABLE audit_log (
  id        uuid PRIMARY KEY,
  actor_id  uuid,
  action    text NOT NULL,
  target_id uuid,
  data      jsonb NOT NULL DEFAULT '{}',
  at        timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE FUNCTION audit_log_is_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'audit_log is append only';
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION audit_log_is_append_only();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION audit_log_is_append_only();
