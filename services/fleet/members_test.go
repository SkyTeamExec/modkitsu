package main

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// invite gives c a role on a server or node and accepts it.
func (a app) invite(t *testing.T, owner, c who, scope, id, role string) {
	t.Helper()
	a.want(t, owner, "POST", "/v1/"+scope+"s/"+id+"/members", `{"user_id":"`+c.ID.String()+`","role":"`+role+`"}`, 201, "")
	a.want(t, c, "POST", "/v1/me/server-invitations/"+id+"/accept", "", 204, "")
}

func TestPermissionMatrix(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, admin, operator, viewer, stranger := mfaUser(), mfaUser(), mfaUser(), mfaUser(), mfaUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	path := "/v1/servers/" + id

	// An invitation gives nothing until it is accepted.
	a.want(t, owner, "POST", path+"/members", `{"user_id":"`+admin.ID.String()+`","role":"admin"}`, 201, "")
	a.want(t, admin, "GET", path, "", 404, "")
	if r := a.want(t, admin, "GET", "/v1/me/server-invitations", "", 200, ""); !strings.Contains(r.Raw, "Kebun") {
		t.Fatalf("invitations: %s", r.Raw)
	}
	a.want(t, admin, "POST", "/v1/me/server-invitations/"+id+"/accept", "", 204, "")
	a.invite(t, owner, operator, "server", id, "operator")
	a.invite(t, owner, viewer, "server", id, "viewer")

	a.want(t, owner, "POST", path+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, owner, id, "running")

	// yes per role: admin, operator, viewer. A stranger sees nothing at all.
	for _, c := range []struct {
		method, url, body string
		status            int
		may               [3]bool
	}{
		{"GET", path, "", 200, [3]bool{true, true, true}},
		{"POST", path + "/console", `{"line":"list"}`, 202, [3]bool{true, true, false}},
		{"POST", path + "/power", `{"action":"restart"}`, 202, [3]bool{true, true, false}},
		{"GET", path + "/files", "", 200, [3]bool{true, true, false}},
		{"POST", path + "/files", `{"op":"mkdir","path":"x"}`, 204, [3]bool{true, false, false}},
		{"PUT", path + "/files/content?path=x/a", "a", 204, [3]bool{true, false, false}},
		{"PATCH", path, `{"name":"Kebun"}`, 200, [3]bool{true, false, false}},
		{"GET", path + "/members", "", 200, [3]bool{true, false, false}},
		{"DELETE", path, "", 204, [3]bool{false, false, false}},
	} {
		a.want(t, stranger, c.method, c.url, c.body, 404, "")
		for i, who := range []who{admin, operator, viewer} {
			want, code := c.status, ""
			if !c.may[i] {
				want, code = 403, "forbidden"
			}
			a.want(t, who, c.method, c.url, c.body, want, code)
		}
		a.waitStatus(t, owner, id, "running")
	}
	if status := func() int { _, s, stop := a.follow(t, viewer, id); stop(); return s }(); status != 200 {
		t.Fatalf("a viewer cannot read the console: %d", status)
	}

	// An admin manages only those below, and never themselves upwards.
	other := mfaUser()
	a.want(t, admin, "POST", path+"/members", `{"user_id":"`+other.ID.String()+`","role":"admin"}`, 403, "forbidden")
	a.want(t, admin, "POST", path+"/members", `{"user_id":"`+other.ID.String()+`","role":"operator","granted":["startup.custom"]}`, 403, "forbidden")
	a.want(t, admin, "DELETE", path+"/members/"+admin.ID.String(), "", 204, "") // leaving is always allowed
	a.invite(t, owner, admin, "server", id, "admin")
	a.want(t, admin, "PATCH", path+"/members/"+viewer.ID.String(), `{"role":"operator"}`, 204, "")
	a.want(t, owner, "POST", path+"/members", `{"user_id":"`+owner.ID.String()+`","role":"viewer"}`, 422, "invalid_member")
	a.want(t, owner, "POST", path+"/members", `{"user_id":"`+uuid.NewString()+`","role":"king"}`, 422, "invalid_member")
	plain := *owner
	plain.MFA = false
	a.want(t, &plain, "DELETE", path+"/members/"+viewer.ID.String(), "", 403, "mfa_required")

	// One permission given or taken from one person.
	a.want(t, owner, "PATCH", path+"/members/"+viewer.ID.String(), `{"role":"viewer","granted":["power"],"revoked":["console.read"]}`, 204, "")
	a.want(t, viewer, "POST", path+"/power", `{"action":"restart"}`, 202, "")
	if _, status, stop := a.follow(t, viewer, id); status != 403 {
		stop()
		t.Fatalf("revoked console.read still reads: %d", status)
	}

	// Losing access closes an open console at once.
	lines, status, _ := a.follow(t, operator, id)
	if status != 200 {
		t.Fatalf("console: %d", status)
	}
	next(t, lines)
	a.want(t, owner, "DELETE", path+"/members/"+operator.ID.String(), "", 204, "")
	for got := ""; got != "<closed>"; got = next(t, lines) {
	}
	a.want(t, operator, "GET", path, "", 404, "")

	// A role on the node is a role on each of its servers.
	helper := mfaUser()
	a.want(t, admin, "POST", "/v1/nodes/"+n.id.String()+"/members", `{"user_id":"`+helper.ID.String()+`","role":"operator"}`, 404, "")
	a.invite(t, owner, helper, "node", n.id.String(), "operator")
	a.want(t, helper, "GET", path, "", 200, "")
	if r := a.want(t, helper, "GET", "/v1/servers", "", 200, ""); !strings.Contains(r.Raw, id) {
		t.Fatalf("shared servers are not listed: %s", r.Raw)
	}
}
