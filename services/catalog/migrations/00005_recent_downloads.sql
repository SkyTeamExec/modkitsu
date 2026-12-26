-- +goose Up
-- Downloads by closed day, for what is popular this week. Older days are dropped.
CREATE TABLE recent_downloads (
  project_id  uuid NOT NULL REFERENCES projects(id),
  day         date NOT NULL,
  downloads   bigint NOT NULL,
  PRIMARY KEY (day, project_id)
);
