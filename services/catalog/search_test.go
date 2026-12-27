package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
)

// Search sees public projects only, with the filters of published versions.
func TestSearchDocuments(t *testing.T) {
	a := start(t)
	m := a.team(t, "indexed")
	a.team(t, "still-draft")
	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := catalogv1.NewCatalogServiceClient(conn)
	get := func(id string) (*catalogv1.SearchDocument, codes.Code) {
		d, err := client.GetSearchDocument(context.Background(), &catalogv1.GetSearchDocumentRequest{ProjectId: id})
		return d, status.Code(err)
	}
	list := func(after string, limit int32) []string {
		r, err := client.ListPublicProjects(context.Background(), &catalogv1.ListPublicProjectsRequest{After: after, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		return r.GetIds()
	}
	if _, code := get(m.id); code != codes.NotFound {
		t.Fatalf("draft = %v, want NotFound", code)
	}
	if _, code := get("nope"); code != codes.InvalidArgument {
		t.Fatalf("bad id = %v", code)
	}

	// Two published versions that must not combine, and a draft that must not count.
	for i, v := range []string{
		`{"version_number":"1","channel":"release","side":"client","game_versions":["1.20.1"],"loaders":["forge"]}`,
		`{"version_number":"2","channel":"release","side":"both","game_versions":["1.21.4"],"loaders":["fabric"]}`,
		`{"version_number":"3","channel":"release","side":"server","game_versions":["1.8"],"loaders":["paper"]}`,
	} {
		id := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", v, 201, "").S("id")
		if i < 2 {
			a.Exec(t, "UPDATE versions SET status = 'published', published_at = now() WHERE id = $1", id)
		}
	}
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE id = $1", m.id)

	needed, clashing := a.team(t, "needed"), a.team(t, "clashing")
	for id, kind := range map[string]string{needed.id: "embedded", clashing.id: "incompatible"} {
		a.Exec(t, `INSERT INTO version_dependencies (id, version_id, target_project_id, kind)
			SELECT gen_random_uuid(), id, $2, $3 FROM versions WHERE project_id = $1`, m.id, id, kind)
	}

	d, code := get(m.id)
	if code != codes.OK || d.GetSlug() != "indexed" || d.GetTitle() != "T" || d.GetType() != "mod" || d.GetUpdatedAtUnix() == 0 {
		t.Fatalf("public = %v %v", code, d)
	}
	for name, got := range map[string][2][]string{
		"game_versions": {d.GetGameVersions(), {"1.20.1", "1.21.4"}},
		"loaders":       {d.GetLoaders(), {"fabric", "forge"}},
		"sides":         {d.GetSides(), {"both", "client", "server"}},
		"compat":        {d.GetCompat(), {"1.20.1|forge", "1.21.4|fabric"}},
		"depends_on":    {d.GetDependsOn(), {needed.id}},
	} {
		if !slices.Equal(got[0], got[1]) {
			t.Errorf("%s = %v, want %v", name, got[0], got[1])
		}
	}
	if ids := list("", 10); !slices.Equal(ids, []string{m.id}) || len(list(m.id, 10)) != 0 {
		t.Fatalf("list = %v", ids)
	}
	for _, v := range []string{"unlisted", "hidden"} {
		a.Exec(t, "UPDATE projects SET visibility = $2 WHERE id = $1", m.id, v)
		if _, code := get(m.id); code != codes.NotFound || len(list("", 10)) != 0 {
			t.Fatalf("%s is still visible to search", v)
		}
	}
}

// A public project whose only published version is rejected has nothing to
// show: it leaves the listings and search until a version is published again.
func TestWithoutPublishedVersionNotListed(t *testing.T) {
	a := start(t)
	m := a.team(t, "emptied")
	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := catalogv1.NewCatalogServiceClient(conn)
	listed := func(want bool) {
		t.Helper()
		r, err := client.ListPublicProjects(context.Background(), &catalogv1.ListPublicProjectsRequest{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		_, derr := client.GetSearchDocument(context.Background(), &catalogv1.GetSearchDocumentRequest{ProjectId: m.id})
		web := a.want(t, nil, "GET", "/v1/projects", "", 200, "")
		if slices.Contains(r.GetIds(), m.id) != want || (status.Code(derr) == codes.OK) != want || strings.Contains(web.Raw, m.id) != want {
			t.Fatalf("listed, want %v: ids %v, document %v, list %s", want, r.GetIds(), derr, web.Raw)
		}
	}
	version := a.submitted(t, m, "1.0.0", hashOf("a"), true)
	status := "SELECT status FROM versions WHERE id = $1"
	a.decision(t, m.id, version, "approved", "clean", hashOf("a"))
	a.awaitValue(t, "published", status, version)
	a.want(t, m.owner, "PATCH", "/v1/projects/"+m.id, `{"visibility":"public"}`, 200, "")
	listed(true)
	changes := "SELECT count(*)::text FROM outbox WHERE subject = $1"
	before := a.Str(t, changes, projectChanged)
	a.decision(t, m.id, version, "rejected", "clean", hashOf("a"))
	a.awaitValue(t, "rejected", status, version)
	listed(false)
	if a.Str(t, changes, projectChanged) == before {
		t.Error("search was not told")
	}
	a.decision(t, m.id, version, "approved", "clean", hashOf("a"))
	a.awaitValue(t, "published", status, version)
	listed(true)
}
