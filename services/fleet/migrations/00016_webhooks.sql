-- +goose Up
-- Where somebody is also told of a crash or a silent node.
CREATE TABLE webhooks (
  user_id uuid PRIMARY KEY,
  url     text NOT NULL
);
