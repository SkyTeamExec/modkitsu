package main

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// submitted makes a draft with one file and sends it to review.
func (a app) submitted(t *testing.T, m team, number, sha string, scanFirst bool) string {
	t.Helper()
	body := `{"version_number":"` + number + `","channel":"release","side":"both","game_versions":["1.21.4"],"loaders":["fabric"]}`
	id := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", body, 201, "").S("id")
	scan := func() {
		a.Publish(t, scanCompleted, map[string]any{"sha512": sha, "verdict": "clean"})
	}
	if scanFirst { // the scanner can be quicker than the upload event
		scan()
	}
	a.upload(t, m.id, id, m.owner, sha, true)
	if !scanFirst {
		scan()
	}
	a.awaitValue(t, "clean", "SELECT verdict FROM version_files WHERE version_id = $1", id)
	a.want(t, m.owner, "POST", "/v1/versions/"+id+"/submit", "", 200, "")
	return id
}

func (a app) awaitValue(t *testing.T, want, sql string, args ...any) {
	t.Helper()
	svctest.Eventually(t, sql+" = "+want, func() bool { return a.Str(t, sql, args...) == want })
}

func (a app) decision(t *testing.T, project, version, decision, verdict, sha string) {
	t.Helper()
	d := map[string]any{"project_id": project, "decision": decision, "moderator_id": uuid.New()}
	if version != "" {
		d["version_id"] = version
		d["files"] = []map[string]string{{"sha512": sha, "verdict": verdict}}
	}
	a.Publish(t, decisionMade, d)
}

func TestScanResultsAndDecisions(t *testing.T) {
	a := start(t)
	m := a.team(t, "decide")
	status := "SELECT status FROM versions WHERE id = $1"
	download := func(v string, code int) {
		t.Helper()
		a.want(t, m.owner, "GET", "/v1/versions/"+v+"/download", "", code, "")
	}

	first := a.submitted(t, m, "1.0.0", hashOf("a"), true)
	second := a.submitted(t, m, "1.1.0", hashOf("b"), false)
	a.decision(t, m.id, first, "in_review", "clean", hashOf("a"))
	a.awaitValue(t, "in_review", status, first)
	download(first, 404)
	a.decision(t, m.id, first, "approved", "clean", hashOf("a"))
	a.awaitValue(t, "published", status, first)
	download(first, 302)
	if got := a.Str(t, "SELECT count(*)::text FROM versions WHERE id = $1 AND published_at IS NOT NULL", first); got != "1" {
		t.Error("published_at is not set")
	}
	if got := a.events(t, versionPublished); !containsAll(got, first, `"verdict": "clean"`) {
		t.Errorf("published events = %s", got)
	}
	a.want(t, m.owner, "PATCH", "/v1/projects/"+m.id, `{"visibility":"public"}`, 200, "")

	// A later scan that finds the file malicious stops the download at once.
	a.Publish(t, scanCompleted, map[string]any{"sha512": hashOf("a"), "verdict": "malicious"})
	a.awaitValue(t, "malicious", "SELECT verdict FROM version_files WHERE version_id = $1", first)
	download(first, 404)
	a.decision(t, m.id, first, "rejected", "malicious", hashOf("a"))
	a.awaitValue(t, "rejected", status, first)

	// Hiding: the project and its downloads go away, and come back on restore.
	a.decision(t, m.id, second, "approved", "clean", hashOf("b"))
	a.awaitValue(t, "published", status, second)
	// Submitted before the project is hidden, approved after.
	third := a.submitted(t, m, "1.2.0", hashOf("c"), false)
	a.decision(t, m.id, "", "hidden", "", "")
	visibility := "SELECT visibility FROM projects WHERE id = $1"
	a.awaitValue(t, "hidden", visibility, m.id)
	a.want(t, nil, "GET", "/v1/versions/"+second+"/download", "", 404, "")
	before := a.Str(t, "SELECT count(*)::text FROM outbox WHERE subject = $1", versionPublished)
	a.decision(t, m.id, third, "approved", "clean", hashOf("c"))
	a.awaitValue(t, "published", status, third)
	if after := a.Str(t, "SELECT count(*)::text FROM outbox WHERE subject = $1", versionPublished); after != before {
		t.Error("a hidden project announced a version")
	}
	a.decision(t, m.id, "", "restored", "", "")
	a.awaitValue(t, "public", visibility, m.id)
	if got := a.Str(t, "SELECT string_agg(action, ',' ORDER BY id) FROM audit_log WHERE target_id = $1", m.id); got != "project.hide,project.restore" {
		t.Errorf("audit = %s", got)
	}
}

// What a moderator says about a project as a whole.
func TestProjectReview(t *testing.T) {
	a := start(t)
	m := a.team(t, "review")
	status := "SELECT status FROM versions WHERE id = $1"
	v := a.submitted(t, m, "1.0.0", hashOf("a"), true)
	late := a.submitted(t, m, "1.1.0", hashOf("b"), true)
	a.decision(t, m.id, v, "in_review", "clean", hashOf("a"))
	a.awaitValue(t, "in_review", status, v)

	// Changes are asked for: the team has its drafts back and sends one again.
	a.decision(t, m.id, "", "returned", "", "")
	a.awaitValue(t, "draft", status, v)
	a.awaitValue(t, "draft", status, late)
	a.want(t, m.owner, "POST", "/v1/versions/"+v+"/submit", "", 200, "")

	a.decision(t, m.id, v, "approved", "clean", hashOf("a"))
	a.decision(t, m.id, "", "approved", "", "")
	a.awaitValue(t, "public", "SELECT visibility FROM projects WHERE id = $1", m.id)
	a.awaitValue(t, "published", status, v)
	a.awaitValue(t, "draft", status, late)
	if r := a.want(t, nil, "GET", "/v1/projects/review", "", 200, ""); r.Body["approved"] != true {
		t.Errorf("project = %s", r.Raw)
	}
	// From now on the scan alone decides.
	a.want(t, m.owner, "POST", "/v1/versions/"+late+"/submit", "", 200, "")
	if got := a.Str(t, "SELECT string_agg(payload->'data'->>'approved', ',' ORDER BY created_at) FROM outbox WHERE subject = $1 AND payload->'data'->>'version_id' = $2", reviewRequested, late); got != "false,true" {
		t.Errorf("approved = %s", got)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

func TestUnblockedHash(t *testing.T) {
	a := start(t)
	m := a.team(t, "unblock")
	first := a.submitted(t, m, "1.0.0", hashOf("a"), false)
	a.Publish(t, scanCompleted, map[string]any{"sha512": hashOf("a"), "verdict": "malicious"})
	verdict := "SELECT verdict FROM version_files WHERE version_id = $1"
	a.awaitValue(t, "malicious", verdict, first)
	a.Publish(t, hashUnblocked, map[string]any{"sha512": hashOf("a")})
	a.awaitValue(t, "pending", verdict, first)
	a.Publish(t, scanCompleted, map[string]any{"sha512": hashOf("a"), "verdict": "clean"})
	a.awaitValue(t, "clean", verdict, first)
}

// decisionAt publishes a decision as moderation made it at a given time.
func (a app) decisionAt(t *testing.T, at time.Time, project, version, decision string, files ...map[string]string) {
	t.Helper()
	d := map[string]any{"project_id": project, "decision": decision, "moderator_id": uuid.New(), "files": files}
	if version != "" {
		d["version_id"] = version
	}
	a.PublishAt(t, decisionMade, at, d)
}

// settled waits until the decisions published before now were handled: the
// consumer takes them in order, so a marker published last is handled last.
func (a app) settled(t *testing.T) {
	t.Helper()
	marker := a.team(t, "marker-"+uuid.NewString())
	a.decision(t, marker.id, "", "hidden", "", "")
	a.awaitValue(t, "hidden", "SELECT visibility FROM projects WHERE id = $1", marker.id)
}

func TestLateDecisions(t *testing.T) {
	a := start(t)
	m := a.team(t, "late")
	status := "SELECT status FROM versions WHERE id = $1"
	t0 := time.Now().UTC().Add(-time.Hour)
	clean := map[string]string{"sha512": hashOf("a"), "verdict": "clean"}

	// Approved without a verdict for its file: not published.
	unscanned := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, m.id, unscanned, m.owner, hashOf("b"), true)
	a.want(t, m.owner, "POST", "/v1/versions/"+unscanned+"/submit", "", 200, "")
	a.decisionAt(t, t0, m.id, unscanned, "approved")
	a.settled(t)
	if got := a.Str(t, status, unscanned); got != "scanning" {
		t.Errorf("unscanned version is %s", got)
	}

	// A rejection made after the approval, but before catalog applied it, counts.
	v := a.submitted(t, m, "1.1.0", hashOf("a"), false)
	a.decisionAt(t, t0, m.id, v, "approved", clean)
	a.awaitValue(t, "published", status, v)
	a.decisionAt(t, t0.Add(time.Minute), m.id, v, "rejected", clean)
	a.awaitValue(t, "rejected", status, v)

	// And an older rejection does not undo a newer approval, even one that changed
	// nothing when it arrived.
	a.decisionAt(t, t0.Add(3*time.Minute), m.id, v, "approved", clean)
	a.awaitValue(t, "published", status, v)
	a.decisionAt(t, t0.Add(2*time.Minute), m.id, v, "rejected", clean)
	a.settled(t)
	if got := a.Str(t, status, v); got != "published" {
		t.Errorf("after a stale rejection: %s", got)
	}
}

func TestLateHideAndRestore(t *testing.T) {
	a := start(t)
	m := a.team(t, "hiding")
	t0 := time.Now().UTC().Add(-time.Hour)
	visibility := "SELECT visibility FROM projects WHERE id = $1"
	v := a.submitted(t, m, "1.0.0", hashOf("a"), false)
	a.decision(t, m.id, v, "approved", "clean", hashOf("a"))
	a.awaitValue(t, "published", "SELECT status FROM versions WHERE id = $1", v)
	a.want(t, m.owner, "PATCH", "/v1/projects/"+m.id, `{"visibility":"unlisted"}`, 200, "")

	a.decisionAt(t, t0, m.id, "", "hidden")
	a.awaitValue(t, "hidden", visibility, m.id)
	a.decisionAt(t, t0.Add(2*time.Minute), m.id, "", "restored")
	a.awaitValue(t, "unlisted", visibility, m.id)
	// Decided before the restore, delivered after it.
	a.decisionAt(t, t0.Add(time.Minute), m.id, "", "hidden")
	a.settled(t)
	if got := a.Str(t, visibility, m.id); got != "unlisted" {
		t.Errorf("a stale hide applied: %s", got)
	}
	// The restore arrives before the hide it lifts.
	a.decisionAt(t, t0.Add(4*time.Minute), m.id, "", "restored")
	a.decisionAt(t, t0.Add(3*time.Minute), m.id, "", "hidden")
	a.settled(t)
	if got := a.Str(t, visibility, m.id); got != "unlisted" {
		t.Errorf("a lifted hide applied: %s", got)
	}
}

// The Discord bot announces one version of a newly approved project, not all.
func TestPublishedSaysWithProject(t *testing.T) {
	a := start(t)
	m := a.team(t, "firstapproval")
	v := a.submitted(t, m, "1.0.0", hashOf("a"), true)
	a.Publish(t, decisionMade, map[string]any{"project_id": m.id, "version_id": v, "decision": "approved", "moderator_id": uuid.New(),
		"files": []map[string]string{{"sha512": hashOf("a"), "verdict": "clean"}}, "with_project": true})
	a.awaitValue(t, "published", "SELECT status FROM versions WHERE id = $1", v)
	if got := a.events(t, versionPublished); !containsAll(got, v, `"with_project": true`) {
		t.Errorf("published events = %s", got)
	}
}
