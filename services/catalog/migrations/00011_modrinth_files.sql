-- +goose Up
-- SHA-512 of the files Modrinth serves for a copied version. With these files alone it needs no review.
ALTER TABLE versions ADD COLUMN modrinth_files text[];

UPDATE versions v SET modrinth_files = f.hashes FROM (
  SELECT payload->'data'->>'version_id' AS id, array_agg(payload->'data'->>'sha512') AS hashes FROM outbox
  WHERE subject = 'catalog.fetch.requested.v1' AND payload->'data'->>'purpose' = 'file' GROUP BY 1
) f WHERE f.id = v.id::text;

-- Asks again about the copies that wait for a moderator. Later, so that moderation is
-- updated too when it hears of it.
INSERT INTO outbox (id, subject, payload, next_attempt_at)
SELECT n.id, o.subject, jsonb_set(jsonb_set(o.payload, '{id}', to_jsonb(n.id)), '{data,new_creator}', 'false'), now() + interval '10 minutes'
FROM versions v
JOIN outbox o ON o.subject = 'catalog.review.requested.v1' AND o.payload->'data'->>'version_id' = v.id::text
CROSS JOIN LATERAL (SELECT gen_random_uuid() AS id WHERE v.id IS NOT NULL) n
WHERE v.status IN ('scanning', 'in_review')
  AND v.modrinth_files @> (SELECT array_agg(sha512) FROM version_files WHERE version_id = v.id);
