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

-- Events waiting to go to ClickHouse in a batch.
-- ponytail: a row write per event; buffer in memory behind a durable consumer
-- when Postgres cannot keep up.
CREATE TABLE pending_events (
  id            uuid PRIMARY KEY,
  kind          text NOT NULL CHECK (kind IN ('download','view')),
  occurred_at   timestamptz NOT NULL,
  project_id    uuid NOT NULL,
  version_id    uuid,
  country       text NOT NULL,
  source        text NOT NULL,
  visitor_hash  text NOT NULL
);
CREATE INDEX pending_events_time ON pending_events (occurred_at);

-- The first day this service counted; days from then on close by themselves.
CREATE TABLE started (
  one  boolean PRIMARY KEY DEFAULT true CHECK (one),
  day  date NOT NULL
);

CREATE TABLE closed_days (
  day        date PRIMARY KEY,
  closed_at  timestamptz NOT NULL DEFAULT now()
);

-- The permanent daily rollups, written with the closing of their day.
CREATE TABLE daily_stats (
  project_id  uuid NOT NULL,
  day         date NOT NULL REFERENCES closed_days,
  downloads   bigint NOT NULL,
  views       bigint NOT NULL,
  PRIMARY KEY (project_id, day)
);
