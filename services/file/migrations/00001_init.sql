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

CREATE TABLE uploads (
  id          uuid PRIMARY KEY,
  user_id     uuid NOT NULL,
  version_id  uuid,  -- NULL for project images
  project_id  uuid NOT NULL,
  purpose     text NOT NULL CHECK (purpose IN ('file','icon','gallery')),
  filename    text NOT NULL,
  size_bytes  bigint NOT NULL CHECK (size_bytes > 0),
  is_primary  boolean NOT NULL DEFAULT false,
  sha512      text,
  status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','completed','rejected')),
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX uploads_pending ON uploads (user_id, created_at) WHERE status = 'pending';

CREATE TABLE blobs (
  sha512      text PRIMARY KEY,
  size_bytes  bigint NOT NULL,
  blocked     boolean NOT NULL DEFAULT false,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- Which published versions keep a blob in the public bucket.
CREATE TABLE public_refs (
  sha512      text NOT NULL REFERENCES blobs,
  version_id  uuid NOT NULL,
  project_id  uuid NOT NULL,
  PRIMARY KEY (sha512, version_id)
);
CREATE INDEX public_refs_project ON public_refs (project_id);

-- The last change of visibility catalog announced, so that late events lose.
CREATE TABLE project_state (
  project_id  uuid PRIMARY KEY,
  hidden      boolean NOT NULL DEFAULT false,
  changed_at  timestamptz NOT NULL DEFAULT '-infinity'
);
