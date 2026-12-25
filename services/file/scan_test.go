package main

import (
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// Malicious and rejected files leave the public bucket.
func TestTakedown(t *testing.T) {
	a := start(t)
	upload := func(data string) {
		r := a.begin(t, a.uploader, "a.jar", data)
		a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 200, "")
	}
	status := func(data string) int { code, _, _ := get(t, a.public(sum(data))); return code }
	publish := func(version uuid.UUID, data string) {
		a.Publish(t, versionPublished, publishedData{a.catalog.project, version, []publishedFile{{sum(data), "a.jar"}}})
		svctest.Eventually(t, data+" to be public", func() bool { return status(data) == 200 })
	}
	upload("evil")
	upload("unwanted")
	version := uuid.New()
	publish(uuid.New(), "evil")
	publish(version, "unwanted")

	a.Publish(t, scanCompleted, map[string]string{"sha512": sum("evil"), "verdict": "malicious"})
	svctest.Eventually(t, "evil to be gone", func() bool { return status("evil") != 200 })
	r := a.begin(t, a.uploader, "a.jar", "evil")
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 422, "blocked_file")

	a.Publish(t, hashUnblocked, map[string]string{"sha512": sum("evil")})
	svctest.Eventually(t, "evil to be unblocked", func() bool {
		return a.Str(t, "SELECT blocked::text FROM blobs WHERE sha512 = $1", sum("evil")) == "false"
	})
	upload("evil")

	a.Publish(t, decisionMade, map[string]any{"version_id": version, "decision": "rejected"})
	svctest.Eventually(t, "rejected to be gone", func() bool { return status("unwanted") != 200 })
}
