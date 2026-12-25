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

-- One row per completed upload. "pending" without an event in flight means the
-- attempts ran out: "scan rescan" queues it again.
CREATE TABLE scans (
  upload_id    uuid PRIMARY KEY,
  version_id   uuid NOT NULL,
  project_id   uuid NOT NULL,
  sha512       text NOT NULL,
  filename     text NOT NULL,
  size_bytes   bigint NOT NULL,
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','done')),
  verdict      text CHECK (verdict IN ('clean','suspicious','malicious')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  finished_at  timestamptz
);
CREATE INDEX scans_hash ON scans (sha512);

CREATE TABLE scan_findings (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  upload_id  uuid NOT NULL REFERENCES scans,
  engine     text NOT NULL,
  rule       text NOT NULL,
  severity   text NOT NULL,
  detail     text NOT NULL
);
CREATE INDEX scan_findings_upload ON scan_findings (upload_id);

-- A malicious hash stays blocked: no later scan clears it.
CREATE TABLE hash_verdicts (
  sha512      text PRIMARY KEY,
  verdict     text NOT NULL,
  updated_at  timestamptz NOT NULL DEFAULT now()
);
