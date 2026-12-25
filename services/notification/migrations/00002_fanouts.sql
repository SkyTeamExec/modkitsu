-- +goose Up
-- How far a fan-out too large for one attempt has got: the last recipient whose
-- page is committed.
CREATE TABLE fanouts (
  key    text PRIMARY KEY,
  after  text NOT NULL
);
