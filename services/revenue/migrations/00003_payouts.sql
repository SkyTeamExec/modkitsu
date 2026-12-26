-- +goose Up
-- The ways to be paid. An administrator turns them on, once somebody can really send money that way.
CREATE TABLE payout_methods (
  id              text PRIMARY KEY,
  position        int NOT NULL,
  enabled         boolean NOT NULL DEFAULT false,
  fee_bps         int NOT NULL DEFAULT 0 CHECK (fee_bps BETWEEN 0 AND 5000),
  min_fee_micros  bigint NOT NULL DEFAULT 0 CHECK (min_fee_micros >= 0),
  minimum_micros  bigint NOT NULL DEFAULT 1000000 CHECK (minimum_micros > min_fee_micros)
);
INSERT INTO payout_methods (id, position) VALUES ('paypal', 1), ('usdc', 2), ('gift_card', 3), ('charity', 4);

-- What somebody asked to be paid. The money leaves their account in the ledger at once,
-- and comes back with a reversal when it is not sent.
CREATE TABLE payouts (
  id              uuid PRIMARY KEY, -- chosen by the page, so that sending twice asks once
  user_id         uuid NOT NULL,
  method          text NOT NULL REFERENCES payout_methods(id),
  amount_micros   bigint NOT NULL CHECK (amount_micros > 0),
  fee_micros      bigint NOT NULL CHECK (fee_micros >= 0 AND fee_micros < amount_micros),
  destination     text, -- where to send it; forgotten once it is decided
  hint            text NOT NULL, -- enough of it for its owner to recognize
  country         text NOT NULL DEFAULT '',
  status          text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested','paid','rejected','cancelled')),
  note            text NOT NULL DEFAULT '', -- the reference of the payment, or why it was not sent
  transaction_id  uuid NOT NULL UNIQUE REFERENCES ledger_transactions(id),
  reversal_id     uuid UNIQUE REFERENCES ledger_transactions(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  decided_at      timestamptz,
  CHECK ((status = 'requested') = (destination IS NOT NULL)),
  CHECK ((status IN ('rejected','cancelled')) = (reversal_id IS NOT NULL))
);
CREATE INDEX payouts_user ON payouts (user_id, id);
CREATE INDEX payouts_open ON payouts (created_at) WHERE status = 'requested';
