-- +goose Up
CREATE TABLE organizations (
  id          uuid PRIMARY KEY,
  slug        text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9-]{3,64}$'),
  name        text NOT NULL,
  summary     text NOT NULL DEFAULT '',
  icon_blob   text,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE organization_members (
  organization_id  uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  user_id          uuid NOT NULL,
  role             text NOT NULL CHECK (role IN ('owner','maintainer','uploader','viewer')),
  accepted         boolean NOT NULL DEFAULT false,
  PRIMARY KEY (organization_id, user_id)
);
CREATE INDEX organization_members_user ON organization_members (user_id);
ALTER TABLE projects ADD COLUMN organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL;
CREATE INDEX projects_organization ON projects (organization_id) WHERE organization_id IS NOT NULL;

-- Who may do what in a project: its members, and those of its organization. The higher role counts.
CREATE VIEW project_team AS
  SELECT project_id, user_id,
    (ARRAY['viewer','uploader','maintainer','owner'])[max(array_position(ARRAY['viewer','uploader','maintainer','owner'], role))] AS role
  FROM (
    SELECT project_id, user_id, role FROM project_members WHERE accepted
    UNION ALL
    SELECT p.id, m.user_id, m.role FROM projects p
      JOIN organization_members m ON m.organization_id = p.organization_id WHERE m.accepted
  ) t GROUP BY project_id, user_id;
