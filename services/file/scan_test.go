package main

import (
	"testing"
	"time"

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
		a.Publish(t, versionPublished, publishedData{ProjectID: a.catalog.project, VersionID: version,
			Files: []publishedFile{{sum(data), "a.jar"}}})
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

// A publication that arrives after the version was rejected stays private; one
// decided later, after an appeal, does not.
func TestLatePublication(t *testing.T) {
	a := start(t)
	r := a.begin(t, a.uploader, "a.jar", "late")
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 200, "")
	version, t0 := uuid.New(), time.Now().UTC().Add(-time.Hour)
	publish := func(at, decided time.Time) {
		a.PublishAt(t, versionPublished, at, map[string]any{"project_id": a.catalog.project, "version_id": version,
			"files": []publishedFile{{sum("late"), "a.jar"}}, "decided_at": decided})
	}
	status := func() int { code, _, _ := get(t, a.public(sum("late"))); return code }
	handled := func(n string) {
		t.Helper()
		svctest.Eventually(t, n+" events", func() bool { return a.Str(t, "SELECT count(*)::text FROM processed_events") == n })
	}

	a.PublishAt(t, decisionMade, t0.Add(time.Minute), map[string]any{"version_id": version, "decision": "rejected"})
	handled("1")
	// Emitted after the rejection, for an approval made before it.
	publish(t0.Add(2*time.Minute), t0)
	handled("2")
	if status() == 200 {
		t.Fatal("a rejected version was published")
	}
	publish(t0.Add(4*time.Minute), t0.Add(3*time.Minute))
	svctest.Eventually(t, "the appeal to publish", func() bool { return status() == 200 })
	// The old rejection delivered again does not undo that.
	a.PublishAt(t, decisionMade, t0.Add(time.Minute), map[string]any{"version_id": version, "decision": "rejected"})
	handled("4")
	if status() != 200 {
		t.Fatal("a stale rejection unpublished the version")
	}
}

// A publication that overtakes the unblock it depends on is completed by it.
func TestPublicationBeforeUnblock(t *testing.T) {
	a := start(t)
	r := a.begin(t, a.uploader, "a.jar", "false positive")
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 200, "")
	sha, t0 := sum("false positive"), time.Now().UTC().Add(-time.Hour)
	status := func() int { code, _, _ := get(t, a.public(sha)); return code }
	a.PublishAt(t, scanCompleted, t0, map[string]string{"sha512": sha, "verdict": "malicious"})
	svctest.Eventually(t, "the block", func() bool { return a.Str(t, "SELECT blocked::text FROM blobs WHERE sha512 = $1", sha) == "true" })
	a.Publish(t, versionPublished, publishedData{ProjectID: a.catalog.project, VersionID: uuid.New(),
		Files: []publishedFile{{sha, "a.jar"}}})
	svctest.Eventually(t, "the publication", func() bool { return a.Str(t, "SELECT count(*)::text FROM public_refs") == "1" })
	if status() == 200 {
		t.Fatal("a blocked file is public")
	}
	a.PublishAt(t, hashUnblocked, t0.Add(time.Minute), map[string]string{"sha512": sha})
	svctest.Eventually(t, "the file", func() bool { return status() == 200 })
}
