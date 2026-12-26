package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestCopyFromModrinth(t *testing.T) {
	a := start(t)
	me := newUser()
	const list = "/v1/me/modrinth/projects"
	copyOf := func(slug string, u who) string { return list + "/" + slug + "~" + u.ID.String() + "/copy" }

	a.want(t, nil, "GET", list, "", 401, "")
	token := *me
	token.Token, token.Scopes = true, []string{auth.ScopeProjectWrite, auth.ScopeProjectRead}
	a.want(t, &token, "GET", list, "", 403, "")
	a.want(t, &svctest.Caller{ID: svctest.NoEmail, Role: auth.RoleUser}, "GET", list, "", 409, "modrinth_not_linked")
	a.want(t, &svctest.Caller{ID: svctest.NoEmail, Role: auth.RoleUser}, "POST", copyOf("Caves", me), `{"slug":"caves"}`, 409, "modrinth_not_linked")

	// Neither the shader nor the mod they only help with.
	var got struct{ Items []modrinthItem }
	if err := json.Unmarshal([]byte(a.want(t, me, "GET", list, "", 200, "").Raw), &got); err != nil || len(got.Items) != 2 ||
		got.Items[0].Type != "mod" || got.Items[0].Slug != "caves-"+me.ID.String() || got.Items[0].Copy != "" || got.Items[1].Type != "datapack" {
		t.Fatalf("list = %+v %v", got, err)
	}

	a.want(t, me, "POST", copyOf("Caves", me), `{"slug":"No"}`, 422, "invalid_slug")
	a.want(t, me, "POST", copyOf("helped", me), `{"slug":"helped"}`, 404, "")
	a.want(t, me, "POST", copyOf("glow", me), `{"slug":"glow"}`, 422, "invalid_type")
	a.want(t, me, "POST", copyOf("Caves", newUser()), `{"slug":"stolen"}`, 404, "")

	r := a.want(t, me, "POST", copyOf("Caves", me), `{"slug":"caves"}`, 201, "")
	var made struct {
		Project  project
		Versions int
		LeftOut  int      `json:"left_out"`
		Unknown  []string `json:"unknown_game_versions"`
	}
	if err := json.Unmarshal([]byte(r.Raw), &made); err != nil {
		t.Fatal(err)
	}
	p := made.Project
	if p.Visibility != "draft" || p.Downloads != 0 || p.License != "MIT" || !slices.Equal(p.Categories, []string{"world-generation"}) ||
		made.Versions != 3 || made.LeftOut != 1 || !slices.Equal(made.Unknown, []string{"99.9"}) {
		t.Fatalf("copy = %s", r.Raw)
	}
	var versions struct{ Items []version }
	if err := json.Unmarshal([]byte(a.want(t, me, "GET", "/v1/projects/"+p.ID.String()+"/versions", "", 200, "").Raw), &versions); err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, v := range versions.Items {
		numbers = append(numbers, v.Number)
		if v.Status != "draft" || v.Side != "client" || len(v.Files) != 0 {
			t.Errorf("version = %+v", v)
		}
	}
	if !slices.Equal(numbers, []string{"2.0.0", "2.0.0-quilt", "v1-first-"}) {
		t.Errorf("numbers = %q", numbers)
	}
	// Three jars, an icon and a picture; no signature.
	events := a.events(t, fetchRequested)
	if strings.Count(events, `"purpose"`) != 5 || strings.Contains(events, ".asc") || !strings.Contains(events, "/data/icon.png") {
		t.Errorf("events = %s", events)
	}

	a.want(t, me, "POST", copyOf("Caves", me), `{"slug":"caves-again"}`, 409, "already_copied")
	a.want(t, me, "POST", copyOf("pack", me), `{"slug":"caves"}`, 409, "slug_taken")
	if raw := a.want(t, me, "GET", list, "", 200, "").Raw; !strings.Contains(raw, `"copied_to":"caves"`) {
		t.Errorf("list = %s", raw)
	}

	// A dependency on something that was copied too is kept, and one on anything else is not.
	id := a.want(t, me, "POST", copyOf("pack", me), `{"slug":"pack"}`, 201, "").Body["project"].(map[string]any)["id"].(string)
	if err := json.Unmarshal([]byte(a.want(t, me, "GET", "/v1/projects/"+id+"/versions", "", 200, "").Raw), &versions); err != nil {
		t.Fatal(err)
	}
	if v := versions.Items[0]; len(v.Dependencies) != 1 || v.Dependencies[0].ProjectID != p.ID || v.Dependencies[0].Kind != "required" ||
		v.Side != "server" || !slices.Equal(v.Loaders, []string{"vanilla"}) {
		t.Errorf("version = %+v", v)
	}
	a.want(t, me, "GET", "/v1/projects/pack", "", 200, "")
}

// Whoever is new here still needs no review for what Modrinth serves, and for nothing else.
func TestCopiesSkipTheReview(t *testing.T) {
	a := start(t)
	me := newUser()
	id := a.want(t, me, "POST", "/v1/me/modrinth/projects/Caves~"+me.ID.String()+"/copy", `{"slug":"caves"}`, 201, "").Body["project"].(map[string]any)["id"].(string)
	submit := func(version string, reviewed bool) {
		t.Helper()
		a.want(t, me, "POST", "/v1/versions/"+version+"/submit", "", 200, "")
		if got := a.Str(t, "SELECT payload->'data'->>'new_creator' FROM outbox WHERE subject = $1 AND payload->'data'->>'version_id' = $2",
			reviewRequested, version); got != strconv.FormatBool(reviewed) {
			t.Errorf("reviewed = %s, want %v", got, reviewed)
		}
	}
	version := func(number string) (id, sha string) {
		id = a.Str(t, "SELECT id::text FROM versions WHERE version_number = $1", number)
		return id, a.Str(t, "SELECT payload->'data'->>'sha512' FROM outbox WHERE subject = $1 AND payload->'data'->>'version_id' = $2", fetchRequested, id)
	}
	same, sha := version("2.0.0")
	a.upload(t, id, same, me, sha, true)
	submit(same, false)
	// A file of their own next to the copied one.
	more, sha := version("2.0.0-quilt")
	a.upload(t, id, more, me, sha, true)
	a.upload(t, id, more, me, hashOf("a"), false)
	submit(more, true)
	// Copies do not make somebody established either.
	a.Exec(t, "UPDATE versions SET status = 'published', published_at = now()")
	own := a.want(t, me, "POST", "/v1/projects/"+id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, id, own, me, hashOf("b"), true)
	submit(own, true)
}

func TestConvertFromModrinth(t *testing.T) {
	var many []modrinthVersion
	for i := range maxCopied + 10 {
		many = append(many, modrinthVersion{Number: strings.Repeat("9", 80), Channel: "beta", GameVersions: []string{"1.21"}, Loaders: []string{"purpur", "paper"},
			Changelog: strings.Repeat("é", maxMarkdown), Published: time.Unix(int64(i), 0), Files: []modrinthFile{{Filename: strconv.Itoa(i) + ".jar"}}})
	}
	out, unknown := convert(modrinthProject{ClientSide: "optional", ServerSide: "required"}, many, map[string]bool{"1.21": true}, map[string]bool{"paper": true})
	if len(out) != maxCopied || unknown == nil || out[maxCopied-1].files[0].Filename != strconv.Itoa(maxCopied+9)+".jar" {
		t.Fatalf("%d versions, unknown %v", len(out), unknown)
	}
	seen := map[string]bool{}
	for _, c := range out {
		if seen[c.in.Number] || c.in.check() != nil || !slices.Equal(c.in.Loaders, []string{"paper"}) || c.in.Side != "both" {
			t.Errorf("version = %.100v", c.in)
		}
		seen[c.in.Number] = true
	}

	f := modrinthProject{Title: strings.Repeat("t", 300), Description: strings.Repeat("s", 400), Body: "a\x00b"}
	f.License.ID = "MIT OR Apache-2.0"
	if got := f.fields(); got.check() != nil || got.License != "LicenseRef-MIT-OR-Apache-2.0" || got.Body != "ab" {
		t.Errorf("fields = %.300v", got)
	}
	for kind, p := range map[string]modrinthProject{
		"plugin": {Type: "mod", Loaders: []string{"paper", "velocity"}}, "datapack": {Type: "mod", Loaders: []string{"datapack"}},
		"mod": {Type: "mod", Loaders: []string{"paper", "fabric"}}, "resourcepack": {Type: "resourcepack", Loaders: []string{"minecraft"}},
		"modpack": {Type: "modpack"}, "": {Type: "shader"},
	} {
		if got := p.kind(); got != kind {
			t.Errorf("%v = %q", p, got)
		}
	}
}
