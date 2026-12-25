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
	a.Exec(t, "INSERT INTO uploads (id, user_id, project_id, purpose, filename, size_bytes) VALUES ($1, $2, $1, 'icon', 'a', 1)", uuid.New(), user)
	a.Exec(t, "INSERT INTO idempotency_keys (user_id, route, key, request_hash, resource_id) VALUES ($1, 'r', 'k', 'h', $1)", user)
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": user})
	svctest.Eventually(t, "erasure", func() bool {
		return a.Str(t, `SELECT ((SELECT count(*) FROM uploads WHERE user_id = $1)
			+ (SELECT count(*) FROM idempotency_keys WHERE user_id = $1))::text`, user) == "0"
	})
	if got := a.Str(t, "SELECT count(*)::text FROM uploads"); got != "1" {
		t.Fatalf("the upload record is gone: %s", got)
	}
}
