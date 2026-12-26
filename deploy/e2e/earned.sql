-- Gives :who $500 of a settled month that is long over. Only for the test stack.
BEGIN;
SELECT uuidv7() AS tx, (coalesce(max(period), '1990-01-01') + interval '1 month')::date AS month
  FROM settlements WHERE period < '2020-01-01' \gset
INSERT INTO ledger_transactions (id, idempotency_key, kind) VALUES (:'tx', 'seed:' || :'tx', 'ad_revenue');
INSERT INTO ledger_entries (id, transaction_id, account, amount_micros)
  VALUES (uuidv7(), :'tx', 'ad_network', -500000000), (uuidv7(), :'tx', 'user:' || :'who', 500000000);
INSERT INTO settlements (period, net_micros, creator_bps, transaction_id) VALUES (:'month', 500000000, 10000, :'tx');
COMMIT;
