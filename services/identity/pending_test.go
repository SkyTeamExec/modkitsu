package main

import (
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

// meets signs in with a provider whose confirmed address an account has already.
func (a app) meets(t *testing.T, provider, login string) *client {
	t.Helper()
	c := a.client()
	if got := c.want(t, "GET", c.begin(t, provider, login, "/library"), "", 303, "").header.Get("Location"); got != web+"/signin/link" {
		t.Fatalf("landed at %s, want the question", got)
	}
	if c.cookies[auth.SessionCookie] != "" {
		t.Fatal("an address signed somebody in")
	}
	return c
}

func TestSameAddress(t *testing.T) {
	a := start(t)
	old := a.login(t, "github", "alice")
	id := old.s(t, "id")

	// They are asked, and told only how to get into the account, not whose it is.
	c := a.meets(t, "gitlab", "alice")
	asked := c.want(t, "GET", "/v1/auth/pending", "", 200, "")
	if with, _ := asked.body["with"].([]any); asked.s("provider") != "gitlab" || asked.s("email") != "alice@example.test" ||
		len(with) != 1 || with[0] != "github" || len(asked.body) != 3 {
		t.Fatalf("asked %s", asked.raw)
	}
	// Nothing is linked by whoever is not signed in to it.
	c.want(t, "POST", "/v1/me/accounts/pending", "", 401, "")
	if n := a.str(t, "SELECT count(*)::text FROM oauth_accounts"); n != "1" {
		t.Fatalf("%s accounts at providers before anybody chose", n)
	}

	// Signed in to the old account in the same browser, they can.
	c.want(t, "GET", c.begin(t, "github", "alice", "/"), "", 303, "")
	c.want(t, "POST", "/v1/me/accounts/pending", "", 403, "") // not without the CSRF token
	c.csrf = c.s(t, "csrf_token")
	if to := c.want(t, "POST", "/v1/me/accounts/pending", "", 200, "").s("redirect"); to != "/library" {
		t.Errorf("goes on at %q", to)
	}
	c.want(t, "POST", "/v1/me/accounts/pending", "", 404, "not_found")
	if got := a.login(t, "gitlab", "alice").s(t, "id"); got != id {
		t.Errorf("gitlab signs in as %s, want %s", got, id)
	}
	if n := a.str(t, "SELECT count(*)::text FROM audit_log WHERE action = 'account.linked' AND actor_id = $1", id); n != "1" {
		t.Errorf("%s audit entries, want 1", n)
	}

	// Or they take a new one, which is then theirs like any other.
	c = a.meets(t, "modrinth", "alice")
	c.want(t, "POST", "/v1/auth/pending", "", 303, "")
	other := c.s(t, "id")
	if other == id {
		t.Fatal("a separate account is the old one")
	}
	if got := a.login(t, "modrinth", "alice").s(t, "id"); got != other {
		t.Error("asked again, or somebody else")
	}

	// An account with this provider has no room for another one of it: nothing to ask.
	a.exec(t, "UPDATE oauth_accounts SET email = 'bob@example.test' WHERE provider = 'github'")
	a.exec(t, "DELETE FROM oauth_accounts WHERE provider <> 'github'")
	a.login(t, "github", "bob")

	// Neither a made up cookie nor an old one says who somebody is.
	c = a.client()
	c.want(t, "GET", "/v1/auth/pending", "", 404, "not_found")
	c.cookies[pendingCookie] = "x"
	c.want(t, "GET", "/v1/auth/pending", "", 404, "not_found")
	c.want(t, "POST", "/v1/auth/pending", "", 404, "not_found")
}

func TestSameAddressAsksForTheSecondFactor(t *testing.T) {
	a := start(t)
	a.login(t, "github", "alice")
	a.exec(t, "INSERT INTO mfa_credentials (user_id, totp_secret, confirmed_at) SELECT user_id, 'x', now() FROM oauth_accounts")
	c := a.meets(t, "gitlab", "alice")
	c.want(t, "GET", c.begin(t, "github", "alice", "/"), "", 303, "")
	c.csrf = c.want(t, "GET", "/v1/me", "", 200, "").s("csrf_token")
	c.want(t, "POST", "/v1/me/accounts/pending", "", 403, "")
	if n := a.str(t, "SELECT count(*)::text FROM oauth_accounts WHERE provider = 'gitlab'"); n != "0" {
		t.Error("linked without the second factor")
	}
	// An address nobody confirmed asks nothing, nor does one of an account that is gone.
	a.exec(t, "UPDATE oauth_accounts SET email = 'unconfirmed@example.test'")
	a.login(t, "discord", "unconfirmed")
}
