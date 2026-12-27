package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func orgMembers(v ...any) string {
	var out []string
	for i := 0; i < len(v); i += 2 {
		out = append(out, fmt.Sprintf(`{"user_id":%q,"role":%q}`, v[i].(who).ID, v[i+1]))
	}
	return `{"members":[` + strings.Join(out, ",") + `]}`
}

// studio makes an organization with one member per role.
func (a app) studio(t *testing.T, slug string) team {
	t.Helper()
	o := team{slug: slug, owner: newUser(), maintainer: newUser(), uploader: newUser(), viewer: newUser()}
	o.id = a.want(t, o.owner, "POST", "/v1/organizations", `{"slug":"`+slug+`","name":"Studio","summary":"We make mods."}`, 201, "").S("id")
	a.want(t, o.owner, "PUT", "/v1/organizations/"+o.id+"/members", orgMembers(
		o.owner, "owner", o.maintainer, "maintainer", o.uploader, "uploader", o.viewer, "viewer"), 200, "")
	for _, c := range []who{o.maintainer, o.uploader, o.viewer} {
		a.want(t, c, "POST", "/v1/organizations/"+o.id+"/members/accept", "", 204, "")
	}
	return o
}

func TestOrganizationRoles(t *testing.T) {
	a := start(t)
	o := a.studio(t, "studio")
	path := "/v1/organizations/" + o.id
	stranger, moderator := newUser(), svctest.NewCaller(auth.RoleModerator)
	people := map[string]who{"nobody": nil, "stranger": stranger, "viewer": o.viewer, "uploader": o.uploader, "maintainer": o.maintainer, "owner": o.owner}
	same := orgMembers(o.owner, "owner", o.maintainer, "maintainer", o.uploader, "uploader", o.viewer, "viewer")
	for name, c := range people {
		status := func(ok int, allowed ...string) int {
			for _, a := range allowed {
				if a == name {
					return ok
				}
			}
			if c == nil {
				return 401
			}
			return 403
		}
		a.want(t, c, "PATCH", path, `{"name":"Studio"}`, status(200, "maintainer", "owner"), "")
		a.want(t, c, "PUT", path+"/members", same, status(200, "owner"), "")
		a.want(t, c, "DELETE", path+"/members/"+o.maintainer.ID.String(), "", func() int {
			if name == "owner" || name == "maintainer" {
				return 204
			}
			return status(0)
		}(), "")
		a.want(t, o.owner, "PUT", path+"/members", same, 200, "")
		a.want(t, o.maintainer, "POST", path+"/members/accept", "", 204, "")
	}
	a.want(t, stranger, "POST", path+"/members/accept", "", 404, "")
	a.want(t, o.maintainer, "DELETE", path, "", 403, "")
	a.want(t, o.owner, "DELETE", path+"/members/"+o.owner.ID.String(), "", 409, "last_owner")
	a.want(t, o.owner, "PUT", path+"/members", orgMembers(o.owner, "viewer"), 409, "last_owner")
	a.want(t, o.owner, "PUT", path+"/members", `{"members":[]}`, 422, "invalid_members")
	for body, code := range map[string]string{
		`{"slug":"studio","name":"x"}`: "slug_taken",
	} {
		a.want(t, o.owner, "POST", "/v1/organizations", body, 409, code)
	}
	a.want(t, o.owner, "POST", "/v1/organizations", `{"slug":"new","name":"x"}`, 422, "invalid_slug")
	a.want(t, o.owner, "POST", "/v1/organizations", `{"slug":"fine","name":""}`, 422, "invalid_name")

	// Who is only invited is seen by owners alone, and has no rights.
	invited := newUser()
	a.want(t, o.owner, "PUT", path+"/members", strings.Replace(same, `]}`, `,`+strings.TrimPrefix(orgMembers(invited, "owner"), `{"members":[`), 1), 200, "")
	for c, want := range map[who]bool{nil: false, o.maintainer: false, o.owner: true} {
		if r := a.want(t, c, "GET", "/v1/organizations/studio", "", 200, ""); strings.Contains(r.Raw, invited.ID.String()) != want {
			t.Errorf("invited is visible = %v, want %v", !want, want)
		}
	}
	a.want(t, invited, "PATCH", path, `{"name":"Mine"}`, 403, "")
	if r := a.want(t, invited, "GET", "/v1/me/organizations", "", 200, ""); !strings.Contains(r.Raw, `"accepted":false`) {
		t.Errorf("invitation = %s", r.Raw)
	}
	a.want(t, invited, "DELETE", path+"/members/"+invited.ID.String(), "", 204, "") // declines
	a.want(t, &moderator, "DELETE", path, "", 204, "")
	a.want(t, nil, "GET", "/v1/organizations/studio", "", 404, "")
}

func TestOrganizationProjects(t *testing.T) {
	a := start(t)
	o, m := a.studio(t, "guild"), a.team(t, "guild-mod")
	in := "/v1/organizations/" + o.id + "/projects/" + m.id
	project := "/v1/projects/" + m.id
	a.want(t, o.maintainer, "GET", project, "", 404, "") // a draft of others

	a.want(t, m.owner, "PUT", in, "", 403, "")      // not in the organization
	a.want(t, o.maintainer, "PUT", in, "", 404, "") // not in the project
	a.want(t, o.owner, "PUT", "/v1/organizations/"+o.id+"/members", orgMembers(o.owner, "owner", o.maintainer, "maintainer",
		o.uploader, "uploader", o.viewer, "viewer", m.owner, "maintainer", m.maintainer, "maintainer", m.viewer, "uploader"), 200, "")
	for _, c := range []who{m.owner, m.maintainer, m.viewer} {
		a.want(t, c, "POST", "/v1/organizations/"+o.id+"/members/accept", "", 204, "")
	}
	a.want(t, m.maintainer, "PUT", in, "", 403, "") // does not own the project
	a.want(t, m.owner, "PUT", in, "", 204, "")
	a.want(t, m.owner, "PUT", in, "", 204, "")

	// Everybody has their role of the organization, or their own if that is higher.
	role := func(c who) string { return a.want(t, c, "GET", project, "", 200, "").S("member_role") }
	for want, c := range map[string]who{"owner": m.owner, "maintainer": o.maintainer, "uploader": m.viewer, "viewer": o.viewer} {
		if got := role(c); got != want {
			t.Errorf("role = %s, want %s", got, want)
		}
	}
	a.want(t, o.maintainer, "PATCH", project, `{"title":"Ours"}`, 200, "")
	a.want(t, o.viewer, "PATCH", project, `{"title":"Mine"}`, 403, "")
	if r := a.want(t, o.viewer, "GET", "/v1/me/projects", "", 200, ""); !strings.Contains(r.Raw, m.id) {
		t.Errorf("my projects = %s", r.Raw)
	}
	if r := a.want(t, o.viewer, "GET", project, "", 200, ""); r.Body["organization"].(map[string]any)["slug"] != "guild" {
		t.Errorf("organization = %v", r.Body["organization"])
	}
	// Money stays with the project's own team.
	if n := a.Str(t, "SELECT count(*)::text FROM project_members WHERE project_id = $1", m.id); n != "4" {
		t.Errorf("%s members of the project", n)
	}

	other := a.studio(t, "rivals")
	a.want(t, m.owner, "DELETE", "/v1/organizations/"+other.id+"/projects/"+m.id, "", 404, "")
	a.want(t, o.maintainer, "DELETE", in, "", 403, "")
	a.want(t, o.owner, "DELETE", in, "", 204, "") // an owner of the organization owns its projects
	a.want(t, o.maintainer, "GET", project, "", 404, "")

	// The last person of a project's own team is gone: it goes to an owner when the organization ends.
	a.want(t, m.owner, "PUT", in, "", 204, "")
	a.Exec(t, "DELETE FROM project_members WHERE project_id = $1", m.id)
	a.want(t, o.owner, "DELETE", "/v1/organizations/"+o.id, "", 204, "")
	if got := role(o.owner); got != "owner" {
		t.Errorf("left alone, role = %s", got)
	}
}

func TestOrganizationPictureAndErasure(t *testing.T) {
	a := start(t)
	o := a.studio(t, "pictured")
	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	may := func(c who) codes.Code {
		_, err := catalogv1.NewCatalogServiceClient(conn).AuthorizeUpload(context.Background(), &catalogv1.AuthorizeUploadRequest{
			UserId: c.ID.String(), Target: &catalogv1.AuthorizeUploadRequest_OrganizationId{OrganizationId: o.id}})
		return status.Code(err)
	}
	if may(o.maintainer) != codes.OK || may(o.uploader) != codes.PermissionDenied || may(newUser()) != codes.PermissionDenied {
		t.Error("the wrong people may change the picture")
	}
	a.publishEvent(t, imageUploaded, map[string]string{"project_id": o.id, "sha512": hashOf("c"), "purpose": "organization_icon"})
	svctest.Eventually(t, "the picture", func() bool {
		return a.want(t, nil, "GET", "/v1/organizations/pictured", "", 200, "").S("icon") == hashOf("c")
	})
	erase := func(c who) {
		tx, err := a.Pool.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := eraseUser(context.Background(), tx, c.ID); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	erase(o.owner)
	if r := a.want(t, o.maintainer, "GET", "/v1/organizations/pictured", "", 200, ""); r.S("member_role") != "owner" || strings.Contains(r.Raw, o.owner.ID.String()) {
		t.Errorf("after the owner = %s", r.Raw)
	}
	for _, c := range []who{o.maintainer, o.uploader, o.viewer} {
		erase(c)
	}
	a.want(t, nil, "GET", "/v1/organizations/pictured", "", 404, "")
}

func TestCreateProjectInOrganization(t *testing.T) {
	a := start(t)
	o := a.studio(t, "forge")
	body := func(slug, organization string) string {
		return `{"slug":"` + slug + `","type":"mod","title":"Made here","summary":"x","license":"MIT","organization_id":"` + organization + `"}`
	}
	for _, c := range []who{newUser(), o.viewer, o.uploader} {
		a.want(t, c, "POST", "/v1/projects", body("made-here", o.id), 403, "")
	}
	token := *o.maintainer
	token.Token, token.Scopes = true, []string{auth.ScopeProjectWrite}
	a.want(t, &token, "POST", "/v1/projects", body("made-here", o.id), 403, "") // tokens do not manage organizations
	a.want(t, o.maintainer, "POST", "/v1/projects", body("made-here", newUser().ID.String()), 404, "")

	// Nothing was left behind by those: the address is still free.
	r := a.want(t, o.maintainer, "POST", "/v1/projects", body("made-here", o.id), 201, "")
	if !strings.Contains(r.Raw, `"slug":"forge"`) {
		t.Errorf("created = %s", r.Raw)
	}
	for want, c := range map[string]who{"owner": o.owner, "uploader": o.uploader, "viewer": o.viewer} {
		if got := a.want(t, c, "GET", "/v1/projects/"+r.S("id"), "", 200, "").S("member_role"); got != want {
			t.Errorf("role = %q, want %q", got, want)
		}
	}
}
