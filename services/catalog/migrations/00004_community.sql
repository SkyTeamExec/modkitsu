-- +goose Up
-- Somebody added to a team is only invited until they accept: no rights and no
-- share. Members from before this were all accepted.
ALTER TABLE project_members ADD COLUMN accepted boolean NOT NULL DEFAULT true;
ALTER TABLE project_members ADD CONSTRAINT invited_have_no_share CHECK (accepted OR share_bps = 0);
ALTER TABLE project_members ALTER COLUMN accepted SET DEFAULT false;
-- Who downloaded what while signed in, to warn them if it turns out malicious.
CREATE TABLE version_downloads (
  version_id  uuid NOT NULL REFERENCES versions(id),
  user_id     uuid NOT NULL,
  PRIMARY KEY (version_id, user_id)
);
CREATE INDEX version_downloads_user ON version_downloads (user_id);
CREATE TABLE deleted_users (user_id uuid PRIMARY KEY);
