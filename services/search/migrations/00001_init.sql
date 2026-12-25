-- +goose Up
-- Search has no source data: everything here can be thrown away and rebuilt with
-- "search reindex". outbox and processed_events are what platform/event needs.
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

-- Projects whose indexed document may be out of date.
CREATE SEQUENCE pending_seq;
CREATE TABLE pending (
  project_id      uuid PRIMARY KEY,
  seq             bigint NOT NULL DEFAULT nextval('pending_seq'), -- changes with every event
  attempts        int NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX pending_due ON pending (attempts, next_attempt_at);

-- The index a running reindex is filling; it also gets every change.
CREATE TABLE index_state (
  only_row  boolean PRIMARY KEY DEFAULT true CHECK (only_row),
  building  text
);
INSERT INTO index_state DEFAULT VALUES;
