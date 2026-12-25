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

-- The latest result of the scanner for each file.
CREATE TABLE file_verdicts (
  sha512      text PRIMARY KEY,
  verdict     text NOT NULL CHECK (verdict IN ('clean','suspicious','malicious')),
  findings    jsonb NOT NULL,
  scanned_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE review_items (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  kind          text NOT NULL CHECK (kind IN ('version','report')),
  project_id    uuid NOT NULL,
  version_id    uuid,
  submitted_by  uuid,  -- the reporter, for a report
  new_creator   boolean NOT NULL DEFAULT false,
  files         jsonb NOT NULL DEFAULT '[]',
  status        text NOT NULL CHECK (status IN ('scanning','open','closed')),
  outcome       text,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX review_items_version ON review_items (version_id) WHERE kind = 'version';
CREATE INDEX review_items_open ON review_items (id) WHERE status = 'open';
CREATE INDEX review_items_project ON review_items (project_id, id DESC);
CREATE INDEX review_items_files ON review_items USING gin (files jsonb_path_ops);

CREATE TABLE decisions (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  item_id       uuid NOT NULL REFERENCES review_items,
  project_id    uuid NOT NULL,
  version_id    uuid,
  moderator_id  uuid,  -- NULL for the pipeline
  decision      text NOT NULL CHECK (decision IN ('approved','rejected','hidden','restored','dismissed')),
  reason        text NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX decisions_version ON decisions (version_id, id DESC);
CREATE INDEX decisions_project ON decisions (project_id, id DESC);

CREATE TABLE appeals (
  id              uuid PRIMARY KEY,
  decision_id     uuid NOT NULL UNIQUE REFERENCES decisions,
  user_id         uuid NOT NULL,
  reason          text NOT NULL,
  status          text NOT NULL DEFAULT 'open' CHECK (status IN ('open','accepted','denied')),
  decided_by      uuid,
  decided_reason  text,
  created_at      timestamptz NOT NULL DEFAULT now(),
  decided_at      timestamptz
);
CREATE INDEX appeals_open ON appeals (id) WHERE status = 'open';

CREATE TABLE reports (
  id           uuid PRIMARY KEY,
  reporter_id  uuid NOT NULL,
  project_id   uuid NOT NULL,
  version_id   uuid,
  reason       text NOT NULL,
  item_id      uuid NOT NULL REFERENCES review_items,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reports_reporter ON reports (reporter_id);
CREATE INDEX reports_item ON reports (item_id);

CREATE TABLE audit_log (
  id        uuid PRIMARY KEY DEFAULT uuidv7(),
  actor_id  uuid NOT NULL,
  action    text NOT NULL,
  target_id uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementBegin
CREATE FUNCTION append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append only', TG_TABLE_NAME;
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION append_only();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION append_only();
CREATE TRIGGER decisions_no_change BEFORE UPDATE OR DELETE ON decisions
  FOR EACH ROW EXECUTE FUNCTION append_only();
CREATE TRIGGER decisions_no_truncate BEFORE TRUNCATE ON decisions
  FOR EACH STATEMENT EXECUTE FUNCTION append_only();
