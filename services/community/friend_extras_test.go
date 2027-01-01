package main

import (
	"testing"
)

func TestFriendExtras(t *testing.T) {
	a := start(t)
	me, you, mutual := newUser(), newUser(), newUser()
	with := func(c who) string { return "/v1/me/friends/" + c.ID.String() }
	block := func(c who) string { return "/v1/me/blocks/" + c.ID.String() }
	// what c sees of the person with this state, or nothing.
	sees := func(c who, other who) map[string]any {
		t.Helper()
		for _, it := range a.want(t, c, "GET", "/v1/me/friends", "", 200, "").Body["items"].([]any) {
			if x := it.(map[string]any); x["user_id"] == other.ID.String() {
				return x
			}
		}
		return nil
	}
	count := func(query string, args ...any) string { t.Helper(); return a.Str(t, query, args...) }

	// Who asks for nobody is not asked.
	a.want(t, you, "PUT", "/v1/me/friend-settings", `{"requests":"nobody"}`, 204, "")
	a.want(t, me, "PUT", with(you), "", 403, "not_accepting")
	a.want(t, you, "PUT", "/v1/me/friend-settings", `{"requests":"friends_of_friends"}`, 204, "")
	a.want(t, me, "PUT", with(you), "", 403, "not_accepting")
	for _, x := range [][2]who{{me, mutual}, {mutual, me}, {you, mutual}, {mutual, you}} {
		a.want(t, x[0], "PUT", with(x[1]), "", 204, "")
	}
	a.want(t, me, "PUT", with(you), "", 204, "")
	if x := a.want(t, you, "GET", "/v1/me/friend-settings", "", 200, ""); x.S("requests") != "friends_of_friends" {
		t.Fatalf("settings: %s", x.Raw)
	}
	a.want(t, you, "PUT", "/v1/me/friend-settings", `{"requests":"sometimes"}`, 422, "invalid_requests")

	// An answer, whichever it is, is told, so that the notice of the request goes.
	a.want(t, you, "DELETE", with(me), "", 204, "")
	const answered = "SELECT count(*)::text FROM outbox WHERE subject = $1 AND payload->'data'->>'from_id' = $2 AND payload->'data'->>'to_id' = $3"
	if got := count(answered, friendAnswered, me.ID.String(), you.ID.String()); got != "1" {
		t.Fatalf("answered: %s", got)
	}

	// A blocked person is gone, and does not learn of it by asking again.
	a.want(t, me, "PUT", with(you), "", 204, "")
	a.want(t, you, "PUT", block(me), "", 204, "")
	if sees(you, me) != nil || sees(me, you) != nil {
		t.Fatal("still listed after a block")
	}
	a.want(t, me, "PUT", with(you), "", 204, "")
	if x := sees(me, you); x == nil || x["state"] != "asked" {
		t.Fatalf("the blocked one sees: %v", x)
	}
	if x := sees(you, me); x != nil {
		t.Fatalf("the blocker sees: %v", x)
	}
	a.want(t, you, "PUT", with(me), "", 409, "blocked")
	if items := a.want(t, you, "GET", "/v1/me/blocks", "", 200, "").Body["items"].([]any); len(items) != 1 {
		t.Fatalf("blocks: %v", items)
	}
	a.want(t, you, "DELETE", block(me), "", 204, "")
	if x := sees(you, me); x == nil || x["state"] != "asks" {
		t.Fatalf("after unblocking: %v", x)
	}
	a.want(t, you, "DELETE", with(me), "", 204, "")

	// A link of one's own makes friends, whatever is set about requests.
	a.want(t, you, "PUT", "/v1/me/friend-settings", `{"requests":"nobody"}`, 204, "")
	code := a.want(t, you, "GET", "/v1/me/friend-invite", "", 200, "").S("code")
	if again := a.want(t, you, "GET", "/v1/me/friend-invite", "", 200, "").S("code"); again != code {
		t.Fatalf("the link changed: %s, %s", code, again)
	}
	if got := a.want(t, me, "GET", "/v1/friend-invites/"+code, "", 200, "").S("user_id"); got != you.ID.String() {
		t.Fatalf("whose link: %s", got)
	}
	a.want(t, you, "POST", "/v1/friend-invites/"+code, "", 422, "invalid_friend")
	a.want(t, me, "POST", "/v1/friend-invites/"+code, "", 204, "")
	if x := sees(me, you); x == nil || x["state"] != "friend" {
		t.Fatalf("by link: %v", x)
	}
	a.want(t, you, "DELETE", "/v1/me/friend-invite", "", 204, "")
	a.want(t, mutual, "GET", "/v1/friend-invites/"+code, "", 404, "")

	// A nickname is one's own.
	a.want(t, me, "PUT", with(you)+"/note", `{"nickname":"Builder"}`, 204, "")
	if sees(me, you)["nickname"] != "Builder" || sees(you, me)["nickname"] != "" {
		t.Fatal("nickname")
	}

	// Who was there is remembered for friends.
	a.want(t, you, "PUT", "/v1/me/presence", `{"playing":"Skyblock","code":""}`, 204, "")
	a.want(t, you, "DELETE", "/v1/me/presence", "", 204, "")
	if x := sees(me, you); x["online"] != false || x["last_seen"] == nil {
		t.Fatalf("last seen: %v", x)
	}

	// An invitation to play goes to friends only.
	a.want(t, me, "POST", with(you)+"/invite", `{"kind":"world","code":"ABCD2345"}`, 204, "")
	a.want(t, me, "POST", with(newUser())+"/invite", `{"kind":"world","code":"ABCD2345"}`, 404, "")
	a.want(t, me, "POST", with(you)+"/invite", `{"kind":"world","code":"../.."}`, 422, "invalid_invitation")
	if got := count("SELECT count(*)::text FROM outbox WHERE subject = $1", friendInvited); got != "1" {
		t.Fatalf("invited: %s", got)
	}

	// Asking many is held back.
	eager := newUser()
	for range friendsPerHour {
		a.want(t, eager, "PUT", with(newUser()), "", 204, "")
	}
	a.want(t, eager, "PUT", with(newUser()), "", 429, "rate_limited")
}
