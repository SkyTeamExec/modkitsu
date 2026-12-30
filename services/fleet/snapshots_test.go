package main

import (
	"strings"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func TestSnapshots(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, operator, stranger := mfaUser(), mfaUser(), mfaUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	at := "/v1/servers/" + id + "/snapshots"
	a.want(t, owner, "POST", "/v1/servers/"+id+"/members", `{"user_id":"`+operator.ID.String()+`","role":"operator"}`, 201, "")
	a.want(t, operator, "POST", "/v1/me/server-invitations/"+id+"/accept", "", 204, "")

	a.want(t, stranger, "GET", at, "", 404, "")
	a.want(t, operator, "POST", at, `{"worlds_only":true}`, 202, "")
	if r := a.want(t, owner, "GET", at, "", 200, ""); !strings.Contains(r.Raw, `"name":"20261230-040000-hand"`) || !strings.Contains(r.Raw, `"worlds_only":true`) {
		t.Fatalf("list: %s", r.Raw)
	}
	one := at + "/20261230-040000-hand"
	n.mu.Lock()
	n.files["snapshot 20261230-040000-hand"] = []byte("zip")
	n.mu.Unlock()
	if r := a.want(t, owner, "GET", one+"/content", "", 200, ""); r.Raw != "zip" {
		t.Fatalf("download: %q", r.Raw)
	}
	for _, try := range [][2]string{{"POST", one + "/restore"}, {"DELETE", one}, {"GET", one + "/content"}} {
		a.want(t, operator, try[0], try[1], "", 403, "forbidden")
		a.want(t, stranger, try[0], try[1], "", 404, "")
	}
	a.want(t, owner, "POST", "/v1/servers/"+id+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, owner, id, "running")
	if r := a.want(t, owner, "POST", one+"/restore", "", 422, "snapshot_error"); !strings.Contains(r.Raw, "stop the server first") {
		t.Fatalf("restore while it runs: %s", r.Raw)
	}
	a.want(t, owner, "DELETE", one, "", 204, "")

	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"snapshots":{"every_hours":6,"keep":0,"from":"2026-12-30T04:00:00Z"}}`, 422, "invalid_snapshots")
	a.want(t, operator, "PATCH", "/v1/servers/"+id, `{"snapshots":{"every_hours":6,"keep":5,"from":"2026-12-30T04:00:00Z"}}`, 403, "forbidden")
	r := a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"snapshots":{"every_hours":6,"keep":5,"from":"2026-12-30T04:00:00Z"}}`, 200, "")
	if !strings.Contains(r.Raw, `"every_hours":6`) {
		t.Fatalf("rule: %s", r.Raw)
	}
	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"name":"Taman"}`, 200, "") // and nothing else
	within10s(t, "the node does not know the rule", func() bool {
		told := n.commands(nodeproto.ServerApply)
		return len(told) == 3 && strings.Contains(told[2], `"every_hours":6`)
	})
	if r := a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"snapshots":{"every_hours":0,"keep":5,"from":"2026-12-30T04:00:00Z"}}`, 200, ""); r.Body["snapshots"] != nil {
		t.Fatalf("turned off: %s", r.Raw)
	}
}

func TestEveryLoaderHasSoftware(t *testing.T) {
	c := newCatalogue(fakeUpstream(t))
	for loader, want := range map[string]struct{ build, url, sum string }{
		"folia":    {"3 alpha", "https://example.net/folia.jar", "f0"},
		"purpur":   {"2500", "/v2/purpur/26.4.1/2500/download", ""},
		"leaves":   {"9 default", "/v2/projects/leaves/versions/26.4.1/builds/9/downloads/application", "1e"},
		"quilt":    {"0.30.0", "https://example.net/quilt.jar", "9a"},
		"neoforge": {"26.4.1.6", "/releases/net/neoforged/neoforge/26.4.1.6/neoforge-26.4.1.6-installer.jar", "ab12"},
		"forge":    {"70.0", "/net/minecraftforge/forge/26.4.1-70.0/forge-26.4.1-70.0-installer.jar", "cd34"},
	} {
		got, err := c.resolve(t.Context(), loader, "26.4.1")
		if err != nil {
			t.Errorf("%s: %v", loader, err)
			continue
		}
		if got.Build != want.build || !strings.HasSuffix(got.Jar.URL, want.url) || got.Jar.SHA256+got.Jar.SHA1 != want.sum || got.JavaMajor != 25 {
			t.Errorf("%s: %+v", loader, got)
		}
		if installs := loader == "quilt" || loader == "neoforge" || loader == "forge"; installs != (got.Setup != nil) {
			t.Errorf("%s: setup %+v", loader, got.Setup)
		}
	}
	for _, l := range loaderList {
		versions, err := c.versions(t.Context(), l.ID)
		if err != nil || len(versions) == 0 {
			t.Errorf("%s has no versions: %v", l.ID, err)
		}
		if ext, ok := extensions[l.ID]; ok != (l.Takes != "") || ext.kind != l.Takes {
			t.Errorf("%s takes %q, and content says %q", l.ID, l.Takes, ext.kind)
		}
	}
	// Only a beta exists for this one, and the list says so.
	if v, _ := c.versions(t.Context(), "neoforge"); v[0].ID != "26.4.2" || v[0].Stable || !v[1].Stable {
		t.Errorf("neoforge: %+v", v)
	}
}

// Java 16 only comes as a JDK, and Minecraft 1.17 runs on nothing older.
func TestJavaWithoutARuntimeOfItsOwn(t *testing.T) {
	got, err := newCatalogue(fakeUpstream(t)).jre(t.Context(), 16, "amd64")
	if err != nil || got.URL != "https://example.net/jdk16.tar.gz" {
		t.Fatalf("%+v, %v", got, err)
	}
}
