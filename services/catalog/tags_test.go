package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

const (
	plainIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><path d="M0 0h8v8z"/></svg>`
	cleaned   = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" fill="currentColor"><path d="M0 0h8v8z"></path></svg>`
)

func TestCleanIcon(t *testing.T) {
	box := func(inner string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8">` + inner + `</svg>`
	}
	for name, source := range map[string]string{
		"plain":              plainIcon,
		"script":             box(`<script>alert(1)</script><path d="M0 0h8v8z"/>`),
		"handler":            `<svg onload="alert(1)" viewBox="0 0 8 8"><path onclick="alert(1)" d="M0 0h8v8z"/></svg>`,
		"style":              box(`<style>*{background:url(//x)}</style><path style="fill:url(//x)" class="a" id="b" d="M0 0h8v8z"/>`),
		"foreign":            box(`<foreignObject><body xmlns="http://www.w3.org/1999/xhtml"><img src="x" onerror="alert(1)"/></body></foreignObject><path d="M0 0h8v8z"/>`),
		"link":               box(`<a href="javascript:alert(1)"><path d="M1 1"/></a><use href="//x#a"/><image href="//x"/><path fill="URL(#x)" d="M0 0h8v8z"/>`),
		"namespaced":         box(`<path xlink:href="//x" d="M0 0h8v8z"/>`),
		"comment":            `<?xml version="1.0"?><!-- a -->` + plainIcon,
		"size, no viewBox":   `<svg width="8px" height="8"><path d="M0 0h8v8z"/></svg>`,
		"text between":       box(`&lt;b&gt;<path d="M0 0h8v8z"/>x`),
		"value breaking out": box(`<path fill="&quot;&gt;&lt;script&gt;" d="M0 0h8v8z"/>`),
	} {
		if got, ok := cleanIcon(source); !ok || got != cleaned {
			t.Errorf("%s = %v %s", name, ok, got)
		}
	}
	if got, ok := cleanIcon(`<svg viewBox="0 0 8 8" fill="none" stroke="#f00"><g transform="rotate(4 2 2)"><circle cx="4" cy="4" r="1.5"/></g></svg>`); !ok ||
		got != `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" fill="none" stroke="#f00"><g transform="rotate(4 2 2)"><circle cx="4" cy="4" r="1.5"></circle></g></svg>` {
		t.Errorf("kept = %v %s", ok, got)
	}
	for name, source := range map[string]string{
		"empty": "", "text": "hello", "html": `<div viewBox="0 0 8 8"><path d="M0 0"/></div>`, "no size": `<svg><path d="M0 0"/></svg>`,
		"nothing drawn": box(`<script>1</script>`), "unclosed": `<svg viewBox="0 0 8 8"><path d="M0 0"/>`,
		"two": plainIcon + plainIcon, "too long": box(strings.Repeat(`<path d="M0 0"/>`, 4000)),
		"entity": `<!DOCTYPE svg [<!ENTITY a "b">]><svg viewBox="0 0 8 8"><path d="&a;"/></svg>`,
	} {
		if got, ok := cleanIcon(source); ok {
			t.Errorf("%s was accepted: %s", name, got)
		}
	}
}

// find returns one entry of the public lists, or nil.
func (a app) find(t *testing.T, kind, id string) map[string]any {
	t.Helper()
	items, _ := a.want(t, nil, "GET", "/v1/tags", "", 200, "").Body["items"].([]any)
	for _, i := range items {
		if tag := i.(map[string]any); tag["kind"] == kind && tag["id"] == id {
			return tag
		}
	}
	return nil
}

func TestTagsAreManagedByAdministrators(t *testing.T) {
	a := start(t)
	admin, moderator := svctest.NewCaller(auth.RoleAdmin), svctest.NewCaller(auth.RoleModerator)
	loader := `{"kind":"loader","id":"tide","name":"Tide","types":["mod"],"heading":"Old","position":9,"icon":` + quote(plainIcon) + `}`
	for _, c := range []struct {
		who    who
		status int
	}{{nil, 401}, {newUser(), 403}, {&moderator, 403}} {
		a.want(t, c.who, "POST", "/v1/tags", loader, c.status, "")
		a.want(t, c.who, "PATCH", "/v1/tags/loader/fabric", `{"name":"x"}`, c.status, "")
		a.want(t, c.who, "DELETE", "/v1/tags/loader/fabric", "", c.status, "")
	}
	if fabric := a.find(t, "loader", "fabric"); fabric == nil || !strings.HasPrefix(fabric["icon"].(string), "<svg") {
		t.Fatalf("fabric = %v", fabric)
	}
	// Every first icon would pass the check it did not go through, and only versions lack one.
	items, _ := a.want(t, nil, "GET", "/v1/tags", "", 200, "").Body["items"].([]any)
	for _, i := range items {
		if tag := i.(map[string]any); tag["kind"] != "game_version" {
			if _, ok := cleanIcon(tag["icon"].(string)); !ok {
				t.Errorf("the icon of %s is not clean", tag["id"])
			}
		}
	}

	for id, types := range map[string]string{"building": "[mod plugin datapack resourcepack]", "shadows": "[shader]", "quests": "[modpack]"} {
		if c := a.find(t, "category", id); c == nil || fmt.Sprint(c["types"]) != types {
			t.Errorf("%s = %v, want it for %s", id, c, types)
		}
	}
	a.want(t, newUser(), "POST", "/v1/projects", strings.Replace(projectBody("glow"), `"mod"`, `"shader"`, 1), 201, "")

	a.want(t, &admin, "POST", "/v1/tags", loader, 201, "")
	a.want(t, &admin, "POST", "/v1/tags", loader, 409, "tag_exists")
	if tide := a.find(t, "loader", "tide"); tide == nil || tide["icon"] != cleaned || tide["name"] != "Tide" || tide["heading"] != "Old" {
		t.Fatalf("tide = %v", tide)
	}
	for body, code := range map[string]string{
		`{"kind":"colour","id":"red","name":"Red"}`:                                          "invalid_kind",
		`{"kind":"loader","id":"Not OK","name":"x"}`:                                         "invalid_id",
		`{"kind":"loader","id":"ok","name":""}`:                                              "invalid_name",
		`{"kind":"loader","id":"ok","name":"x","types":["song"]}`:                            "invalid_types",
		`{"kind":"loader","id":"ok","name":"x","heading":"` + strings.Repeat("h", 31) + `"}`: "invalid_heading",
		`{"kind":"loader","id":"ok","name":"x","position":-1}`:                               "invalid_position",
		`{"kind":"loader","id":"ok","name":"x","icon":"<svg><script>1</script></svg>"}`:      "invalid_icon",
	} {
		a.want(t, &admin, "POST", "/v1/tags", body, 422, code)
	}
	a.want(t, &admin, "PATCH", "/v1/tags/loader/none", `{"name":"x"}`, 404, "")
	a.want(t, &admin, "PATCH", "/v1/tags/loader/tide", `{"id":"fabric"}`, 409, "tag_exists")
	a.want(t, &admin, "DELETE", "/v1/tags/loader/none", "", 404, "")
	if n := a.Str(t, "SELECT count(*)::text FROM audit_log WHERE actor_id = $1", admin.ID); n != "1" {
		t.Errorf("%s audit entries, want 1", n)
	}
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

// A version can only name what is on the lists, and follows a changed id.
func TestVersionsUseTheLists(t *testing.T) {
	a := start(t)
	admin := svctest.NewCaller(auth.RoleAdmin)
	m := a.team(t, "listed")
	versions := "/v1/projects/" + m.id + "/versions"
	body := func(number, game, loader string) string {
		return `{"version_number":"` + number + `","channel":"release","side":"both","game_versions":["` + game + `"],"loaders":["` + loader + `"]}`
	}
	a.want(t, m.owner, "POST", versions, body("1", "9.9", "fabric"), 422, "invalid_game_versions")
	a.want(t, m.owner, "POST", versions, body("1", "1.21.4", "tide"), 422, "invalid_loaders")
	a.want(t, &admin, "POST", "/v1/tags", `{"kind":"game_version","id":"9.9","name":"9.9"}`, 201, "")
	a.want(t, &admin, "POST", "/v1/tags", `{"kind":"loader","id":"tide","name":"Tide"}`, 201, "")
	id := a.want(t, m.owner, "POST", versions, body("1", "9.9", "tide"), 201, "").S("id")

	used := func() string {
		return a.Str(t, `SELECT (SELECT string_agg(loader, ',') FROM version_loaders WHERE version_id = $1) || ' ' ||
			(SELECT string_agg(game_version, ',') FROM version_game_versions WHERE version_id = $1)`, id)
	}
	a.want(t, &admin, "PATCH", "/v1/tags/loader/tide", `{"id":"tide-2","name":"Tide 2"}`, 200, "")
	a.want(t, &admin, "PATCH", "/v1/tags/game_version/9.9", `{"id":"9.9.1"}`, 200, "")
	if got := used(); got != "tide-2 9.9.1" {
		t.Errorf("after the change = %s", got)
	}
	if !strings.Contains(a.events(t, projectChanged), m.id) {
		t.Error("search was not told")
	}
	a.want(t, &admin, "DELETE", "/v1/tags/loader/tide-2", "", 204, "")
	if got := used(); got != "tide-2 9.9.1" {
		t.Errorf("a version lost its loader: %s", got)
	}
	a.want(t, m.owner, "POST", versions, body("2", "9.9.1", "tide-2"), 422, "invalid_loaders")
}

func TestCategoriesAndDisclosures(t *testing.T) {
	a := start(t)
	admin := svctest.NewCaller(auth.RoleAdmin)
	m := a.team(t, "tagged")
	path := "/v1/projects/" + m.id
	a.want(t, m.uploader, "PATCH", path, `{"categories":["magic"]}`, 403, "")
	for body, code := range map[string]string{
		`{"categories":["nonsense"]}`:                             "invalid_categories",
		`{"categories":["fonts"]}`:                                "invalid_categories", // for resource packs
		`{"categories":["magic"],"featured_categories":["mobs"]}`: "invalid_featured",
		`{"categories":["magic","mobs","food","social"],"featured_categories":["magic","mobs","food","social"]}`: "invalid_featured",
		`{"disclosures":[{"id":"nonsense","note":""}]}`:                                                          "invalid_disclosures",
		`{"disclosures":[{"id":"archived","note":""},{"id":"archived","note":""}]}`:                              "invalid_disclosures",
		`{"disclosures":[{"id":"archived","note":"` + strings.Repeat("x", 501) + `"}]}`:                          "invalid_disclosures",
	} {
		a.want(t, m.maintainer, "PATCH", path, body, 422, code)
	}
	tags := func(r svctest.Response) string {
		b, _ := json.Marshal([]any{r.Body["categories"], r.Body["featured_categories"], r.Body["disclosures"]})
		return string(b)
	}
	if got := tags(a.want(t, m.owner, "GET", path, "", 200, "")); got != `[[],[],[]]` {
		t.Errorf("new project = %s", got)
	}
	a.want(t, m.maintainer, "PATCH", path, `{"categories":["mobs","food","magic"],"featured_categories":["mobs"],"disclosures":[{"id":"ai-content","note":"The icon."}]}`, 200, "")
	want := `[["mobs","food","magic"],["mobs"],[{"id":"ai-content","note":"The icon."}]]`
	if got := tags(a.want(t, m.owner, "GET", path, "", 200, "")); got != want {
		t.Errorf("tagged = %s, want %s", got, want)
	}
	// What is not named stays, and a category that goes is not featured any more.
	a.want(t, m.maintainer, "PATCH", path, `{"title":"Other"}`, 200, "")
	if got := tags(a.want(t, m.maintainer, "PATCH", path, `{"categories":["food","magic"]}`, 200, "")); got != `[["food","magic"],[],[{"id":"ai-content","note":"The icon."}]]` {
		t.Errorf("changed = %s", got)
	}
	// Administrators change and delete them under the project.
	a.want(t, &admin, "PATCH", "/v1/tags/category/food", `{"id":"meals","name":"Meals"}`, 200, "")
	a.want(t, &admin, "DELETE", "/v1/tags/category/magic", "", 204, "")
	a.want(t, &admin, "DELETE", "/v1/tags/disclosure/ai-content", "", 204, "")
	if got := tags(a.want(t, m.owner, "GET", path, "", 200, "")); got != `[["meals"],[],[]]` {
		t.Errorf("after the administrator = %s", got)
	}
}

// depends_on lists what has a published version built on a project.
func TestDependents(t *testing.T) {
	a := start(t)
	lib := a.team(t, "library")
	version := func(m team, kind string) string {
		body := strings.TrimSuffix(versionBody, "}") + `,"dependencies":[{"project_id":"` + lib.id + `","kind":"` + kind + `"}]}`
		return a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", body, 201, "").S("id")
	}
	a.Exec(t, "UPDATE projects SET visibility = 'unlisted' WHERE id = $1", lib.id)
	user, rival, draft := a.team(t, "builds-on-it"), a.team(t, "breaks-with-it"), a.team(t, "not-out-yet")
	for _, id := range []string{version(user, "required"), version(rival, "incompatible")} {
		a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = $1", id)
	}
	version(draft, "required")
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE id = ANY($1)", []string{user.id, rival.id, draft.id})
	list := a.want(t, nil, "GET", "/v1/projects?depends_on="+lib.id, "", 200, "").Raw
	if !strings.Contains(list, user.id) || strings.Contains(list, rival.id) || strings.Contains(list, draft.id) {
		t.Errorf("dependents = %s", list)
	}
	if n := len(a.want(t, nil, "GET", "/v1/projects?depends_on="+uuid.NewString(), "", 200, "").Body["items"].([]any)); n != 0 {
		t.Errorf("%d dependents of nothing", n)
	}
	a.want(t, nil, "GET", "/v1/projects?depends_on=x", "", 422, "invalid_depends_on")
}
