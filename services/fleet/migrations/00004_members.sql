-- +goose Up
-- A role on one server, or on a node and so on each of its servers. A row with no
-- accepted_at is an invitation.
CREATE TABLE members (
  scope       text NOT NULL CHECK (scope IN ('node', 'server')),
  scope_id    uuid NOT NULL,
  user_id     uuid NOT NULL,
  role        text NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
  granted     text[] NOT NULL DEFAULT '{}',
  revoked     text[] NOT NULL DEFAULT '{}',
  invited_by  uuid,
  created_at  timestamptz NOT NULL DEFAULT now(),
  accepted_at timestamptz,
  PRIMARY KEY (scope_id, user_id)
);
CREATE INDEX members_user ON members (user_id);

-- Removing a server or a node removes the roles on it, whichever way it goes.
-- +goose StatementBegin
CREATE FUNCTION forget_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM members WHERE scope_id = OLD.id;
  RETURN OLD;
END $$;
-- +goose StatementEnd
CREATE TRIGGER servers_members AFTER DELETE ON servers FOR EACH ROW EXECUTE FUNCTION forget_members();
CREATE TRIGGER nodes_members AFTER DELETE ON nodes FOR EACH ROW EXECUTE FUNCTION forget_members();
CREATE TRIGGER nodes_revoked AFTER UPDATE OF revoked_at ON nodes FOR EACH ROW WHEN (NEW.revoked_at IS NOT NULL)
  EXECUTE FUNCTION forget_members();
