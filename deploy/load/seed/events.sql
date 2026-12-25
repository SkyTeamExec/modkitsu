-- One tenth of the synthetic events; run.sh runs it ten times. Projects are
-- picked with a steep skew, over the last 364 days, ids as in catalog.sql.
INSERT INTO download_events
SELECT generateUUIDv4(), now64(3, 'UTC') - toIntervalSecond(rand64() % (364 * 86400)) AS at,
    toUUID(concat('00000000-0000-7000-8000-', lower(leftPad(hex(p), 12, '0')))),
    toUUID(concat('00000000-0000-7001-8000-', lower(leftPad(hex((p - 1) * 3 + 1 + rand(1) % 3), 12, '0')))),
    ['ID','US','DE','BR','PL','GB','IN',''][1 + rand(2) % 8], 'web',
    lower(hex(sipHash128(rand(3) % 3000000, toDate(at))))
FROM (SELECT 1 + toUInt64(pow(randCanonical(), 4) * {projects:UInt64}) % {projects:UInt64} AS p FROM numbers({downloads:UInt64}));
INSERT INTO view_events
SELECT generateUUIDv4(), now64(3, 'UTC') - toIntervalSecond(rand64() % (364 * 86400)) AS at,
    toUUID(concat('00000000-0000-7000-8000-', lower(leftPad(hex(p), 12, '0')))),
    ['ID','US','DE','BR','PL','GB','IN',''][1 + rand(2) % 8], 'web',
    lower(hex(sipHash128(rand(3) % 3000000, toDate(at))))
FROM (SELECT 1 + toUInt64(pow(randCanonical(), 4) * {projects:UInt64}) % {projects:UInt64} AS p FROM numbers({views:UInt64}));
