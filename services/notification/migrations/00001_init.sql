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

-- Only what differs from the default is stored: inbox on, email off.
CREATE TABLE preferences (
  user_id  uuid NOT NULL,
  kind     text NOT NULL,
  email    boolean NOT NULL,
  inbox    boolean NOT NULL,
  PRIMARY KEY (user_id, kind)
);

-- One per thing, person and channel, however often the event arrives. Inbox
-- rows are the inbox; email rows wait here until Novu has taken them.
CREATE TABLE deliveries (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id         uuid NOT NULL,
  channel         text NOT NULL CHECK (channel IN ('inbox','email')),
  dedup_key       text NOT NULL,
  kind            text NOT NULL,
  message         text NOT NULL,
  link            text NOT NULL,
  status          text NOT NULL CHECK (status IN ('pending','sent','failed')),
  attempts        int NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  read_at         timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, channel, dedup_key)
);
CREATE INDEX deliveries_inbox ON deliveries (user_id, id DESC) WHERE channel = 'inbox';
CREATE INDEX deliveries_due ON deliveries (next_attempt_at) WHERE status = 'pending';

-- Deleted accounts Novu still has to forget.
CREATE TABLE novu_erasures (
  user_id         uuid PRIMARY KEY,
  next_attempt_at timestamptz NOT NULL DEFAULT now()
);
