-- +goose Up
-- Where a relay is: two letters, from the address it connects from unless an admin chose.
-- The region that was typed before is not read any more.
ALTER TABLE relays ADD COLUMN country text NOT NULL DEFAULT '' CHECK (country ~ '^([A-Z]{2})?$');
ALTER TABLE relays ADD COLUMN country_fixed boolean NOT NULL DEFAULT false;

-- What the relays measured, summed up for each minute and kept for 30 days.
CREATE TABLE relay_samples (
  relay_id        uuid NOT NULL REFERENCES relays ON DELETE CASCADE,
  at              timestamptz NOT NULL,
  beats           int NOT NULL,
  seconds         double precision NOT NULL,
  cpu_percent     double precision NOT NULL, -- of all beats together, as the next two
  memory_mb       bigint NOT NULL,
  players         bigint NOT NULL,
  received_bytes  bigint NOT NULL,
  sent_bytes      bigint NOT NULL,
  latency_ms      double precision NOT NULL, -- of the beats that had one
  latencies       int NOT NULL,
  PRIMARY KEY (relay_id, at)
);
CREATE INDEX relay_samples_at ON relay_samples (at);
