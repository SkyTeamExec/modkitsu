-- +goose Up
-- Operator actions. No personal data.
CREATE TABLE audit_log (
  id      uuid PRIMARY KEY DEFAULT uuidv7(),
  action  text NOT NULL,
  sha512  text NOT NULL,
  reason  text NOT NULL,
  at      timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementBegin
CREATE FUNCTION audit_log_is_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'audit_log is append only';
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION audit_log_is_append_only();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION audit_log_is_append_only();
