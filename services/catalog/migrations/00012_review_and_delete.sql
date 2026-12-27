-- +goose Up
-- A project is reviewed once, before its first version is published. A request that was
-- not sent yet and needs no review says so in the new way.
UPDATE outbox SET payload = jsonb_set(payload, '{data,approved}', 'true')
WHERE subject = 'catalog.review.requested.v1' AND published_at IS NULL AND payload->'data'->>'new_creator' = 'false';
ALTER TABLE versions DROP COLUMN modrinth_files; -- a copy counts as reviewed as a whole now

-- The row of a deleted project stays: earnings that are not settled, dependencies and
-- warnings about malicious files refer to it. Nobody is on its team any more.
ALTER TABLE projects ADD COLUMN deleted_at timestamptz;
CREATE OR REPLACE VIEW project_team AS
  SELECT project_id, user_id,
    (ARRAY['viewer','uploader','maintainer','owner'])[max(array_position(ARRAY['viewer','uploader','maintainer','owner'], role))] AS role
  FROM (
    SELECT m.project_id, m.user_id, m.role FROM project_members m
      JOIN projects p ON p.id = m.project_id WHERE m.accepted AND p.deleted_at IS NULL
    UNION ALL
    SELECT p.id, m.user_id, m.role FROM projects p
      JOIN organization_members m ON m.organization_id = p.organization_id WHERE m.accepted AND p.deleted_at IS NULL
  ) t GROUP BY project_id, user_id;
