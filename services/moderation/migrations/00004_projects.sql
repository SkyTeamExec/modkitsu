-- +goose Up
-- A project is reviewed once, with a version to test. Its scanned versions wait for that
-- ('waiting'); later ones are published by their scan, or opened when it is not conclusive.
ALTER TABLE review_items DROP CONSTRAINT review_items_kind_check;
ALTER TABLE review_items ADD CONSTRAINT review_items_kind_check CHECK (kind IN ('project','version','report'));
ALTER TABLE review_items DROP CONSTRAINT review_items_status_check;
ALTER TABLE review_items ADD CONSTRAINT review_items_status_check CHECK (status IN ('scanning','waiting','open','closed'));
ALTER TABLE decisions DROP CONSTRAINT decisions_decision_check;
ALTER TABLE decisions ADD CONSTRAINT decisions_decision_check
  CHECK (decision IN ('approved','rejected','returned','hidden','restored','dismissed'));
ALTER TABLE review_items RENAME COLUMN new_creator TO new_project;
CREATE UNIQUE INDEX review_items_one_project ON review_items (project_id) WHERE kind = 'project';

-- What waits for a person now. A project with an approved version has passed.
UPDATE review_items i SET new_project = false WHERE new_project
  AND EXISTS (SELECT 1 FROM decisions d WHERE d.project_id = i.project_id AND d.decision = 'approved');
UPDATE review_items SET status = 'waiting' WHERE kind = 'version' AND status = 'open' AND new_project AND outcome IS NULL;
INSERT INTO review_items (kind, project_id, version_id, submitted_by, status, created_at)
  SELECT DISTINCT ON (project_id) 'project', project_id, version_id, submitted_by, 'open', created_at
  FROM review_items WHERE status = 'waiting' ORDER BY project_id, id DESC;
