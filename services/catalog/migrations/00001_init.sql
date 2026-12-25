-- +goose Up
CREATE TABLE outbox (
  id            uuid PRIMARY KEY,
  subject       text NOT NULL,
  payload       jsonb NOT NULL,
  traceparent   text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  published_at  timestamptz,
  next_attempt_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX outbox_pending ON outbox (next_attempt_at, created_at) WHERE published_at IS NULL;

CREATE TABLE processed_events (
  consumer  text NOT NULL,
  event_id  uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (consumer, event_id)
);

CREATE TABLE idempotency_keys (
  user_id      uuid NOT NULL,
  route        text NOT NULL,
  key          text NOT NULL,
  request_hash bytea NOT NULL,
  resource_id  uuid NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, route, key)
);

CREATE TABLE projects (
  id           uuid PRIMARY KEY,
  slug         text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9-]{3,64}$'),
  type         text NOT NULL CHECK (type IN ('mod','plugin','modpack','resourcepack','datapack')),
  title        text NOT NULL,
  summary      text NOT NULL,
  body_md      text NOT NULL DEFAULT '',
  license      text NOT NULL,
  visibility   text NOT NULL DEFAULT 'draft'
               CHECK (visibility IN ('draft','unlisted','public','hidden')),
  icon_blob    text,
  downloads    bigint NOT NULL DEFAULT 0,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX projects_public_recent ON projects (updated_at DESC, id DESC) WHERE visibility = 'public';

CREATE TABLE project_gallery (
  project_id  uuid NOT NULL REFERENCES projects(id),
  sha512      text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, sha512)
);

CREATE TABLE project_members (
  project_id  uuid NOT NULL REFERENCES projects(id),
  user_id     uuid NOT NULL,
  role        text NOT NULL CHECK (role IN ('owner','maintainer','uploader','viewer')),
  share_bps   int  NOT NULL DEFAULT 0 CHECK (share_bps BETWEEN 0 AND 10000),
  PRIMARY KEY (project_id, user_id)
);
CREATE INDEX project_members_user ON project_members (user_id, project_id);

CREATE TABLE versions (
  id              uuid PRIMARY KEY,
  project_id      uuid NOT NULL REFERENCES projects(id),
  author_id       uuid NOT NULL,
  version_number  text NOT NULL,
  channel         text NOT NULL CHECK (channel IN ('release','beta','alpha')),
  side            text NOT NULL CHECK (side IN ('client','server','both')),
  status          text NOT NULL DEFAULT 'draft'
                  CHECK (status IN ('draft','scanning','in_review','published','rejected','withdrawn')),
  changelog_md    text NOT NULL DEFAULT '',
  published_at    timestamptz,
  UNIQUE (project_id, version_number)
);
CREATE INDEX versions_project_recent ON versions (project_id, published_at DESC, id DESC);
CREATE INDEX versions_project_id ON versions (project_id, id DESC);

CREATE TABLE version_files (
  version_id  uuid NOT NULL REFERENCES versions(id),
  sha512      text NOT NULL,
  filename    text NOT NULL,
  size_bytes  bigint NOT NULL CHECK (size_bytes > 0),
  is_primary  boolean NOT NULL DEFAULT false,
  uploader_id uuid NOT NULL,
  verdict     text NOT NULL DEFAULT 'pending' CHECK (verdict IN ('pending','clean','suspicious','malicious')),
  PRIMARY KEY (version_id, sha512)
);
CREATE INDEX version_files_hash ON version_files (sha512);
CREATE UNIQUE INDEX version_one_primary ON version_files (version_id) WHERE is_primary;

CREATE TABLE version_game_versions (
  version_id    uuid NOT NULL REFERENCES versions(id),
  game_version  text NOT NULL,
  PRIMARY KEY (game_version, version_id)
);
CREATE INDEX ON version_game_versions (version_id);
CREATE TABLE version_loaders (
  version_id  uuid NOT NULL REFERENCES versions(id),
  loader      text NOT NULL,
  PRIMARY KEY (loader, version_id)
);
CREATE INDEX ON version_loaders (version_id);
CREATE TABLE version_dependencies (
  id                 uuid PRIMARY KEY,
  version_id         uuid NOT NULL REFERENCES versions(id),
  target_project_id  uuid NOT NULL REFERENCES projects(id),
  target_version_id  uuid REFERENCES versions(id),
  kind  text NOT NULL CHECK (kind IN ('required','optional','incompatible','embedded'))
);
CREATE INDEX version_dependencies_version ON version_dependencies (version_id);

-- Staff actions. No personal data.
CREATE TABLE audit_log (
  id        uuid PRIMARY KEY DEFAULT uuidv7(),
  actor_id  uuid NOT NULL,
  action    text NOT NULL,
  target_id uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now()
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
