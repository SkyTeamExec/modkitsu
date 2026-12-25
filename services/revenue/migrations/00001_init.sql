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

-- A rate holds from effective_from, always the first day of a month, until the next.
CREATE TABLE share_rates (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  creator_bps     int NOT NULL DEFAULT 8000 CHECK (creator_bps BETWEEN 0 AND 10000),
  effective_from  date NOT NULL UNIQUE CHECK (extract(day FROM effective_from) = 1),
  created_by      uuid NOT NULL
);
INSERT INTO share_rates (creator_bps, effective_from, created_by)
  VALUES (8000, '2000-01-01', '00000000-0000-0000-0000-000000000000');

CREATE TABLE ledger_transactions (
  id               uuid PRIMARY KEY,
  idempotency_key  text NOT NULL UNIQUE,
  kind             text NOT NULL CHECK (kind IN ('ad_revenue','payout','reversal')),
  created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ledger_entries (
  id              uuid PRIMARY KEY,
  transaction_id  uuid NOT NULL REFERENCES ledger_transactions(id),
  account         text NOT NULL,
  currency        char(3) NOT NULL DEFAULT 'USD',
  amount_micros   bigint NOT NULL CHECK (amount_micros <> 0)
);
CREATE INDEX ledger_entries_account ON ledger_entries (account, id);
CREATE INDEX ledger_entries_transaction ON ledger_entries (transaction_id);

-- Staff and money actions. No personal data.
CREATE TABLE audit_log (
  id        uuid PRIMARY KEY DEFAULT uuidv7(),
  actor_id  uuid NOT NULL,
  action    text NOT NULL,
  target_id uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE FUNCTION is_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append only', TG_TABLE_NAME;
END $$;
-- +goose StatementEnd
CREATE TRIGGER ledger_transactions_no_change BEFORE UPDATE OR DELETE ON ledger_transactions
  FOR EACH ROW EXECUTE FUNCTION is_append_only();
CREATE TRIGGER ledger_transactions_no_truncate BEFORE TRUNCATE ON ledger_transactions
  FOR EACH STATEMENT EXECUTE FUNCTION is_append_only();
CREATE TRIGGER ledger_entries_no_change BEFORE UPDATE OR DELETE ON ledger_entries
  FOR EACH ROW EXECUTE FUNCTION is_append_only();
CREATE TRIGGER ledger_entries_no_truncate BEFORE TRUNCATE ON ledger_entries
  FOR EACH STATEMENT EXECUTE FUNCTION is_append_only();
CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION is_append_only();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION is_append_only();

-- Checked when the database transaction commits, so no way in leaves a ledger
-- transaction that does not sum to zero in each currency.
-- ponytail: sums the whole transaction once per entry; settlements of many
-- thousand entries would want one check per transaction.
-- +goose StatementBegin
CREATE FUNCTION ledger_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ledger_entries WHERE transaction_id = NEW.transaction_id
             GROUP BY currency HAVING sum(amount_micros) <> 0) THEN
    RAISE EXCEPTION 'ledger transaction % does not sum to zero', NEW.transaction_id;
  END IF;
  RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER ledger_entries_balanced AFTER INSERT ON ledger_entries
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ledger_balanced();

-- One settlement of a period stands at a time; a reversed one can be replaced.
CREATE TABLE settlements (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  period          date NOT NULL,
  net_micros      bigint NOT NULL CHECK (net_micros > 0),
  creator_bps     int NOT NULL,
  transaction_id  uuid NOT NULL UNIQUE REFERENCES ledger_transactions(id),
  reversal_id     uuid UNIQUE REFERENCES ledger_transactions(id),
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX settlements_standing ON settlements (period) WHERE reversal_id IS NULL;

-- What analytics said about each closed day. A day may come in several parts.
CREATE TABLE day_parts (
  day    date NOT NULL,
  part   int NOT NULL,
  parts  int NOT NULL,
  PRIMARY KEY (day, part)
);
CREATE TABLE project_views (
  day         date NOT NULL,
  project_id  uuid NOT NULL,
  views       bigint NOT NULL CHECK (views > 0),
  PRIMARY KEY (day, project_id)
);
