-- +goose Up
-- What the pages are dressed as: one row, set by an administrator.
CREATE TABLE season (
  singleton  boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  name       text NOT NULL DEFAULT 'none' CHECK (name IN ('none','snow','spring','summer','autumn'))
);
INSERT INTO season DEFAULT VALUES;
