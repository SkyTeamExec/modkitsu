-- A year of closed days with numbers for the first :projects projects, which
-- hold the ones the stats scenario reads. Synthetic.
\timing on
INSERT INTO closed_days (day) SELECT d::date FROM generate_series(current_date - 365, current_date - 2, '1 day') d
ON CONFLICT DO NOTHING;
INSERT INTO daily_stats (project_id, day, downloads, views)
SELECT format('00000000-0000-7000-8000-%s', lpad(to_hex(i), 12, '0'))::uuid, c.day, i % 97, i % 389
FROM closed_days c CROSS JOIN generate_series(1, :projects) i;
VACUUM ANALYZE daily_stats;
