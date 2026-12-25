-- Synthetic catalog data for the load test (run.sh). Never for a real database.
-- psql -v projects=N. Ids are derived from numbers, so ClickHouse and k6 can
-- name a project without asking: project i is 00000000-0000-7000-8000-<hex i>.
\timing on
SET session_replication_role = replica; -- the data is consistent by construction
SET work_mem = '256MB';
SET maintenance_work_mem = '1GB';
SELECT setseed(0.42);

CREATE FUNCTION pg_temp.id(kind int, n bigint) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT format('00000000-0000-%s-8000-%s', 7000 + kind, lpad(to_hex(n), 12, '0'))::uuid $$;

-- A vocabulary of 8000 words, the first ones English, the rest made of syllables.
-- k6.js builds the same one.
CREATE FUNCTION pg_temp.word(k int) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE WHEN k < 40 THEN
    ('{cave,farm,craft,magic,storage,dragon,biome,village,machine,armor,weapon,ocean,forest,nether,sky,stone,copper,iron,quest,map,light,dark,horror,food,crop,rail,train,pipe,chest,door,boat,river,mountain,castle,portal,ore,tool,mob,world,block}'::text[])[k + 1]
  ELSE (SELECT s[1 + k % 40] || s[1 + (k / 40) % 40] || CASE WHEN k >= 1640 THEN s[1 + (k / 1600) % 40] ELSE '' END
    FROM (SELECT '{ba,be,bo,da,de,do,fa,fe,fo,ga,go,ka,ke,ko,la,le,lo,ma,me,mo,na,ne,no,pa,pe,po,ra,re,ro,sa,se,so,ta,te,to,va,ve,vo,za,zo}'::text[] s) t)
  END $$;
-- Word frequency falls off steeply, as in real text.
CREATE FUNCTION pg_temp.words(n int) RETURNS text LANGUAGE sql VOLATILE AS $$
  SELECT string_agg(pg_temp.word(floor(power(random(), 3) * 8000)::int), ' ') FROM generate_series(1, n) $$;

INSERT INTO projects (id, slug, type, title, summary, body_md, license, visibility, downloads, created_at, updated_at)
SELECT pg_temp.id(0, i), 'synth-' || i,
  (ARRAY['mod','mod','mod','mod','mod','mod','plugin','plugin','modpack','resourcepack','datapack'])[1 + i % 11],
  initcap(pg_temp.words(2 + i % 2)), pg_temp.words(8 + i % 8), 'Synthetic load test data. ' || pg_temp.words(30 + i % 50),
  'MIT', CASE WHEN i % 20 = 0 THEN 'draft' ELSE 'public' END,
  floor(power(random(), 8) * 5000000), now() - interval '3 years', now() - random() * interval '2 years'
FROM generate_series(1, :projects) i;

INSERT INTO project_members (project_id, user_id, role, share_bps, accepted)
SELECT pg_temp.id(0, i), pg_temp.id(9, i % 200000), 'owner', 10000, true FROM generate_series(1, :projects) i;

-- Three versions each, and 200 more for every thousandth project, as popular ones have.
CREATE TEMP TABLE v AS
SELECT n AS vn, (n - 1) / 3 + 1 AS i, (n - 1) % 3 AS k FROM generate_series(1, 3 * :projects::bigint) n
UNION ALL
SELECT 3 * :projects::bigint + row_number() OVER (), i, k FROM generate_series(1, :projects, 1000) i, generate_series(3, 202) k;

INSERT INTO versions (id, project_id, author_id, version_number, channel, side, status, changelog_md, published_at)
SELECT pg_temp.id(1, vn), pg_temp.id(0, i), pg_temp.id(9, i % 200000), '1.' || k || '.0',
  CASE WHEN vn % 10 = 0 THEN 'beta' ELSE 'release' END, (ARRAY['both','both','client','server'])[1 + vn % 4],
  CASE WHEN i % 20 = 0 THEN 'draft' ELSE 'published' END, '- ' || pg_temp.words(10),
  CASE WHEN i % 20 <> 0 THEN now() - interval '2 years' + k * interval '1 day' END
FROM v;

INSERT INTO version_files (version_id, sha512, filename, size_bytes, is_primary, uploader_id, verdict)
SELECT pg_temp.id(1, vn), encode(sha512(convert_to('synth-file-' || vn, 'UTF8')), 'hex'),
  'synth-' || i || '-1.' || k || '.0.jar', 1000 + vn % 5000000, true, pg_temp.id(9, i % 200000), 'clean'
FROM v;

INSERT INTO version_loaders (version_id, loader)
SELECT pg_temp.id(1, vn), CASE WHEN i % 11 IN (6, 7) THEN 'paper' ELSE (ARRAY['fabric','forge','neoforge','fabric','quilt'])[1 + i % 5] END FROM v;
INSERT INTO version_loaders (version_id, loader)
SELECT pg_temp.id(1, vn), CASE WHEN i % 11 IN (6, 7) THEN 'spigot' ELSE 'quilt' END FROM v WHERE i % 3 = 0 AND i % 5 <> 4;

INSERT INTO version_game_versions (version_id, game_version)
SELECT pg_temp.id(1, vn), (ARRAY['1.21.4','1.21.1','1.20.1','1.21.11','1.21.10','1.20.4','1.20.6','1.19.2','1.19.4','1.18.2','1.16.5','1.12.2'])[1 + (i + j) % 12]
FROM v, generate_series(0, 1) j;

-- One version in ten depends on another project.
INSERT INTO version_dependencies (id, version_id, target_project_id, kind)
SELECT pg_temp.id(2, vn), pg_temp.id(1, vn), pg_temp.id(0, 1 + (vn * 7919) % :projects), 'required' FROM v WHERE vn % 10 = 0;

-- What search would be told about each listed project; see services/catalog/grpc.go.
CREATE VIEW load_documents AS
SELECT json_build_object('id', p.id, 'slug', slug, 'type', type, 'title', title, 'summary', summary, 'body', body_md,
  'icon', '', 'downloads', downloads, 'updated_at', extract(epoch FROM updated_at)::bigint,
  'game_versions', d.games, 'loaders', d.loaders, 'sides', d.sides, 'compat', d.compat)::text AS doc
FROM projects p CROSS JOIN LATERAL (
  SELECT array_agg(DISTINCT g.game_version) games, array_agg(DISTINCT l.loader) loaders, array_agg(DISTINCT s) sides,
    array_agg(DISTINCT g.game_version || '|' || l.loader) compat
  FROM versions v JOIN version_game_versions g ON g.version_id = v.id JOIN version_loaders l ON l.version_id = v.id,
    unnest(CASE v.side WHEN 'both' THEN ARRAY['both','client','server'] ELSE ARRAY[v.side] END) s
  WHERE v.project_id = p.id AND v.status = 'published') d
WHERE p.visibility = 'public';

VACUUM ANALYZE;
