package main

import (
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestDeletedAccountIsErased(t *testing.T) {
	a := start(t)
	user := uuid.New()
	a.Exec(t, `INSERT INTO review_items (id, kind, project_id, submitted_by, status) VALUES ($1, 'report', $1, $2, 'closed')`, uuid.New(), user)
	a.Exec(t, `INSERT INTO reports (id, reporter_id, project_id, reason, item_id)
		SELECT uuidv7(), $1, project_id, 'why', id FROM review_items`, user)
	a.Exec(t, `INSERT INTO decisions (item_id, project_id, decision, reason) SELECT id, project_id, 'rejected', 'r' FROM review_items`)
	a.Exec(t, `INSERT INTO appeals (id, decision_id, user_id, reason) SELECT uuidv7(), id, $1, 'please' FROM decisions`, user)
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": user})
	svctest.Eventually(t, "erasure", func() bool {
		return a.Str(t, `SELECT ((SELECT count(*) FROM review_items WHERE submitted_by = $1)
			+ (SELECT count(*) FROM reports WHERE reporter_id = $1) + (SELECT count(*) FROM appeals WHERE user_id = $1))::text`, user) == "0"
	})
	if got := a.Str(t, "SELECT (SELECT count(*) FROM reports)::text || (SELECT count(*) FROM appeals)::text"); got != "11" {
		t.Fatalf("moderation records are gone: %s", got)
	}
	// A review request that arrives late does not bring the account back.
	version := uuid.New()
	a.Publish(t, reviewRequested, map[string]any{"project_id": uuid.New(), "version_id": version, "submitted_by": user,
		"files": []any{map[string]any{"sha512": "ab", "filename": "a.jar", "size_bytes": 1}}})
	svctest.Eventually(t, "the item", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM review_items WHERE version_id = $1", version) == "1"
	})
	if got := a.Str(t, "SELECT coalesce(submitted_by::text, 'nobody') FROM review_items WHERE version_id = $1", version); got != "nobody" {
		t.Fatalf("submitted_by = %s", got)
	}
}
