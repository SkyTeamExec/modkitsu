package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestFollowersAreCounted(t *testing.T) {
	a := start(t)
	public, unlisted := projectWith("public"), projectWith("unlisted")
	for _, c := range []who{newUser(), newUser()} {
		a.want(t, c, "PUT", "/v1/projects/"+public+"/follow", "", 204, "")
	}
	count := func() map[string]float64 {
		t.Helper()
		out := map[string]float64{}
		for _, i := range a.want(t, nil, "GET", "/v1/followers?project="+public+"&project="+unlisted+"&project="+public, "", 200, "").Body["items"].([]any) {
			m := i.(map[string]any)
			out[m["project_id"].(string)] = m["followers"].(float64)
		}
		return out
	}
	if got := count(); len(got) != 2 || got[public] != 2 || got[unlisted] != 0 {
		t.Fatalf("followers: %v", got)
	}
	for _, query := range []string{"", "?project=x", "?project=" + public + strings.Repeat("&project="+public, 100)} {
		a.want(t, nil, "GET", "/v1/followers"+query, "", 422, "invalid_project")
	}
	a.Publish(t, projectDeleted, map[string]any{"project_id": public})
	svctest.Eventually(t, "a deleted project is forgotten", func() bool { return count()[public] == 0 })
}

func TestCollections(t *testing.T) {
	a := start(t)
	me, other := newUser(), newUser()
	moderator := svctest.NewCaller(auth.RoleModerator)
	public, unlisted := projectWith("public"), projectWith("unlisted")
	const all = "/v1/collections"

	a.want(t, nil, "POST", all, `{"name":"x"}`, 401, "")
	for body, code := range map[string]string{
		`{}`:              "invalid_name",
		`{"name":"  "}`:   "invalid_name",
		`{"name":"a\nb"}`: "invalid_name",
		`{"name":"` + strings.Repeat("a", 65) + `"}`:                    "invalid_name",
		`{"name":"a","description":"` + strings.Repeat("a", 301) + `"}`: "invalid_description",
		`{"name":"a","visibility":"secret"}`:                            "invalid_visibility",
	} {
		a.want(t, me, "POST", all, body, 422, code)
	}
	made := a.want(t, me, "POST", all, `{"name":" Cosy ","description":"For winter"}`, 201, "")
	if made.S("name") != "Cosy" || made.S("visibility") != "private" || made.S("owner_id") != me.ID.String() {
		t.Fatalf("made: %s", made.Raw)
	}
	one := all + "/" + made.S("id")

	// Private: nobody else learns of it, whatever they try.
	for _, c := range []who{nil, other, &moderator} {
		a.want(t, c, "GET", one, "", 404, "")
	}
	for _, c := range []who{other, &moderator} {
		a.want(t, c, "PATCH", one, `{"name":"mine"}`, 404, "")
		a.want(t, c, "PUT", one+"/projects/"+public, "", 404, "")
		a.want(t, c, "DELETE", one, "", 404, "")
	}

	a.want(t, me, "PUT", one+"/projects/"+public, "", 204, "")
	a.want(t, me, "PUT", one+"/projects/"+public, "", 204, "")
	a.want(t, me, "PUT", one+"/projects/"+unlisted, "", 204, "")
	for _, not := range []string{projectWith("draft"), projectWith("hidden"), uuid.NewString(), "x"} {
		a.want(t, me, "PUT", one+"/projects/"+not, "", 404, "")
	}
	r := a.want(t, me, "GET", one, "", 200, "")
	if ids := r.Body["project_ids"].([]any); len(ids) != 2 || ids[0] != unlisted || r.Body["projects"] != 2.0 {
		t.Fatalf("inside: %s", r.Raw)
	}
	list := func(c who, query string) string {
		t.Helper()
		return a.want(t, c, "GET", all+"?owner="+me.ID.String()+query, "", 200, "").Raw
	}
	if got := list(me, "&project="+public); !strings.Contains(got, `"has_project":true`) {
		t.Fatalf("mine: %s", got)
	}
	if got := list(me, "&project="+uuid.NewString()); !strings.Contains(got, `"has_project":false`) {
		t.Fatalf("mine: %s", got)
	}
	if got := list(me, ""); strings.Contains(got, "has_project") {
		t.Fatalf("mine: %s", got)
	}
	a.want(t, nil, "GET", all, "", 422, "invalid_owner")

	// Unlisted: for whoever has the link, but in no list. Public: in both.
	for visibility, shown := range map[string]bool{"unlisted": false, "public": true} {
		a.want(t, me, "PATCH", one, `{"visibility":"`+visibility+`"}`, 200, "")
		a.want(t, nil, "GET", one, "", 200, "")
		for _, c := range []who{nil, other, &moderator} {
			if got := strings.Contains(list(c, ""), made.S("id")); got != shown {
				t.Fatalf("%s listed: %v", visibility, got)
			}
		}
		a.want(t, other, "PATCH", one, `{"name":"mine"}`, 403, "")
		a.want(t, &moderator, "PATCH", one, `{"name":"mine"}`, 403, "")
		a.want(t, other, "PUT", one+"/projects/"+public, "", 403, "")
		a.want(t, other, "DELETE", one+"/projects/"+public, "", 403, "")
		a.want(t, other, "DELETE", one, "", 403, "")
	}
	if r := a.want(t, me, "GET", one, "", 200, ""); r.S("name") != "Cosy" || r.S("description") != "For winter" {
		t.Fatalf("a change of one field changed others: %s", r.Raw)
	}
	a.want(t, me, "DELETE", one+"/projects/"+public, "", 204, "")
	a.want(t, me, "DELETE", one+"/projects/"+public, "", 204, "")
	a.Publish(t, projectDeleted, map[string]any{"project_id": unlisted})
	svctest.Eventually(t, "a deleted project leaves", func() bool {
		return a.want(t, me, "GET", one, "", 200, "").Body["projects"] == 0.0
	})

	// A moderator removes what others can see, on record.
	a.want(t, &moderator, "DELETE", one, "", 204, "")
	a.want(t, me, "GET", one, "", 404, "")
	if got := a.Str(t, "SELECT string_agg(actor_id::text || ' ' || action || ' ' || target_id, ',') FROM audit_log"); got != moderator.ID.String()+" collection.remove "+made.S("id") {
		t.Fatalf("audit: %s", got)
	}
}

func TestCollectionsHaveLimits(t *testing.T) {
	a := start(t)
	me := newUser()
	first := a.want(t, me, "POST", "/v1/collections", `{"name":"first"}`, 201, "").S("id")
	a.Str(t, `WITH more AS (INSERT INTO collections (id, owner_id, name, visibility)
		SELECT gen_random_uuid(), $1, 'n', 'private' FROM generate_series(2, $2) RETURNING 1) SELECT count(*)::text FROM more`, me.ID, maxCollections)
	a.want(t, me, "POST", "/v1/collections", `{"name":"one more"}`, 409, "too_many_collections")

	a.Str(t, `WITH more AS (INSERT INTO collection_projects (collection_id, project_id)
		SELECT $1, gen_random_uuid() FROM generate_series(1, $2) RETURNING 1) SELECT count(*)::text FROM more`, first, maxInside)
	a.want(t, me, "PUT", fmt.Sprintf("/v1/collections/%s/projects/%s", first, projectWith("public")), "", 409, "collection_full")

	a.Publish(t, event.UserDeleted, map[string]any{"user_id": me.ID})
	svctest.Eventually(t, "erasure", func() bool {
		return a.Str(t, "SELECT ((SELECT count(*) FROM collections) + (SELECT count(*) FROM collection_projects))::text") == "0"
	})
	a.want(t, me, "POST", "/v1/collections", `{"name":"late"}`, 404, "")
}
