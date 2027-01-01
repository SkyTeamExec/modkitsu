-- +goose Up
-- How often each part of the site and each relay answered, a row for each day.
CREATE TABLE status_days (
  part   text NOT NULL,
  day    date NOT NULL DEFAULT (now() AT TIME ZONE 'utc')::date,
  checks int NOT NULL,
  up     int NOT NULL,
  at     timestamptz NOT NULL DEFAULT now(), -- of the last check
  PRIMARY KEY (part, day)
);
