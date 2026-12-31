package main

import (
	"strings"
	"testing"
)

func TestAskToJoin(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, admin, viewer := mfaUser(), mfaUser(), mfaUser()
	asker, other, invited := newUser(), newUser(), newUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	path := "/v1/servers/" + id
	a.invite(t, owner, admin, "server", id, "admin")
	a.invite(t, owner, viewer, "node", n.id.String(), "viewer")
	code := a.want(t, owner, "GET", path+"/page", "", 200, "").S("code")
	play := "/v1/play/" + code
	state := func(c who) string {
		t.Helper()
		return a.want(t, c, "GET", play, "", 200, "").S("asked")
	}
	told := func(what string) string {
		return a.Str(t, `SELECT coalesce(string_agg(payload->'data'->>'user_ids', ' '), '') FROM outbox WHERE payload->'data'->>'alert' = '`+what+`'`)
	}

	a.want(t, nil, "POST", play+"/request", "", 401, "")
	a.want(t, asker, "POST", "/v1/play/"+strings.Repeat("0", 12)+"/request", "", 404, "")
	a.want(t, owner, "POST", play+"/request", "", 409, "may_join")
	a.want(t, viewer, "POST", play+"/request", "", 409, "may_join")
	a.want(t, owner, "POST", path+"/members", `{"user_id":"`+invited.ID.String()+`","role":"player"}`, 201, "")
	a.want(t, invited, "POST", play+"/request", "", 409, "already_invited")
	if state(nil) != "" || state(asker) != "" || state(invited) != "invited" {
		t.Fatal("where they stand is wrong before anybody asked")
	}

	a.want(t, asker, "POST", play+"/request", "", 201, "")
	a.want(t, asker, "POST", play+"/request", "", 409, "already_asked")
	a.want(t, other, "POST", play+"/request", "", 201, "")
	if state(asker) != "pending" || a.want(t, asker, "GET", play, "", 200, "").Body["may_join"] != false {
		t.Fatal("asking alone opened the server, or is not shown")
	}
	if to := told("join_request"); !strings.Contains(to, owner.ID.String()) || !strings.Contains(to, admin.ID.String()) || strings.Contains(to, viewer.ID.String()) {
		t.Fatalf("told: %s", to)
	}

	// Only those who take care of the members see and answer.
	requests := path + "/requests"
	for _, c := range []who{asker, other} {
		a.want(t, c, "GET", requests, "", 404, "")
		a.want(t, c, "POST", requests+"/"+c.ID.String(), "", 404, "")
	}
	a.want(t, viewer, "GET", requests, "", 403, "")
	a.want(t, viewer, "POST", requests+"/"+asker.ID.String(), "", 403, "")
	if got := a.want(t, admin, "GET", requests, "", 200, "").Body["items"].([]any); len(got) != 2 {
		t.Fatalf("requests: %v", got)
	}
	weak := *owner
	weak.MFA = false
	a.want(t, &weak, "POST", requests+"/"+asker.ID.String(), "", 403, "mfa_required")

	a.want(t, admin, "POST", requests+"/"+asker.ID.String(), "", 204, "")
	a.want(t, admin, "POST", requests+"/"+asker.ID.String(), "", 404, "")
	if a.want(t, asker, "GET", play, "", 200, "").Body["may_join"] != true || told("join_accepted") == "" {
		t.Fatal("whoever was accepted cannot join, or was not told")
	}
	if r := a.want(t, asker, "GET", path, "", 200, ""); strings.Contains(r.Raw, "console.read") {
		t.Fatalf("accepted as more than a player: %s", r.Raw)
	}

	// A no holds for a week.
	a.want(t, owner, "DELETE", requests+"/"+other.ID.String(), "", 204, "")
	if state(other) != "declined" {
		t.Fatal("the answer is not shown")
	}
	a.want(t, other, "POST", play+"/request", "", 409, "declined")
	a.Exec(t, "UPDATE join_requests SET declined_at = now() - interval '8 days'")
	a.want(t, other, "POST", play+"/request", "", 201, "")

	a.Publish(t, "identity.user.deleted.v1", map[string]any{"user_id": other.ID})
	within10s(t, "the request of a deleted account stays", func() bool { return a.Str(t, "SELECT count(*)::text FROM join_requests") == "0" })
}
