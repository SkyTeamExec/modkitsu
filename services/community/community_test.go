package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// fakeCatalog knows one project per visibility, named by it.
type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	maintainer uuid.UUID
}

var projects = map[string]string{
	uuid.NewString(): "public", uuid.NewString(): "unlisted", uuid.NewString(): "draft", uuid.NewString(): "hidden",
}

func projectWith(visibility string) string {
	for id, v := range projects {
		if v == visibility {
			return id
		}
	}
	panic(visibility)
}

func (f fakeCatalog) GetProjectAccess(_ context.Context, r *catalogv1.GetProjectAccessRequest) (*catalogv1.ProjectAccess, error) {
	v, ok := projects[r.ProjectId]
	if !ok {
		return nil, status.Error(codes.NotFound, "no")
	}
	out := &catalogv1.ProjectAccess{Visibility: v, Slug: v, Title: v}
	if r.UserId == f.maintainer.String() {
		out.Role = "maintainer"
	}
	return out, nil
}

type app struct {
	svctest.Running
	maintainer *svctest.Caller
}

func start(t *testing.T) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	m := svctest.NewCaller(auth.RoleUser)
	catalog := svctest.GRPC(t, func(s *grpc.Server) { catalogv1.RegisterCatalogServiceServer(s, fakeCatalog{maintainer: m.ID}) })
	def, err := newService(settings{
		Env:         auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		CatalogAddr: catalog,
	})
	if err != nil {
		t.Fatal(err)
	}
	return app{svctest.Service(t, def), &m}
}

type who = *svctest.Caller

func newUser() who { c := svctest.NewCaller(auth.RoleUser); return &c }

func (a app) want(t *testing.T, c who, method, path, body string, status int, code string, header ...string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code, header...)
}

func (a app) followers(t *testing.T, project, after string, limit int32) []string {
	t.Helper()
	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	r, err := communityv1.NewCommunityServiceClient(conn).ListFollowers(context.Background(),
		&communityv1.ListFollowersRequest{ProjectId: project, After: after, Limit: limit})
	if err != nil {
		t.Fatal(err)
	}
	return r.UserIds
}

func TestFollow(t *testing.T) {
	a := start(t)
	one, two := newUser(), newUser()
	public := "/v1/projects/" + projectWith("public") + "/follow"
	a.want(t, nil, "PUT", public, "", 401, "")
	for _, hidden := range []string{projectWith("draft"), projectWith("hidden"), uuid.NewString(), "nope"} {
		a.want(t, one, "PUT", "/v1/projects/"+hidden+"/follow", "", 404, "")
		a.want(t, a.maintainer, "PUT", "/v1/projects/"+hidden+"/follow", "", 404, "")
	}
	a.want(t, one, "PUT", public, "", 204, "")
	a.want(t, one, "PUT", public, "", 204, "")
	a.want(t, two, "PUT", public, "", 204, "")
	a.want(t, one, "PUT", "/v1/projects/"+projectWith("unlisted")+"/follow", "", 204, "")
	if r := a.want(t, one, "GET", public, "", 200, ""); r.Body["following"] != true {
		t.Fatalf("follow state: %s", r.Raw)
	}
	r := a.want(t, one, "GET", "/v1/me/follows?limit=1", "", 200, "")
	r2 := a.want(t, one, "GET", "/v1/me/follows?limit=1&cursor="+r.S("next_cursor"), "", 200, "")
	if r.S("next_cursor") == "" || r2.S("next_cursor") != "" || r.Raw == r2.Raw {
		t.Fatalf("pages: %s %s", r.Raw, r2.Raw)
	}

	first := a.followers(t, projectWith("public"), "", 1)
	second := a.followers(t, projectWith("public"), first[0], 10)
	if len(first) != 1 || len(second) != 1 || first[0] == second[0] {
		t.Fatalf("followers: %v %v", first, second)
	}

	a.want(t, one, "DELETE", public, "", 204, "")
	a.want(t, one, "DELETE", public, "", 204, "")
	// Unfollowing works whatever became of the project.
	a.want(t, one, "DELETE", "/v1/projects/"+projectWith("hidden")+"/follow", "", 204, "")
	if r := a.want(t, one, "GET", public, "", 200, ""); r.Body["following"] != false {
		t.Fatalf("follow state: %s", r.Raw)
	}
}

func TestComments(t *testing.T) {
	a := start(t)
	author, other := newUser(), newUser()
	moderator := svctest.NewCaller(auth.RoleModerator)
	path := "/v1/projects/" + projectWith("public") + "/comments"

	a.want(t, nil, "POST", path, `{"body_md":"x"}`, 401, "")
	for _, hidden := range []string{projectWith("draft"), projectWith("hidden")} {
		a.want(t, other, "POST", "/v1/projects/"+hidden+"/comments", `{"body_md":"x"}`, 404, "")
		a.want(t, nil, "GET", "/v1/projects/"+hidden+"/comments", "", 404, "")
	}
	for _, body := range []string{`{"body_md":""}`, `{"body_md":"  "}`, `{"body_md":"a\u0000"}`, `{"body_md":"` + strings.Repeat("a", 10001) + `"}`} {
		a.want(t, author, "POST", path, body, 422, "invalid_body")
	}

	made := a.want(t, author, "POST", path, `{"body_md":"**hello**"}`, 201, "", "Idempotency-Key", "k1")
	replay := a.want(t, author, "POST", path, `{"body_md":"**hello**"}`, 200, "", "Idempotency-Key", "k1")
	if made.S("id") != replay.S("id") || made.S("author_id") != author.ID.String() {
		t.Fatalf("created %s, replayed %s", made.Raw, replay.Raw)
	}
	if got := a.Str(t, "SELECT count(*)::text || ' ' || max(payload->'data'->>'comment_id') FROM outbox WHERE subject = $1", commentCreated); got != "1 "+made.S("id") {
		t.Fatalf("events: %s", got)
	}
	ids := []string{made.S("id")}
	for i := range 2 {
		ids = append(ids, a.want(t, author, "POST", path, fmt.Sprintf(`{"body_md":"more %d"}`, i), 201, "").S("id"))
	}

	// Newest first, in pages, readable without an account.
	r := a.want(t, nil, "GET", path+"?limit=2", "", 200, "")
	if strings.Index(r.Raw, ids[2]) > strings.Index(r.Raw, ids[1]) || strings.Contains(r.Raw, ids[0]) {
		t.Fatalf("first page: %s", r.Raw)
	}
	if r = a.want(t, nil, "GET", path+"?limit=2&cursor="+r.S("next_cursor"), "", 200, ""); !strings.Contains(r.Raw, ids[0]) {
		t.Fatalf("second page: %s", r.Raw)
	}

	// The author, a maintainer of the project and a moderator may remove; others not.
	a.want(t, nil, "DELETE", "/v1/comments/"+ids[0], "", 401, "")
	a.want(t, other, "DELETE", "/v1/comments/"+ids[0], "", 403, "")
	a.want(t, author, "DELETE", "/v1/comments/"+ids[0], "", 204, "")
	a.want(t, a.maintainer, "DELETE", "/v1/comments/"+ids[1], "", 204, "")
	a.want(t, &moderator, "DELETE", "/v1/comments/"+ids[2], "", 204, "")
	a.want(t, author, "DELETE", "/v1/comments/"+ids[0], "", 404, "")
	if r := a.want(t, nil, "GET", path, "", 200, ""); strings.Contains(r.Raw, "more") || strings.Contains(r.Raw, "hello") {
		t.Fatalf("removed comments still shown: %s", r.Raw)
	}
	// Kept, with who removed them; the moderator's action is on record.
	if got := a.Str(t, "SELECT count(*)::text FROM comments WHERE deleted_at IS NOT NULL AND deleted_by IS NOT NULL"); got != "3" {
		t.Fatalf("soft deleted: %s", got)
	}
	if got := a.Str(t, "SELECT string_agg(actor_id::text || ' ' || action, ',') FROM audit_log"); got != moderator.ID.String()+" comment.remove" {
		t.Fatalf("audit: %s", got)
	}
	svctest.AppendOnly(t, a.App, "audit_log")

	spammer := newUser()
	for range commentsPerMinute {
		a.want(t, spammer, "POST", path, `{"body_md":"x"}`, 201, "")
	}
	a.want(t, spammer, "POST", path, `{"body_md":"x"}`, 429, "rate_limited")
}

func TestDeletedAccountIsErased(t *testing.T) {
	a := start(t)
	leaver, stayer := newUser(), newUser()
	base := "/v1/projects/" + projectWith("public")
	for _, c := range []who{leaver, stayer} {
		a.want(t, c, "PUT", base+"/follow", "", 204, "")
		a.want(t, c, "POST", base+"/comments", `{"body_md":"hi"}`, 201, "", "Idempotency-Key", "k")
	}
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": leaver.ID})
	count := func() string {
		return a.Str(t, `SELECT ((SELECT count(*) FROM follows WHERE user_id = $1) + (SELECT count(*) FROM comments WHERE author_id = $1)
			+ (SELECT count(*) FROM idempotency_keys WHERE user_id = $1))::text`, leaver.ID)
	}
	svctest.Eventually(t, "erasure", func() bool { return count() == "0" })
	if got := a.Str(t, "SELECT (SELECT count(*) FROM follows)::text || (SELECT count(*) FROM comments)::text"); got != "11" {
		t.Fatalf("others lost data: %s", got)
	}
	// A request still on its way does not bring anything back.
	a.want(t, leaver, "PUT", base+"/follow", "", 404, "")
	a.want(t, leaver, "POST", base+"/comments", `{"body_md":"late"}`, 404, "")
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}
