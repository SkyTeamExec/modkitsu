-- +goose Up
-- What was put in a server from a site. A file in its folder without a row here came another way.
CREATE TABLE server_content (
  server_id    uuid NOT NULL REFERENCES servers ON DELETE CASCADE,
  source       text NOT NULL,
  project_id   text NOT NULL,
  version_id   text NOT NULL,
  file         text NOT NULL, -- without ".disabled"
  title        text NOT NULL,
  icon         text NOT NULL DEFAULT '',
  slug         text NOT NULL DEFAULT '',
  version      text NOT NULL,
  sha512       text NOT NULL DEFAULT '',
  published_at timestamptz NOT NULL,
  PRIMARY KEY (server_id, source, project_id)
);

-- What a plan costs for so many months. Nothing is charged by itself.
ALTER TABLE plans ADD COLUMN price_cents int NOT NULL DEFAULT 0 CHECK (price_cents >= 0);
ALTER TABLE plans ADD COLUMN period_months int NOT NULL DEFAULT 1 CHECK (period_months BETWEEN 1 AND 120);

-- Money that an administrator said was received, in US cents. It stays when the account goes.
CREATE TABLE plan_payments (
  id      uuid PRIMARY KEY,
  user_id uuid,
  plan_id uuid NOT NULL REFERENCES plans,
  cents   int NOT NULL CHECK (cents > 0),
  paid_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX plan_payments_paid ON plan_payments (paid_at);
