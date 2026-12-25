-- +goose Up
-- What an action changed, where the target alone does not say.
ALTER TABLE audit_log ADD COLUMN detail jsonb;
