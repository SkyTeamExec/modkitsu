-- +goose Up
-- Plans limit nodes, servers and players on a relay, and nothing about the machines:
-- those are their owners'.
UPDATE plans SET limits = limits - ARRAY['listings', 'memory_per_server_mb', 'memory_total_mb', 'cpu_per_server_percent',
  'disk_per_server_mb', 'members_per_server', 'schedules_per_server', 'backups_per_server', 'databases_per_server',
  'extra_ports_per_server', 'metric_retention_days'];

ALTER TABLE servers ADD COLUMN disk_used_mb int NOT NULL DEFAULT 0;
-- When the node makes snapshots by itself; NULL: never.
ALTER TABLE servers ADD COLUMN snapshots jsonb;
CREATE INDEX servers_node ON servers (node_id);

-- Someone who renews is sent an invoice before each period; nobody is ever charged
-- without paying it themselves.
ALTER TABLE user_plans ADD COLUMN renews boolean NOT NULL DEFAULT false;
-- What was said about the end of this period: 0 nothing, 1 due, 2 overdue, 3 ended.
ALTER TABLE user_plans ADD COLUMN told smallint NOT NULL DEFAULT 0;

CREATE TABLE invoices (
  id            uuid PRIMARY KEY,
  user_id       uuid, -- NULL once the account is gone
  plan_id       uuid NOT NULL REFERENCES plans,
  cents         int NOT NULL CHECK (cents > 0),
  period_months int NOT NULL,
  status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'paid', 'void', 'refunded')),
  due_at        timestamptz NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  paid_at       timestamptz,
  order_id      text,        -- of PayPal, the latest one
  capture_id    text UNIQUE, -- of PayPal, the money itself
  adds          interval     -- how long it made the plan last; months differ, and a refund takes back the same
);
CREATE INDEX invoices_user ON invoices (user_id, id DESC);
CREATE UNIQUE INDEX invoices_one_open ON invoices (user_id) WHERE status = 'open';

ALTER TABLE plan_payments ADD COLUMN invoice_id uuid UNIQUE REFERENCES invoices;
ALTER TABLE plan_payments ADD COLUMN refunded_at timestamptz;
