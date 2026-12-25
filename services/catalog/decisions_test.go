package main

import (
	"strings"
	"testing"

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
