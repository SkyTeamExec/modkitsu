package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// fakeContent answers like the catalog and the content API of search, from what a test puts in.
type fakeContent struct {
	mu   sync.Mutex
	URL  string
	says map[string]any
}

func newContent(t *testing.T) *fakeContent {
	t.Helper()
	c := &fakeContent{says: map[string]any{}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		answer, ok := c.says[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(s.Close)
	c.URL = s.URL
	return c
}

type obj = map[string]any

// release is a published build for Paper 26.4.1; change says what is different.
func release(project, id, published string, change obj) obj {
	r := obj{"id": id, "project_id": project, "version_number": "v" + id, "channel": "release", "status": "published", "published_at": published,
		"game_versions": []string{"26.4.1"}, "loaders": []string{"paper"}, "dependencies": []obj{},
		"files": []obj{{"url": "https://cdn.modrinth.com/" + id + ".jar", "filename": id + ".jar", "sha512": "sum-" + id, "is_primary": true}}}
	for k, v := range change {
		r[k] = v
	}
	return r
}

func (c *fakeContent) project(source, id string, about obj, releases ...obj) {
	c.mu.Lock()
	defer c.mu.Unlock()
	base := "/v1/content/" + source
	if source == "modkitsu" {
		base = "/v1"
	}
	p := obj{"id": id, "slug": id, "title": "Project " + id, "icon": "https://cdn.modrinth.com/icon.png", "server_side": "required"}
	for k, v := range about {
		p[k] = v
	}
	c.says[base+"/projects/"+id] = p
	c.says[base+"/projects/"+id+"/versions"] = obj{"items": releases}
	for _, r := range releases {
		c.says[base+"/versions/"+r["id"].(string)] = r
	}
}

func contentApp(t *testing.T) (app, *fakeContent, who, *fakeNode, string) {
	t.Helper()
	c := newContent(t)
	a := startWith(t, func(s *settings) { s.PublicURL, s.CatalogURL, s.SearchURL = "https://site.example", c.URL, c.URL })
	a.open(t)
	owner := mfaUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	return a, c, owner, n, "/v1/servers/" + id + "/content"
}

func (n *fakeNode) folder() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	names := []string{}
	for j := range n.jars {
		names = append(names, j)
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

func putBody(source, project, version string) string {
	return `{"source":"` + source + `","project_id":"` + project + `","version_id":"` + version + `"}`
}

func TestInstallContent(t *testing.T) {
	a, c, owner, n, path := contentApp(t)
	c.project("modrinth", "main", nil,
		release("main", "m1", "2026-01-01T00:00:00Z", obj{"dependencies": []obj{
			// It names a build for another loader; the one that fits is taken instead.
			{"project_id": "library", "version_id": "l-fabric", "kind": "required"}, {"project_id": "extra", "version_id": nil, "kind": "optional"}}}),
		release("main", "m-beta", "2026-05-01T00:00:00Z", obj{"channel": "beta"}),
		release("main", "m-other", "2026-06-01T00:00:00Z", obj{"game_versions": []string{"1.21"}}))
	c.project("modrinth", "library", nil,
		release("library", "l-fabric", "2026-02-01T00:00:00Z", obj{"loaders": []string{"fabric"}}),
		release("library", "l1", "2026-01-01T00:00:00Z", obj{"loaders": []string{"bukkit"}}))

	if r := a.want(t, owner, "GET", path, "", 200, ""); len(r.Body["items"].([]any)) != 0 {
		t.Fatalf("a server that never ran: %s", r.Raw)
	}
	if r := a.want(t, owner, "POST", path, putBody("modrinth", "main", ""), 200, ""); len(r.Body["items"].([]any)) != 2 {
		t.Fatalf("installed: %s", r.Raw)
	}
	if got := n.folder(); got != "l1.jar,m1.jar" {
		t.Fatalf("on the node: %s", got)
	}
	var fetched []string
	for _, raw := range n.commands(nodeproto.Files) {
		var op nodeproto.FileOp
		_ = json.Unmarshal([]byte(raw), &op)
		if op.Op == "fetch" {
			fetched = append(fetched, op.Path+" "+op.From.URL+" "+op.From.SHA512)
		}
	}
	if want := []string{"plugins/l1.jar https://cdn.modrinth.com/l1.jar sum-l1", "plugins/m1.jar https://cdn.modrinth.com/m1.jar sum-m1"}; !slices.Equal(fetched, want) {
		t.Fatalf("fetched %q", fetched)
	}
	if r := a.want(t, owner, "GET", path, "", 200, ""); !strings.Contains(r.Raw, `"title":"Project main"`) || strings.Contains(r.Raw, "notes.txt") {
		t.Fatalf("list: %s", r.Raw)
	}

	// Off and on again.
	a.want(t, owner, "PATCH", path, `{"file":"m1.jar","enabled":false}`, 204, "")
	if got := n.folder(); got != "l1.jar,m1.jar.disabled" {
		t.Fatalf("switched off: %s", got)
	}
	if r := a.want(t, owner, "GET", path, "", 200, ""); !strings.Contains(r.Raw, `"file":"m1.jar","enabled":false`) {
		t.Fatalf("list: %s", r.Raw)
	}

	// A newer one takes the place of the old one, whether that was on or off.
	newer := release("main", "m2", "2026-07-01T00:00:00Z", nil)
	c.project("modrinth", "main", nil, newer)
	c.mu.Lock()
	c.says["/v1/content/updates"] = obj{"items": []obj{{"source": "modrinth", "version": newer}, {"source": "modrinth", "version": release("library", "l0", "2025-01-01T00:00:00Z", nil)}}}
	c.mu.Unlock()
	if r := a.want(t, owner, "GET", path+"/updates", "", 200, ""); len(r.Body["items"].([]any)) != 1 || !strings.Contains(r.Raw, `"file":"m1.jar"`) || !strings.Contains(r.Raw, `"version_id":"m2"`) {
		t.Fatalf("updates: %s", r.Raw)
	}
	a.want(t, owner, "POST", path, putBody("modrinth", "main", "m2"), 200, "")
	if got := n.folder(); got != "l1.jar,m2.jar" {
		t.Fatalf("updated: %s", got)
	}
	a.want(t, owner, "DELETE", path+"?file=m2.jar", "", 204, "")
	if got := n.folder(); got != "l1.jar" {
		t.Fatalf("removed: %s", got)
	}
	if left := a.Str(t, "SELECT count(*)::text FROM server_content"); left != "1" {
		t.Fatalf("%s records left", left)
	}
	if noted := a.Str(t, "SELECT count(*)::text FROM audit_log WHERE action LIKE 'content.%'"); noted != "5" {
		t.Fatalf("%s entries in the log", noted)
	}
}

// Mods that only the game of a player uses are kept for the players, where the server does not load them.
func TestContentForPlayers(t *testing.T) {
	a, c, owner, n, path := contentApp(t)
	if _, err := a.Pool.Exec(t.Context(), "UPDATE servers SET loader = 'fabric'"); err != nil {
		t.Fatal(err)
	}
	day, fabric := "2026-01-01T00:00:00Z", obj{"loaders": []string{"fabric"}}
	with := func(change obj) obj {
		out := obj{"loaders": []string{"fabric"}}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	c.project("modrinth", "graphics", obj{"server_side": "unsupported"},
		release("graphics", "g1", day, with(obj{"dependencies": []obj{{"project_id": "library", "version_id": nil, "kind": "required"}}})))
	c.project("modrinth", "library", nil, release("library", "l1", day, fabric))
	// What the server can use goes before a newer one that is only for players.
	c.project("modkitsu", "ours", nil, release("ours", "client", "2026-03-01T00:00:00Z", with(obj{"side": "client"})),
		release("ours", "both", day, with(obj{"side": "both"})))
	c.project("modkitsu", "menu", nil, release("menu", "menu1", day, with(obj{"side": "client"})))
	a.want(t, owner, "POST", path, putBody("modrinth", "graphics", ""), 200, "")
	a.want(t, owner, "POST", path, putBody("modkitsu", "ours", ""), 200, "")
	if r := a.want(t, owner, "POST", path, putBody("modkitsu", "menu", ""), 200, ""); !strings.Contains(r.Raw, `"client_only":true`) {
		t.Fatalf("installed: %s", r.Raw)
	}
	if got := n.folder(); got != "client-mods/g1.jar,client-mods/menu1.jar,mods/both.jar,mods/l1.jar" {
		t.Fatalf("on the node: %s", got)
	}
	list := a.want(t, owner, "GET", path, "", 200, "")
	only := map[string]any{}
	for _, i := range list.Body["items"].([]any) {
		i := i.(map[string]any)
		only[i["title"].(string)] = i["client_only"]
	}
	if len(only) != 4 || only["Project graphics"] != true || only["Project menu"] != true || only["Project library"] != false || only["Project ours"] != false {
		t.Fatalf("list: %s", list.Raw)
	}
	c.mu.Lock()
	c.says["/v1/content/updates"] = obj{"items": []obj{}}
	c.mu.Unlock()
	if r := a.want(t, owner, "GET", path+"/updates", "", 200, ""); len(r.Body["items"].([]any)) != 0 {
		t.Fatalf("one for players replaces one for the server: %s", r.Raw)
	}

	// Two files with one name are told apart.
	n.mu.Lock()
	n.jars["mods/g1.jar"] = true
	n.mu.Unlock()
	a.want(t, owner, "PATCH", path, `{"file":"g1.jar","enabled":false,"client_only":true}`, 204, "")
	a.want(t, owner, "PATCH", path, `{"file":"g1.jar","enabled":true,"client_only":true}`, 204, "")
	c.project("modrinth", "graphics", obj{"server_side": "unsupported"}, release("graphics", "g2", "2026-02-01T00:00:00Z", fabric))
	a.want(t, owner, "POST", path, putBody("modrinth", "graphics", ""), 200, "")
	if got := n.folder(); got != "client-mods/g2.jar,client-mods/menu1.jar,mods/both.jar,mods/g1.jar,mods/l1.jar" {
		t.Fatalf("updated: %s", got)
	}
	a.want(t, owner, "DELETE", path+"?file=g2.jar&client_only=true", "", 204, "")
	if got := n.folder(); got != "client-mods/menu1.jar,mods/both.jar,mods/g1.jar,mods/l1.jar" {
		t.Fatalf("removed: %s", got)
	}
	if left := a.Str(t, "SELECT string_agg(project_id, ',' ORDER BY project_id) FROM server_content"); left != "library,menu,ours" {
		t.Fatalf("records left: %s", left)
	}
}

func TestContentOfModKitsu(t *testing.T) {
	a, c, owner, n, path := contentApp(t)
	c.project("modkitsu", "ours", nil,
		release("ours", "client", "2026-03-01T00:00:00Z", obj{"side": "client"}),
		release("ours", "o1", "2026-01-01T00:00:00Z", obj{"side": "both", "files": []obj{{"filename": "o1.jar", "sha512": "abc", "is_primary": true}}}))
	a.want(t, owner, "POST", path, putBody("modkitsu", "ours", ""), 200, "")
	if told := strings.Join(n.commands(nodeproto.Files), "\n"); !strings.Contains(told, "https://site.example/v1/versions/o1/download?sha512=abc") {
		t.Fatalf("told: %s", told)
	}
	c.project("modkitsu", "ours", nil, release("ours", "o2", "2026-02-01T00:00:00Z", nil))
	if r := a.want(t, owner, "GET", path+"/updates", "", 200, ""); !strings.Contains(r.Raw, `"version_id":"o2"`) {
		t.Fatalf("updates: %s", r.Raw)
	}
}

func TestContentThatIsRefused(t *testing.T) {
	a, c, owner, n, path := contentApp(t)
	day := "2026-01-01T00:00:00Z"
	file := func(f obj) obj { return obj{"files": []obj{f}} }
	c.project("modrinth", "client", obj{"server_side": "unsupported"}, release("client", "c1", day, nil))
	c.project("modrinth", "old", nil, release("old", "o1", day, obj{"game_versions": []string{"1.8"}}))
	c.project("curseforge", "closed", nil, release("closed", "x1", day, file(obj{"url": "", "filename": "x.jar", "sha1": "a"})))
	c.project("modrinth", "nohash", nil, release("nohash", "n1", day, file(obj{"url": "https://cdn.modrinth.com/x.jar", "filename": "x.jar"})))
	c.project("modrinth", "escape", nil, release("escape", "e1", day, file(obj{"url": "https://cdn.modrinth.com/x.jar", "filename": "../../x.jar", "sha512": "a"})))
	c.project("modrinth", "zip", nil, release("zip", "z1", day, file(obj{"url": "https://cdn.modrinth.com/x.zip", "filename": "x.zip", "sha512": "a"})))
	c.project("modrinth", "good", nil, release("good", "g1", day, nil))
	c.project("modrinth", "enemy", nil, release("enemy", "f1", day, obj{"dependencies": []obj{{"project_id": "good", "version_id": nil, "kind": "incompatible"}}}))
	c.project("modrinth", "needs", nil, release("needs", "h1", day, obj{"dependencies": []obj{{"project_id": "gone", "version_id": nil, "kind": "required"}}}))
	a.want(t, owner, "POST", path, putBody("modrinth", "good", ""), 200, "")
	for _, p := range [][2]string{{"modrinth", "client"}, {"modrinth", "old"}, {"curseforge", "closed"}, {"modrinth", "nohash"}, {"modrinth", "escape"}, {"modrinth", "zip"}, {"modrinth", "enemy"}, {"modrinth", "needs"}} {
		a.want(t, owner, "POST", path, putBody(p[0], p[1], ""), 422, "content_unusable")
	}
	a.want(t, owner, "POST", path, putBody("modrinth", "good", "c1"), 422, "invalid_version")
	a.want(t, owner, "POST", path, putBody("modrinth", "nobody", ""), 404, "")
	a.want(t, owner, "POST", path, putBody("elsewhere", "good", ""), 422, "invalid_content")
	a.want(t, owner, "PATCH", path, `{"file":"../server.jar","enabled":false}`, 422, "invalid_file")
	a.want(t, owner, "DELETE", path+"?file=../server.jar", "", 422, "invalid_file")

	// What failed on the node is not written down as installed.
	c.project("modrinth", "damaged", nil, release("damaged", "d1", day, file(obj{"url": "https://cdn.modrinth.com/d.jar", "filename": "d.jar", "sha512": "damaged"})))
	a.want(t, owner, "POST", path, putBody("modrinth", "damaged", ""), 422, "file_error")
	if got := n.folder() + "/" + a.Str(t, "SELECT count(*)::text FROM server_content"); got != "g1.jar/1" {
		t.Fatalf("left behind: %s", got)
	}
}

func TestContentNeedsPermission(t *testing.T) {
	a, c, owner, n, path := contentApp(t)
	c.project("modrinth", "good", nil, release("good", "g1", "2026-01-01T00:00:00Z", nil))
	viewer, stranger := mfaUser(), mfaUser()
	a.invite(t, owner, viewer, "server", strings.Split(path, "/")[3], "viewer")
	for who, status := range map[who]int{viewer: 403, stranger: 404} {
		a.want(t, who, "POST", path, putBody("modrinth", "good", ""), status, "")
		a.want(t, who, "PATCH", path, `{"file":"g1.jar","enabled":false}`, status, "")
		a.want(t, who, "DELETE", path+"?file=g1.jar", "", status, "")
	}
	a.want(t, stranger, "GET", path, "", 404, "")
	a.want(t, stranger, "GET", path+"/updates", "", 404, "")
	if n.folder() != "" {
		t.Fatal("something was installed")
	}
	// A vanilla server loads nothing.
	a.want(t, owner, "DELETE", strings.TrimSuffix(path, "/content"), "", 204, "")
	id := a.want(t, owner, "POST", "/v1/servers", strings.Replace(server(n.id, ""), `"paper"`, `"vanilla"`, 1), 201, "").S("id")
	a.want(t, owner, "GET", "/v1/servers/"+id+"/content", "", 409, "no_content")
}
