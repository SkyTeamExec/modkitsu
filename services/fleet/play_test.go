package main

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func pageBody(public, more string) string {
	return `{"public":` + public + `,"title":"Kebun Rubah","description":"Survival for everybody"` + more + `}`
}

func TestPublicServers(t *testing.T) {
	a := start(t)
	owner, friend, stranger, admin := mfaUser(), newUser(), newUser(), newAdmin()
	a.want(t, nil, "GET", "/v1/play", "", 404, "")
	a.open(t)
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	path := "/v1/servers/" + id
	a.invite(t, owner, friend, "server", id, "player")
	page := a.want(t, owner, "GET", path+"/page", "", 200, "")
	code := page.S("code")
	if len(code) != 12 || page.S("title") != "Kebun" {
		t.Fatalf("before anything was filled in: %s", page.Raw)
	}
	listed := func(query string) int {
		t.Helper()
		return len(a.want(t, nil, "GET", "/v1/play"+query, "", 200, "").Body["items"].([]any))
	}

	// Its people decide what it says, and it must say something.
	a.want(t, friend, "PUT", path+"/page", pageBody("true", ""), 403, "")
	a.want(t, stranger, "PUT", path+"/page", pageBody("true", ""), 404, "")
	a.want(t, owner, "PUT", path+"/page", `{"public":true,"title":"","description":"x"}`, 422, "invalid_title")
	a.want(t, owner, "PUT", path+"/page", `{"public":true,"title":"x","description":" "}`, 422, "invalid_description")
	a.want(t, owner, "PUT", path+"/page", pageBody("true", ""), 422, "address_required")
	for more, problem := range map[string]string{
		`"address":"10.0.0.1:99999"`:                    "invalid_address",
		`"discord":"https://discord.example/abc"`:       "invalid_discord",
		`"website":"javascript:alert(1)"`:               "invalid_website",
		`"website":"https://a@example.net"`:             "invalid_website",
		`"links":["https://ok.example.net","http://x"]`: "invalid_links",
	} {
		a.want(t, owner, "PUT", path+"/page", pageBody("false", ","+more), 422, problem)
	}
	whole := `,"address":"Play.Example.net:25565","discord":"https://discord.gg/kebun","website":"https://example.net","links":["https://youtube.com/@kebun"]`

	// A private one: whoever has the code sees it, and only its people see where it is and may join.
	a.want(t, owner, "PUT", path+"/page", pageBody("false", whole), 200, "")
	n.mu.Lock()
	n.in = &nodeproto.Players{Online: 2, Most: 20, Names: []string{"Momiji", "§aVisit us"}}
	n.mu.Unlock()
	a.want(t, owner, "POST", path+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, owner, id, "running")
	look := func(c who) map[string]any {
		t.Helper()
		return a.want(t, c, "GET", "/v1/play/"+code, "", 200, "").Body
	}
	within10s(t, "nobody saw the players", func() bool { return look(nil)["players"] == float64(2) })
	if p := look(nil); p["may_join"] != false || p["address"] != "" || p["title"] != "Kebun Rubah" || p["running"] != true || p["since"] != "2026-12-31T08:00:00Z" {
		t.Fatalf("a private server for a stranger: %v", p)
	} else if names := p["player_names"].([]any); len(names) != 1 || names[0] != "Momiji" {
		t.Fatalf("names: %v", names)
	}
	if p := look(friend); p["may_join"] != true || p["address"] != "play.example.net" {
		t.Fatalf("a private server for a member: %v", p)
	}
	if listed("") != 0 {
		t.Fatal("a private server is on the list")
	}
	a.want(t, nil, "GET", "/v1/play/"+strings.Repeat("0", 12), "", 404, "")

	// A public one is on the list while it runs.
	a.want(t, owner, "PUT", path+"/page", pageBody("true", whole), 200, "")
	if p := look(stranger); p["may_join"] != true || p["address"] != "play.example.net" {
		t.Fatalf("a public server: %v", p)
	}
	if listed("") != 1 || listed("?q=RUBAH") != 1 || listed("?q=nothing") != 0 || listed("?accounts=any") != 1 || listed("?accounts=microsoft") != 0 {
		t.Fatal("the list or its filters are wrong")
	}
	a.want(t, nil, "GET", "/v1/play?accounts=x", "", 422, "invalid_filter")
	a.want(t, owner, "PATCH", "/v1/admin/fleet/servers/"+id, `{"hidden":true}`, 403, "")
	a.want(t, admin, "PATCH", "/v1/admin/fleet/servers/"+id, `{"hidden":true}`, 204, "")
	if listed("") != 0 || look(stranger)["may_join"] != false {
		t.Fatal("an admin could not take it off the list")
	}
	a.want(t, admin, "PATCH", "/v1/admin/fleet/servers/"+id, `{"hidden":false}`, 204, "")

	// Pictures.
	var raw bytes.Buffer
	_ = png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 640, 480)))
	a.want(t, friend, "PUT", path+"/pictures/icon", raw.String(), 403, "")
	a.want(t, owner, "PUT", path+"/pictures/icon", "<svg/>", 422, "invalid_image")
	a.want(t, owner, "PUT", path+"/pictures/cape", raw.String(), 404, "")
	icon := a.want(t, owner, "PUT", path+"/pictures/icon", raw.String(), 200, "").S("icon")
	a.want(t, nil, "GET", icon, "", 200, "")
	a.want(t, owner, "DELETE", path+"/pictures/icon", "", 200, "")
	a.want(t, nil, "GET", icon, "", 404, "")
	if look(nil)["icon"] != "" {
		t.Fatal("a picture that was removed is still named")
	}

	// A new code ends the old link.
	fresh := a.want(t, owner, "POST", path+"/page/code", "", 200, "").S("code")
	a.want(t, nil, "GET", "/v1/play/"+code, "", 404, "")
	a.want(t, nil, "GET", "/v1/play/"+fresh, "", 200, "")

	a.want(t, owner, "POST", path+"/power", `{"action":"stop"}`, 202, "")
	a.waitStatus(t, owner, id, "stopped")
	if listed("") != 0 {
		t.Fatal("a stopped server is on the list")
	}
}

func TestAnybodyJoinsAPublicServer(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, stranger := mfaUser(), newUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, `,"relay":true`), 201, "").S("id")
	a.want(t, stranger, "POST", "/v1/servers/"+id+"/relay-ticket", "", 404, "")
	a.want(t, owner, "PUT", "/v1/servers/"+id+"/page", pageBody("true", ""), 200, "")
	// No relay runs in this test: being told so is past the question who may.
	a.want(t, stranger, "POST", "/v1/servers/"+id+"/relay-ticket", "", 409, "not_connected")
	a.want(t, stranger, "GET", "/v1/servers/"+id, "", 404, "")
}

func TestModsOfAServer(t *testing.T) {
	c := newContent(t)
	a := startWith(t, func(s *settings) { s.PublicURL, s.CatalogURL, s.SearchURL = "https://site.example", c.URL, c.URL })
	a.open(t)
	owner, friend, stranger := mfaUser(), newUser(), newUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", strings.Replace(server(n.id, ""), "paper", "fabric", 1), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	a.invite(t, owner, friend, "server", id, "player")
	code := a.want(t, owner, "GET", "/v1/servers/"+id+"/page", "", 200, "").S("code")

	sum := func(c string) string { return strings.Repeat(c, 128) }
	ours := uuid.NewString()
	n.mu.Lock()
	n.mods = []nodeproto.FileSum{{Name: "ours.jar", SHA512: sum("a")}, {Name: "theirs.jar", SHA512: sum("b")}, {Name: "closed.jar", SHA512: sum("c"), Fingerprint: 7}, {Name: "strange.jar", Size: 5, SHA512: sum("d")}}
	// Only for the players: one that no site has, one for servers all the same, and one that is in both folders.
	n.forAll = []nodeproto.FileSum{{Name: "shader.jar", Size: 4, SHA512: sum("f")}, {Name: "ours-too.jar", SHA512: sum("0")}, {Name: "theirs.jar", SHA512: sum("b")}}
	n.files["client-mods/shader.jar"] = []byte("glow")
	n.files["mods/strange.jar"], n.files["mods/theirs.jar"] = []byte("bytes"), []byte("x")
	n.mu.Unlock()
	c.mu.Lock()
	c.says["/v1/files/lookup"] = obj{"items": []obj{{"sha512": sum("0"), "project_id": ours, "version_id": "v0", "version_number": "0.9", "side": "server"}, {"sha512": sum("a"), "project_id": ours, "version_id": "v1", "version_number": "1.0", "side": "server"}}}
	c.says["/v1/projects/"+ours] = obj{"id": ours, "slug": "ours", "title": "Ours"}
	c.says["/v1/content/lookup"] = obj{"items": []obj{
		{"source": "modrinth", "sha512": sum("b"), "project": obj{"id": "p", "title": "Theirs", "client_side": "required"},
			"version": obj{"id": "v2", "files": []obj{{"url": "https://cdn.modrinth.com/b.jar", "sha512": sum("b")}}}},
		{"source": "curseforge", "sha512": sum("c"), "project": obj{"id": "39", "title": "Closed"}, "version": obj{"id": "7", "files": []obj{{"url": "", "filename": "closed.jar"}}}}}}
	c.mu.Unlock()

	r := a.want(t, nil, "GET", "/v1/play/"+code+"/mods", "", 200, "")
	got := map[string]map[string]any{}
	for _, m := range r.Body["items"].([]any) {
		got[m.(map[string]any)["file"].(string)] = m.(map[string]any)
	}
	if m := got["ours.jar"]; m["source"] != "modkitsu" || m["client_side"] != "unsupported" || m["url"] != "https://site.example/v1/versions/v1/download?sha512="+sum("a") {
		t.Errorf("ours: %v", m)
	}
	if m := got["theirs.jar"]; m["source"] != "modrinth" || m["url"] != "https://cdn.modrinth.com/b.jar" || m["title"] != "Theirs" {
		t.Errorf("theirs: %v", m)
	}
	if m := got["closed.jar"]; m["source"] != "curseforge" || m["url"] != "" {
		t.Errorf("closed: %v", m)
	}
	if m := got["strange.jar"]; m["source"] != "" || m["url"] != "" || m["size"] != float64(5) {
		t.Errorf("strange: %v", m)
	}

	if m := got["shader.jar"]; m["client_only"] != true || got["strange.jar"]["client_only"] != false {
		t.Errorf("shader: %v", m)
	}
	if m := got["ours-too.jar"]; m["client_only"] != true || m["client_side"] != "optional" {
		t.Errorf("ours-too: %v", m)
	}
	if len(got) != 6 || len(r.Body["items"].([]any)) != 6 || got["theirs.jar"]["client_only"] != false {
		t.Errorf("list: %s", r.Raw)
	}

	// Only a file that no site has comes from the server, and only to those who may join.
	at := func(c string) string { return "/v1/play/" + code + "/mods/" + sum(c) + "/content" }
	a.want(t, nil, "GET", at("d"), "", 401, "")
	a.want(t, stranger, "GET", at("d"), "", 403, "")
	if r := a.want(t, friend, "GET", at("d"), "", 200, ""); r.Raw != "bytes" {
		t.Errorf("downloaded %q", r.Raw)
	}
	if r := a.want(t, friend, "GET", at("f"), "", 200, ""); r.Raw != "glow" {
		t.Errorf("downloaded %q", r.Raw)
	}
	a.want(t, friend, "GET", at("b"), "", 404, "")
	a.want(t, friend, "GET", at("e"), "", 404, "")
}
