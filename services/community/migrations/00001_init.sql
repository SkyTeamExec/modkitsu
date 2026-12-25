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

CREATE TABLE idempotency_keys (
  user_id      uuid NOT NULL,
  route        text NOT NULL,
  key          text NOT NULL,
  request_hash bytea NOT NULL,
  resource_id  uuid NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, route, key)
);

CREATE TABLE deleted_users (user_id uuid PRIMARY KEY);

CREATE TABLE follows (
  user_id     uuid NOT NULL,
  project_id  uuid NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, project_id)
);
CREATE INDEX follows_project ON follows (project_id, user_id);

CREATE TABLE comments (
  id           uuid PRIMARY KEY,
  project_id   uuid NOT NULL,
  author_id    uuid NOT NULL,
  author_name  text NOT NULL,  -- copied, so that guests can read who wrote it
  body_md      text NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  deleted_by   uuid
);
CREATE INDEX comments_project ON comments (project_id, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX comments_author ON comments (author_id);

-- Staff actions. No personal data.
CREATE TABLE audit_log (
  id        uuid PRIMARY KEY DEFAULT uuidv7(),
  actor_id  uuid NOT NULL,
  action    text NOT NULL,
  target_id uuid NOT NULL,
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
