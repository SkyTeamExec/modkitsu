package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/deploy/dev/fakeoauth/fake"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

type app struct {
	svctest.Running
	modrinth *httptest.Server
}

func start(t *testing.T) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	modrinth := httptest.NewServer(fake.Handler())
	t.Cleanup(modrinth.Close)
	def, err := newService(settings{
		Env:            auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		PublicFilesURL: "https://files.example.test",
		ModrinthURL:    modrinth.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return app{svctest.Service(t, def), modrinth}
}

type who = *svctest.Caller

func newUser() who { c := svctest.NewCaller(auth.RoleUser); return &c }

func (a app) want(t *testing.T, c who, method, path, body string, status int, code string, header ...string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code, header...)
}

func projectBody(slug string) string {
	return `{"slug":"` + slug + `","type":"mod","title":"T","summary":"S","license":"MIT"}`
}

const versionBody = `{"version_number":"1.0.0","channel":"release","side":"both","game_versions":["1.21.4"],"loaders":["fabric"]}`

// team makes a project with one member per project role.
type team struct {
	id, slug                            string
	owner, maintainer, uploader, viewer who
}

func (a app) team(t *testing.T, slug string) team {
	t.Helper()
	m := team{slug: slug, owner: newUser(), maintainer: newUser(), uploader: newUser(), viewer: newUser()}
	m.id = a.want(t, m.owner, "POST", "/v1/projects", projectBody(slug), 201, "").S("id")
	a.want(t, m.owner, "PUT", "/v1/projects/"+m.id+"/members", members(
		m.owner, "owner", 10000, m.maintainer, "maintainer", 0, m.uploader, "uploader", 0, m.viewer, "viewer", 0), 200, "")
	for _, c := range []who{m.maintainer, m.uploader, m.viewer} {
		a.accept(t, c, m.id)
	}
	a.want(t, m.owner, "PUT", "/v1/projects/"+m.id+"/members", members(
		m.owner, "owner", 7000, m.maintainer, "maintainer", 2000, m.uploader, "uploader", 1000, m.viewer, "viewer", 0), 200, "")
	return m
}

func (a app) accept(t *testing.T, c who, project string) {
	t.Helper()
	a.want(t, c, "POST", "/v1/projects/"+project+"/members/accept", "", 204, "")
}

func members(v ...any) string {
	var out []string
	for i := 0; i < len(v); i += 3 {
		out = append(out, fmt.Sprintf(`{"user_id":%q,"role":%q,"share_bps":%d}`, v[i].(who).ID, v[i+1], v[i+2]))
	}
	return `{"members":[` + strings.Join(out, ",") + `]}`
}

// publishEvent delivers an event as file would.
func (a app) publishEvent(t *testing.T, subject string, data any) {
	t.Helper()
	nc, js, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	raw, _ := json.Marshal(data)
	id := uuid.New()
	msg, _ := json.Marshal(event.Envelope{ID: id, Type: subject, Data: raw})
	svctest.Eventually(t, "publish "+subject, func() bool {
		_, err := js.Publish(context.Background(), subject, msg)
		return err == nil
	})
}

func (a app) upload(t *testing.T, project, version string, by who, sha string, primary bool) {
	t.Helper()
	a.publishEvent(t, fileUploaded, uploadedData{ProjectID: uuid.MustParse(project), VersionID: uuid.MustParse(version),
		UploaderID: by.ID, SHA512: sha, Filename: sha[:4] + ".jar", Size: 10, Primary: primary})
	svctest.Eventually(t, "file to be attached", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM version_files WHERE version_id = $1 AND sha512 = $2", version, sha) == "1"
	})
}

func (a app) events(t *testing.T, subject string) string {
	t.Helper()
	return a.Str(t, "SELECT coalesce(string_agg(payload->>'data', ' ' ORDER BY created_at), '') FROM outbox WHERE subject = $1", subject)
}

func hashOf(c string) string { return strings.Repeat(c, 128) }

func TestRoleMatrix(t *testing.T) {
	a := start(t)
	m := a.team(t, "matrix")
	stranger := newUser()
	moderator, admin := svctest.NewCaller(auth.RoleModerator), svctest.NewCaller(auth.RoleAdmin)
	vid := a.want(t, m.uploader, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	other := a.team(t, "other")

	// Every caller but those listed is refused: 401 guest, 404 non-member of a draft, 403 member.
	people := []who{nil, stranger, m.viewer, m.uploader, m.maintainer, m.owner, &moderator, &admin, other.owner}
	refusal := func(c who) int {
		switch c {
		case nil:
			return 401
		case m.viewer, m.uploader, m.maintainer, &moderator, &admin:
			return 403
		}
		return 404
	}
	n := 0
	for _, route := range []struct {
		method, path string
		body         func() string
		allowed      []who
		ok           int
	}{
		{"PATCH", "/v1/projects/" + m.id, func() string { return `{"title":"New"}` }, []who{m.maintainer, m.owner}, 200},
		{"POST", "/v1/projects/" + m.id + "/versions", func() string {
			n++
			return strings.Replace(versionBody, "1.0.0", fmt.Sprintf("2.0.%d", n), 1)
		}, []who{m.uploader, m.maintainer, m.owner}, 201},
		{"PUT", "/v1/projects/" + m.id + "/members", func() string {
			return members(m.owner, "owner", 7000, m.maintainer, "maintainer", 2000, m.uploader, "uploader", 1000, m.viewer, "viewer", 0)
		}, []who{m.owner}, 200},
		{"GET", "/v1/projects/" + m.id + "/members", func() string { return "" }, []who{m.owner}, 200},
		{"DELETE", "/v1/projects/" + m.id + "/members/" + m.owner.ID.String(), func() string { return "" }, nil, 409},
		{"DELETE", "/v1/projects/" + m.id + "/images/" + hashOf("a"), func() string { return "" }, []who{m.maintainer, m.owner}, 404},
	} {
		for i, c := range people {
			want := refusal(c)
			for _, ok := range route.allowed {
				if c == ok {
					want = route.ok
				}
			}
			// The owner is the last one, so leaving is a conflict for the owner only.
			if route.ok == 409 && c == m.owner {
				want = 409
			}
			r := svctest.Do(t, c, route.method, a.URL+route.path, route.body())
			if r.Status != want {
				t.Errorf("%s %s as #%d = %d %s, want %d", route.method, route.path, i, r.Status, r.Raw, want)
			}
		}
	}

	// Submit: a version without files is a conflict for those allowed.
	for i, c := range people {
		want := refusal(c)
		if c == m.uploader || c == m.maintainer || c == m.owner {
			want = 409
		}
		if r := svctest.Do(t, c, "POST", a.URL+"/v1/versions/"+vid+"/submit", ""); r.Status != want {
			t.Errorf("submit as #%d = %d %s, want %d", i, r.Status, r.Raw, want)
		}
	}

	// A token needs the matching scope, and never manages members.
	token := *m.owner
	token.Token, token.Scopes = true, []string{auth.ScopeProjectRead}
	a.want(t, &token, "PATCH", "/v1/projects/"+m.id, `{"title":"x"}`, 403, "insufficient_scope")
	a.want(t, &token, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 403, "insufficient_scope")
	a.want(t, &token, "GET", "/v1/projects/"+m.slug, "", 200, "")
	token.Scopes = auth.Scopes
	a.want(t, &token, "PATCH", "/v1/projects/"+m.id, `{"title":"x"}`, 200, "")
	a.want(t, &token, "PUT", "/v1/projects/"+m.id+"/members", members(m.owner, "owner", 10000), 403, "insufficient_scope")

	// Another project's version or member cannot be reached through this one.
	a.want(t, other.owner, "POST", "/v1/versions/"+vid+"/submit", "", 404, "")
	a.want(t, other.owner, "DELETE", "/v1/projects/"+other.id+"/members/"+m.viewer.ID.String(), "", 404, "")
}

func TestMembersAndShares(t *testing.T) {
	a := start(t)
	m := a.team(t, "shares")
	path := "/v1/projects/" + m.id + "/members"
	for name, body := range map[string]string{
		"short":      members(m.owner, "owner", 9999),
		"over":       members(m.owner, "owner", 10000, m.viewer, "viewer", 1),
		"negative":   members(m.owner, "owner", 10001, m.viewer, "viewer", -1),
		"no owner":   members(m.viewer, "maintainer", 10000),
		"duplicate":  members(m.owner, "owner", 5000, m.owner, "owner", 5000),
		"bad role":   members(m.owner, "owner", 10000, m.viewer, "admin", 0),
		"empty":      `{"members":[]}`,
		"nil member": `{"members":[{"user_id":"00000000-0000-0000-0000-000000000000","role":"owner","share_bps":10000}]}`,
	} {
		if r := svctest.Do(t, m.owner, "PUT", a.URL+path, body); r.Status != 422 {
			t.Errorf("%s = %d %s", name, r.Status, r.Raw)
		}
	}
	total := func() string {
		return a.Str(t, "SELECT sum(share_bps)::text FROM project_members WHERE project_id = $1", m.id)
	}
	a.want(t, m.viewer, "DELETE", path+"/"+m.viewer.ID.String(), "", 204, "")    // anyone may leave
	a.want(t, m.owner, "DELETE", path+"/"+m.maintainer.ID.String(), "", 204, "") // the share moves to an owner
	if got := total(); got != "10000" {
		t.Errorf("shares total %s", got)
	}
	a.want(t, m.owner, "DELETE", path+"/"+m.owner.ID.String(), "", 409, "last_owner")
}

func TestProjects(t *testing.T) {
	a := start(t)
	u := newUser()
	created := a.want(t, u, "POST", "/v1/projects", projectBody("idem"), 201, "", "Idempotency-Key", "k")
	if r := a.want(t, u, "POST", "/v1/projects", projectBody("idem"), 200, "", "Idempotency-Key", "k"); r.S("id") != created.S("id") {
		t.Errorf("replay = %s", r.Raw)
	}
	a.want(t, u, "POST", "/v1/projects", projectBody("idem2"), 409, "idempotency_conflict", "Idempotency-Key", "k")
	a.want(t, newUser(), "POST", "/v1/projects", projectBody("idem"), 409, "slug_taken", "Idempotency-Key", "k")
	if n := a.Str(t, "SELECT count(*)::text FROM projects"); n != "1" {
		t.Errorf("%s projects", n)
	}
	for name, body := range map[string]string{
		"slug path":  projectBody("../x"),
		"slug upper": projectBody("Abc"),
		"slug short": projectBody("ab"),
		"type":       strings.Replace(projectBody("aaa"), `"mod"`, `"virus"`, 1),
		"title":      strings.Replace(projectBody("aaa"), `"T"`, `""`, 1),
		"NUL":        strings.Replace(projectBody("aaa"), `"S"`, `"a\u0000"`, 1),
		"license":    strings.Replace(projectBody("aaa"), `"MIT"`, `"M I T"`, 1),
	} {
		if r := svctest.Do(t, u, "POST", a.URL+"/v1/projects", body); r.Status != 422 {
			t.Errorf("%s = %d %s", name, r.Status, r.Raw)
		}
	}

	// Drafts are invisible to non-members, and nothing goes public unreviewed.
	for _, c := range []who{nil, newUser()} {
		a.want(t, c, "GET", "/v1/projects/idem", "", 404, "")
		a.want(t, c, "GET", "/v1/projects/"+created.S("id")+"/versions", "", 404, "")
	}
	if r := a.want(t, u, "GET", "/v1/projects/idem", "", 200, ""); r.S("member_role") != "owner" {
		t.Errorf("own project = %s", r.Raw)
	}
	// Other services name projects by id. A slug shaped like one cannot take its place.
	if r := a.want(t, u, "GET", "/v1/projects/"+created.S("id"), "", 200, ""); r.S("slug") != "idem" {
		t.Errorf("by id = %s", r.Raw)
	}
	a.want(t, newUser(), "GET", "/v1/projects/"+created.S("id"), "", 404, "")
	a.want(t, newUser(), "POST", "/v1/projects", projectBody(created.S("id")), 201, "")
	if r := a.want(t, u, "GET", "/v1/projects/"+created.S("id"), "", 200, ""); r.S("slug") != "idem" {
		t.Errorf("by id, with an imitation = %s", r.Raw)
	}
	other := newUser()
	shaped := uuid.NewString()
	a.want(t, other, "POST", "/v1/projects", projectBody(shaped), 201, "")
	a.want(t, other, "GET", "/v1/projects/"+shaped, "", 200, "")
	a.want(t, u, "PATCH", "/v1/projects/"+created.S("id"), `{"visibility":"public"}`, 409, "no_published_version")
	a.want(t, u, "PATCH", "/v1/projects/"+created.S("id"), `{"visibility":"hidden"}`, 403, "")
}

func TestVisibilityPaginationAndHide(t *testing.T) {
	a := start(t)
	u := newUser()
	var ids []string
	for _, slug := range []string{"one", "two", "three", "four"} {
		ids = append(ids, a.want(t, u, "POST", "/v1/projects", projectBody(slug), 201, "").S("id"))
	}
	// Only projects with a published version are listed.
	for _, id := range ids[1:] {
		v := a.want(t, u, "POST", "/v1/projects/"+id+"/versions", versionBody, 201, "").S("id")
		a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = $1", v)
	}
	first := a.want(t, u, "POST", "/v1/projects/"+ids[0]+"/versions", strings.Replace(versionBody, "1.0.0", "0.9.0", 1), 201, "").S("id")
	a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = $1", first)
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE slug IN ('one','two','three')")
	a.Exec(t, "UPDATE projects SET visibility = 'unlisted' WHERE slug = 'four'")
	a.want(t, nil, "GET", "/v1/projects/four", "", 200, "")

	walk := func(c who, path string) (slugs []string) {
		cursor := ""
		for {
			r := a.want(t, c, "GET", path+"?limit=2&cursor="+cursor, "", 200, "")
			items := r.Body["items"].([]any)
			if len(items) > 2 {
				t.Fatalf("page of %d", len(items))
			}
			for _, i := range items {
				slugs = append(slugs, i.(map[string]any)["slug"].(string))
			}
			if cursor, _ = r.Body["next_cursor"].(string); cursor == "" {
				return slugs
			}
		}
	}
	if got := walk(nil, "/v1/projects"); fmt.Sprint(got) != "[three two one]" {
		t.Errorf("public list = %v", got)
	}
	if got := walk(u, "/v1/me/projects"); len(got) != 4 {
		t.Errorf("my projects = %v", got)
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "cursor=!!", "cursor=YWJj"} {
		a.want(t, nil, "GET", "/v1/projects?"+q, "", 422, "")
	}

	// A moderator hides; members cannot undo it; a restore republishes files.
	vid := a.want(t, u, "POST", "/v1/projects/"+ids[0]+"/versions", versionBody, 201, "").S("id")
	a.upload(t, ids[0], vid, u, hashOf("a"), false)
	a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = $1", vid)
	mod := svctest.NewCaller(auth.RoleModerator)
	a.want(t, &mod, "PATCH", "/v1/projects/"+ids[0], `{"title":"x","visibility":"hidden"}`, 403, "")
	a.want(t, &mod, "PATCH", "/v1/projects/"+ids[0], `{"visibility":"hidden"}`, 200, "")
	a.want(t, nil, "GET", "/v1/projects/one", "", 404, "")
	a.want(t, nil, "GET", "/v1/versions/"+vid+"/download", "", 404, "")
	a.want(t, u, "GET", "/v1/versions/"+vid+"/download", "", 404, "")
	a.want(t, u, "PATCH", "/v1/projects/"+ids[0], `{"visibility":"public"}`, 403, "")
	if got := a.events(t, projectHidden); !strings.Contains(got, ids[0]) {
		t.Errorf("hidden events = %q", got)
	}
	a.want(t, &mod, "PATCH", "/v1/projects/"+ids[0], `{"visibility":"public"}`, 200, "")
	if got := a.events(t, versionPublished); !strings.Contains(got, hashOf("a")) || !strings.Contains(got, `"restored": true`) {
		t.Errorf("published events = %q", got)
	}
	if n := a.Str(t, "SELECT count(*)::text FROM audit_log"); n != "2" {
		t.Errorf("%s audit entries", n)
	}
	svctest.AppendOnly(t, a.App, "audit_log")
}

func TestVersionsUploadSubmitDownload(t *testing.T) {
	a := start(t)
	m := a.team(t, "flow")
	versions := "/v1/projects/" + m.id + "/versions"
	for name, body := range map[string]string{
		"number":     strings.Replace(versionBody, "1.0.0", "../1", 1),
		"channel":    strings.Replace(versionBody, "release", "nightly", 1),
		"side":       strings.Replace(versionBody, "both", "none", 1),
		"no game":    strings.Replace(versionBody, `"1.21.4"`, "", 1),
		"bad loader": strings.Replace(versionBody, "fabric", "Fab ric", 1),
		"bad dep":    strings.Replace(versionBody, `}`, `,"dependencies":[{"project_id":"01900000-0000-7000-8000-000000000000","kind":"required"}]}`, 1),
		"self dep":   strings.Replace(versionBody, `}`, `,"dependencies":[{"project_id":"`+m.id+`","kind":"required"}]}`, 1),
	} {
		if r := svctest.Do(t, m.uploader, "POST", a.URL+versions, body); r.Status != 422 {
			t.Errorf("%s = %d %s", name, r.Status, r.Raw)
		}
	}
	// A stranger's draft cannot be named as a dependency.
	other := a.team(t, "secret")
	dep := func(id string) string {
		return strings.Replace(versionBody, `}`, `,"dependencies":[{"project_id":"`+id+`","kind":"required"}]}`, 1)
	}
	a.want(t, m.uploader, "POST", versions, dep(other.id), 422, "invalid_dependency")

	v := a.want(t, m.uploader, "POST", versions, versionBody, 201, "", "Idempotency-Key", "v1")
	vid := v.S("id")
	if a.want(t, m.uploader, "POST", versions, versionBody, 200, "", "Idempotency-Key", "v1").S("id") != vid {
		t.Error("replay made another version")
	}
	a.want(t, m.uploader, "POST", versions, versionBody, 409, "version_exists")
	a.want(t, m.uploader, "POST", "/v1/versions/"+vid+"/submit", "", 409, "no_files")

	a.upload(t, m.id, vid, m.uploader, hashOf("a"), false)
	a.upload(t, m.id, vid, m.uploader, hashOf("b"), true)
	if got := a.Str(t, "SELECT string_agg(left(sha512, 1), '') FROM version_files WHERE is_primary"); got != "b" {
		t.Errorf("primary = %s", got)
	}
	// Not published: no download for anyone, and strangers do not even see it.
	for _, c := range []who{nil, m.owner} {
		a.want(t, c, "GET", "/v1/versions/"+vid+"/download", "", 404, "")
	}
	a.want(t, m.uploader, "POST", "/v1/versions/"+vid+"/submit", "", 200, "")
	a.want(t, m.uploader, "POST", "/v1/versions/"+vid+"/submit", "", 409, "not_draft")
	got := a.events(t, reviewRequested)
	for _, want := range []string{vid, `"approved": false`, hashOf("a"), hashOf("b")} {
		if !strings.Contains(got, want) {
			t.Errorf("review request lacks %s: %s", want, got)
		}
	}
	// Once submitted the files are fixed.
	a.publishEvent(t, fileUploaded, uploadedData{ProjectID: uuid.MustParse(m.id), VersionID: uuid.MustParse(vid),
		UploaderID: m.uploader.ID, SHA512: hashOf("c"), Filename: "c.jar", Size: 1})
	svctest.Eventually(t, "late upload to be consumed", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM processed_events") == "3"
	})
	if n := a.Str(t, "SELECT count(*)::text FROM version_files"); n != "2" {
		t.Errorf("%s files after a late upload", n)
	}
	a.want(t, m.owner, "GET", "/v1/versions/"+vid+"/download", "", 404, "")
	if items := a.want(t, m.owner, "GET", versions, "", 200, "").Body["items"].([]any); len(items) != 1 {
		t.Errorf("member sees %d versions", len(items))
	}

	a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = $1", vid)
	a.want(t, nil, "GET", "/v1/versions/"+vid+"/download", "", 404, "") // the project is still a draft
	a.want(t, m.owner, "GET", "/v1/versions/"+vid+"/download", "", 302, "")
	a.want(t, m.owner, "PATCH", "/v1/projects/"+m.id, `{"visibility":"public"}`, 200, "")
	if got := a.events(t, downloadRecorded); got != "" {
		t.Errorf("a draft's download was counted: %s", got)
	}
	r := a.want(t, nil, "GET", "/v1/versions/"+vid+"/download", "", 302, "")
	if got := a.events(t, downloadRecorded); !strings.Contains(got, vid) {
		t.Errorf("downloads = %s", got)
	}
	if r.Header.Get("Location") != "https://files.example.test/"+hashOf("b") {
		t.Errorf("location = %s", r.Header.Get("Location"))
	}
	a.want(t, nil, "GET", "/v1/versions/"+vid+"/download?sha512="+hashOf("a"), "", 302, "")
	a.want(t, nil, "GET", "/v1/versions/"+vid+"/download?sha512="+hashOf("c"), "", 404, "")

	look := a.want(t, nil, "POST", "/v1/files/lookup", `{"sha512s":["`+hashOf("a")+`","`+hashOf("c")+`"]}`, 200, "")
	if items := look.Body["items"].([]any); len(items) != 1 || !strings.Contains(look.Raw, vid) {
		t.Errorf("lookup = %s", look.Raw)
	}
	a.want(t, nil, "POST", "/v1/files/lookup", `{"sha512s":["abc"]}`, 422, "")
	a.want(t, nil, "POST", "/v1/files/lookup", `{"sha512s":[`+strings.Repeat(`"`+hashOf("a")+`",`, 100)+`"`+hashOf("a")+`"]}`, 422, "")

	a.Exec(t, "UPDATE version_files SET verdict = 'malicious' WHERE sha512 = $1", hashOf("b"))
	a.want(t, nil, "GET", "/v1/versions/"+vid+"/download", "", 404, "")
}

func TestImages(t *testing.T) {
	a := start(t)
	m := a.team(t, "images")
	for _, i := range []struct{ sha, purpose string }{{hashOf("a"), "icon"}, {hashOf("b"), "gallery"}} {
		a.publishEvent(t, imageUploaded, imageData{ProjectID: uuid.MustParse(m.id), SHA512: i.sha, Purpose: i.purpose})
	}
	var r svctest.Response
	svctest.Eventually(t, "images to be attached", func() bool {
		r = a.want(t, m.owner, "GET", "/v1/projects/images", "", 200, "")
		return r.S("icon") == hashOf("a") && len(r.Body["gallery"].([]any)) == 1
	})
	a.want(t, m.maintainer, "DELETE", "/v1/projects/"+m.id+"/images/"+hashOf("a"), "", 204, "")
	a.want(t, m.maintainer, "DELETE", "/v1/projects/"+m.id+"/images/"+hashOf("b"), "", 204, "")
}

func TestAuthorizeUpload(t *testing.T) {
	a := start(t)
	m := a.team(t, "grpc")
	vid := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := catalogv1.NewCatalogServiceClient(conn)
	ask := func(user string, version bool, target string) (string, codes.Code) {
		req := &catalogv1.AuthorizeUploadRequest{UserId: user, Target: &catalogv1.AuthorizeUploadRequest_ProjectId{ProjectId: target}}
		if version {
			req.Target = &catalogv1.AuthorizeUploadRequest_VersionId{VersionId: target}
		}
		res, err := client.AuthorizeUpload(context.Background(), req)
		return res.GetProjectId(), status.Code(err)
	}
	for _, c := range []struct {
		by      who
		version bool
		want    codes.Code
	}{
		{m.uploader, true, codes.OK}, {m.owner, true, codes.OK}, {m.viewer, true, codes.PermissionDenied},
		{newUser(), true, codes.NotFound}, {m.maintainer, false, codes.OK}, {m.uploader, false, codes.PermissionDenied},
	} {
		target := m.id
		if c.version {
			target = vid
		}
		if project, code := ask(c.by.ID.String(), c.version, target); code != c.want || (code == codes.OK && project != m.id) {
			t.Errorf("authorize %v version=%v = %s %v", c.by.ID, c.version, project, code)
		}
	}
	if _, code := ask("x", true, vid); code != codes.InvalidArgument {
		t.Errorf("bad id = %v", code)
	}
	a.Exec(t, "UPDATE versions SET status = 'scanning'")
	if _, code := ask(m.owner.ID.String(), true, vid); code != codes.FailedPrecondition {
		t.Errorf("submitted version = %v", code)
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}

// A replacement primary must not unseat the old one when the version is full.
func TestPrimaryOnFullVersion(t *testing.T) {
	a := start(t)
	m := a.team(t, "full")
	vid := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, m.id, vid, m.owner, hashOf("a"), true)
	a.upload(t, m.id, vid, m.owner, hashOf("b"), false)
	a.Exec(t, `INSERT INTO version_files (version_id, sha512, filename, size_bytes, uploader_id)
		SELECT $1, 'x' || i, 'x.jar', 1, $2 FROM generate_series(1, 18) i`, vid, m.owner.ID)
	primary := func() string {
		return a.Str(t, "SELECT coalesce(string_agg(left(sha512, 1), ''), '') FROM version_files WHERE version_id = $1 AND is_primary", vid)
	}
	a.publishEvent(t, fileUploaded, uploadedData{ProjectID: uuid.MustParse(m.id), VersionID: uuid.MustParse(vid),
		UploaderID: m.owner.ID, SHA512: hashOf("c"), Filename: "c.jar", Size: 1, Primary: true})
	svctest.Eventually(t, "upload to be consumed", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM processed_events") == "3"
	})
	if got := primary(); got != "a" {
		t.Errorf("primary = %q", got)
	}
	// A file the version already has can still become primary.
	a.publishEvent(t, fileUploaded, uploadedData{ProjectID: uuid.MustParse(m.id), VersionID: uuid.MustParse(vid),
		UploaderID: m.owner.ID, SHA512: hashOf("b"), Filename: "b.jar", Size: 1, Primary: true})
	svctest.Eventually(t, "b to be primary", func() bool { return primary() == "b" })
}

func TestHiddenDependencies(t *testing.T) {
	a := start(t)
	m, lib := a.team(t, "app-mod"), a.team(t, "library")
	version := func(t2 team, number string) string {
		return a.want(t, t2.owner, "POST", "/v1/projects/"+t2.id+"/versions",
			strings.Replace(versionBody, "1.0.0", number, 1), 201, "").S("id")
	}
	released, unreleased := version(lib, "1.0.0"), version(lib, "2.0.0")
	vid := version(m, "1.0.0")
	a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = ANY($1)", []string{released, vid})
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE id = $1", m.id)
	for _, target := range []string{released, unreleased} {
		a.Exec(t, `INSERT INTO version_dependencies (id, version_id, target_project_id, target_version_id, kind)
			VALUES ($1, $2, $3, $4, 'required')`, uuid.Must(uuid.NewV7()), vid, lib.id, target)
	}
	list := func(c who) string { return a.want(t, c, "GET", "/v1/projects/"+m.id+"/versions", "", 200, "").Raw }
	mod := svctest.NewCaller(auth.RoleModerator)
	for _, visibility := range []string{"draft", "hidden"} {
		a.Exec(t, "UPDATE projects SET visibility = $2 WHERE id = $1", lib.id, visibility)
		if got := list(nil); strings.Contains(got, lib.id) || strings.Contains(got, released) {
			t.Errorf("%s dependency leaks: %s", visibility, got)
		}
		for _, c := range []who{m.viewer, &mod} {
			if got := list(c); !containsAll(got, lib.id, released, unreleased) || strings.Contains(got, "library") {
				t.Errorf("team and staff see all but the name: %s", got)
			}
		}
	}
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE id = $1", lib.id)
	if got := list(nil); !containsAll(got, lib.id, released, `"project_slug":"library"`, `"project_title":"T"`) || strings.Contains(got, unreleased) {
		t.Errorf("public dependency = %s", got)
	}
}

func TestHiddenProjectRules(t *testing.T) {
	a := start(t)
	m := a.team(t, "rules")
	vid := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, m.id, vid, m.owner, hashOf("a"), true)
	mod := svctest.NewCaller(auth.RoleModerator)
	a.want(t, &mod, "PATCH", "/v1/projects/"+m.id, `{"visibility":"hidden"}`, 200, "")
	a.want(t, m.owner, "POST", "/v1/versions/"+vid+"/submit", "", 409, "project_hidden")
	// Never published: hiding is no way around review.
	for _, to := range []string{"public", "unlisted"} {
		a.want(t, &mod, "PATCH", "/v1/projects/"+m.id, `{"visibility":"`+to+`"}`, 409, "no_published_version")
	}
	a.want(t, &mod, "PATCH", "/v1/projects/"+m.id, `{"visibility":"draft"}`, 200, "")
}

func TestDeleteProject(t *testing.T) {
	a := start(t)
	m, other := a.team(t, "gone"), a.team(t, "needs-gone")
	path := "/v1/projects/" + m.id
	v := a.submitted(t, m, "1.0.0", hashOf("a"), false)
	a.decision(t, m.id, v, "approved", "clean", hashOf("a"))
	a.awaitValue(t, "published", "SELECT status FROM versions WHERE id = $1", v)
	a.want(t, m.owner, "PATCH", path, `{"visibility":"public","body_md":"private words"}`, 200, "")
	a.want(t, other.owner, "POST", "/v1/projects/"+other.id+"/versions",
		strings.Replace(versionBody, `}`, `,"dependencies":[{"project_id":"`+m.id+`","kind":"required"}]}`, 1), 201, "")
	invited := newUser()
	a.want(t, m.owner, "PUT", path+"/members", members(m.owner, "owner", 7000, m.maintainer, "maintainer", 2000,
		m.uploader, "uploader", 1000, m.viewer, "viewer", 0, invited, "viewer", 0), 200, "")

	a.want(t, nil, "DELETE", path, "", 401, "")
	a.want(t, m.maintainer, "DELETE", path, "", 403, "")
	mod := svctest.NewCaller(auth.RoleModerator)
	a.want(t, &mod, "DELETE", path, "", 403, "")
	token := *m.owner
	token.Token, token.Scopes = true, []string{auth.ScopeProjectWrite}
	a.want(t, &token, "DELETE", path, "", 403, "")
	a.want(t, &mod, "PATCH", path, `{"visibility":"hidden"}`, 200, "")
	a.want(t, m.owner, "DELETE", path, "", 409, "project_hidden")
	a.want(t, &mod, "PATCH", path, `{"visibility":"public"}`, 200, "")

	a.want(t, m.owner, "DELETE", path, "", 204, "")
	a.want(t, m.owner, "DELETE", path, "", 404, "")
	for _, c := range []who{nil, m.owner, &mod} {
		a.want(t, c, "GET", "/v1/projects/gone", "", 404, "")
		a.want(t, c, "GET", path, "", 404, "")
		a.want(t, c, "GET", path+"/versions", "", 404, "")
		a.want(t, c, "GET", "/v1/versions/"+v+"/download", "", 404, "")
	}
	for _, list := range []string{"/v1/me/projects", "/v1/me/invitations"} {
		for _, c := range []who{m.owner, invited} {
			if r := a.want(t, c, "GET", list, "", 200, ""); strings.Contains(r.Raw, m.id) {
				t.Errorf("%s = %s", list, r.Raw)
			}
		}
	}
	if got := a.Str(t, "SELECT count(*)::text FROM projects WHERE body_md LIKE '%private%'"); got != "0" {
		t.Error("the text is still there")
	}
	if got := a.events(t, projectHidden) + a.events(t, projectDeleted); strings.Count(got, m.id) != 3 {
		t.Errorf("events = %s", got)
	}
	// Whoever depends on it still works, and does not learn more than that it is gone.
	if r := a.want(t, other.owner, "GET", "/v1/projects/"+other.id+"/versions", "", 200, ""); strings.Contains(r.Raw, `"project_title"`) {
		t.Errorf("dependent = %s", r.Raw)
	}
	// Late news does not bring it back.
	a.decision(t, m.id, "", "restored", "", "")
	a.publishEvent(t, imageUploaded, imageData{uuid.MustParse(m.id), hashOf("f"), "icon"})
	a.settled(t)
	if got := a.Str(t, "SELECT visibility || coalesce(icon_blob, '') FROM projects WHERE id = $1", m.id); got != "hidden" {
		t.Errorf("after late news: %s", got)
	}
	// What was earned is still shared, and the slug is free.
	if got := a.Str(t, "SELECT count(*)::text FROM project_members WHERE project_id = $1 AND share_bps > 0", m.id); got != "3" {
		t.Errorf("%s shares", got)
	}
	a.want(t, newUser(), "POST", "/v1/projects", projectBody("gone"), 201, "")
}

func TestCheckReportTarget(t *testing.T) {
	a := start(t)
	m, other := a.team(t, "reported"), a.team(t, "bystander")
	vid := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := catalogv1.NewCatalogServiceClient(conn)
	check := func(project, version string, want codes.Code) {
		t.Helper()
		_, err := client.CheckReportTarget(context.Background(), &catalogv1.CheckReportTargetRequest{ProjectId: project, VersionId: version})
		if got := status.Code(err); got != want {
			t.Errorf("check %s %s = %v, want %v", project, version, got, want)
		}
	}
	check("x", "", codes.InvalidArgument)
	check(m.id, "x", codes.InvalidArgument)
	check(uuid.NewString(), "", codes.NotFound)
	check(m.id, "", codes.NotFound) // a draft is visible to nobody else
	a.Exec(t, "UPDATE projects SET visibility = 'public'")
	check(m.id, "", codes.OK)
	check(m.id, vid, codes.NotFound)
	a.Exec(t, "UPDATE versions SET status = 'published', published_at = now()")
	check(m.id, vid, codes.OK)
	check(other.id, vid, codes.NotFound)
	a.Exec(t, "UPDATE projects SET visibility = 'unlisted'")
	check(m.id, vid, codes.OK)
	a.Exec(t, "UPDATE projects SET visibility = 'hidden'")
	check(m.id, "", codes.NotFound)
}
