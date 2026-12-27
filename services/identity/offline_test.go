package main

import (
	"strings"
	"testing"
)

func TestOfflineUUID(t *testing.T) {
	// What the game itself makes of this name.
	if got := offlineUUID("Notch").String(); got != "b50ad385-829d-3141-a216-7e7d7539ba7f" {
		t.Errorf("offlineUUID(Notch) = %s", got)
	}
	if v := offlineUUID("steve").Version(); v != 3 {
		t.Errorf("version %d", v)
	}
	if offlineUUID("Steve") == offlineUUID("steve") {
		t.Error("the game tells these apart")
	}
}

func TestOfflinePlayer(t *testing.T) {
	a := start(t)
	c, bob := a.login(t, "github", "alice"), a.login(t, "github", "bob")
	put := func(c *client, name string, status int, code string) response {
		t.Helper()
		return c.want(t, "PUT", "/v1/me/offline-player", `{"name":"`+name+`"}`, status, code)
	}
	c.want(t, "GET", "/v1/me/offline-player", "", 404, "not_found")
	for _, bad := range []string{"", "ab", "a-b", "a b", "Füchsin", strings.Repeat("a", 17), `a\"`} {
		put(c, bad, 422, "invalid_name")
	}
	put(c, "Mojang", 422, "invalid_name")
	// Nobody plays as somebody else of ModKitsu, but everybody as themselves.
	put(c, "Bob", 409, "name_taken")
	linked := c.accounts(t)
	made := put(c, "alice", 200, "")
	if made.s("uuid") != offlineUUID("alice").String() || made.s("name") != "alice" {
		t.Errorf("made = %s", made.raw)
	}
	// Linked accounts, Microsoft among them, are another thing.
	if after := c.accounts(t); after != linked {
		t.Errorf("accounts changed: %s, then %s", linked, after)
	}
	// A mistake can be undone at first.
	fox := put(c, "Kitsune_Fox", 200, "")
	if got := c.want(t, "GET", "/v1/me/offline-player", "", 200, ""); got.s("uuid") != fox.s("uuid") || got.s("name") != "Kitsune_Fox" {
		t.Errorf("got %s", got.raw)
	}
	put(bob, "kitsune_fox", 409, "name_taken") // servers compare without case
	put(bob, "alice", 409, "name_taken")       // still her user name
	a.exec(t, "UPDATE offline_players SET created_at = now() - interval '2 days'")
	put(c, "Kitsune_Fox", 200, "") // the same name is no new one
	put(c, "Fox", 409, "renamed_recently")
	if got := c.want(t, "GET", "/v1/me/offline-player", "", 200, ""); got.s("rename_after") == "" {
		t.Error("nobody is told when the next name can be taken")
	}
	a.exec(t, "UPDATE offline_players SET renamed_at = now() - interval '7 days'")
	put(c, "Fox", 200, "")
	put(bob, "Kitsune_Fox", 200, "") // given up, so free again
	if r := c.want(t, "GET", "/v1/me/export", "", 200, ""); !strings.Contains(r.raw, `"Fox"`) {
		t.Errorf("the export lacks the name: %s", r.raw)
	}
	c.want(t, "DELETE", "/v1/me", "", 204, "")
	put(bob, "Fox", 200, "")
}
