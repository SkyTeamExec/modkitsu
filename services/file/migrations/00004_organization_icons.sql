-- +goose Up
-- Uploads of an organization's picture have its id in project_id.
ALTER TABLE uploads DROP CONSTRAINT uploads_purpose_check,
  ADD CONSTRAINT uploads_purpose_check CHECK (purpose IN ('file','icon','gallery','organization_icon'));
