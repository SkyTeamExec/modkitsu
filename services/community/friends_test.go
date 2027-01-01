package main

import (
	"testing"
)

func TestFriends(t *testing.T) {
	a := start(t)
	me, you, other := newUser(), newUser(), newUser()
	with := func(c who) string { return "/v1/me/friends/" + c.ID.String() }
	// what c sees of the only person in their list.
	sees := func(c who) map[string]any {
		t.Helper()
		items := a.want(t, c, "GET", "/v1/me/friends", "", 200, "").Body["items"].([]any)
		if len(items) == 0 {
			return nil
		}
		return items[0].(map[string]any)
	}
	a.want(t, nil, "GET", "/v1/me/friends", "", 401, "")
	a.want(t, me, "PUT", with(me), "", 422, "invalid_friend")

	a.want(t, me, "PUT", with(you), "", 204, "")
	a.want(t, me, "PUT", with(you), "", 204, "") // twice is once
	// The asked one is told, once.
	const told = "SELECT count(*)::text || ' ' || coalesce(max(payload->'data'->>'to_id'), '') FROM outbox WHERE subject = $1"
	if got := a.Str(t, told, friendAsked); got != "1 "+you.ID.String() {
		t.Fatalf("outbox: %s", got)
	}
	a.want(t, you, "PUT", "/v1/me/presence", `{"playing":"Skyblock","code":"ABCD2345"}`, 204, "")
	if x := sees(me); x["user_id"] != you.ID.String() || x["state"] != "asked" || x["online"] != false || x["playing"] != "" {
		t.Fatalf("before an answer: %v", x)
	}
	if x := sees(you); x["state"] != "asks" {
		t.Fatalf("asked: %v", x)
	}
	// Asking back is saying yes.
	a.want(t, you, "PUT", with(me), "", 204, "")
	if x := sees(me); x["state"] != "friend" || x["online"] != true || x["playing"] != "Skyblock" || x["code"] != "ABCD2345" {
		t.Fatalf("friends: %v", x)
	}
	if x := sees(other); x != nil {
		t.Fatalf("a stranger sees: %v", x)
	}
	a.want(t, you, "PUT", "/v1/me/presence", `{"playing":"x","code":"not a code"}`, 422, "invalid_presence")
	a.want(t, you, "DELETE", "/v1/me/presence", "", 204, "")
	if x := sees(me); x["online"] != false || x["playing"] != "" || x["code"] != "" {
		t.Fatalf("gone: %v", x)
	}
	a.want(t, you, "DELETE", with(me), "", 204, "")
	if x := sees(me); x != nil {
		t.Fatalf("removed: %v", x)
	}
}
