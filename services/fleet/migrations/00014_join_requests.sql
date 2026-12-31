-- +goose Up
-- Who asks to play on a private server. One that was declined stays, so that asking has an end.
CREATE TABLE join_requests (
  server_id   uuid NOT NULL REFERENCES servers ON DELETE CASCADE,
  user_id     uuid NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  declined_at timestamptz,
  PRIMARY KEY (server_id, user_id)
);
CREATE INDEX join_requests_user ON join_requests (user_id);
