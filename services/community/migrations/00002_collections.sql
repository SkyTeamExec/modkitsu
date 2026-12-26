-- +goose Up
-- Projects that somebody put together, for themselves or to share.
CREATE TABLE collections (
  id           uuid PRIMARY KEY,
  owner_id     uuid NOT NULL,
  name         text NOT NULL,
  description  text NOT NULL DEFAULT '',
  -- public: on the owner's profile; unlisted: for whoever has the link; private: for the owner
  visibility   text NOT NULL CHECK (visibility IN ('public', 'unlisted', 'private')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX collections_owner ON collections (owner_id);

CREATE TABLE collection_projects (
  collection_id  uuid NOT NULL REFERENCES collections ON DELETE CASCADE,
  project_id     uuid NOT NULL,
  added_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (collection_id, project_id)
);
CREATE INDEX collection_projects_project ON collection_projects (project_id);
