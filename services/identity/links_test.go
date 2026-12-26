package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

// link starts adding a provider and lets the fake one approve it; it returns the callback path.
func (c *client) link(t *testing.T, provider, login string) string {
	t.Helper()
	to, err := url.Parse(c.want(t, "POST", "/v1/me/accounts/"+provider, "", 200, "").s("url"))
	if err != nil {
		t.Fatal(err)
	}
	q := to.Query()
	q.Set("login", login)
	to.RawQuery = q.Encode()
	res, err := noRedirect.Get(to.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != http.StatusFound {
		t.Fatalf("provider: %d %v", res.StatusCode, err)
	}
	return back.RequestURI()
}

func (c *client) lands(t *testing.T, callback, query string) {
	t.Helper()
	if got := c.want(t, "GET", callback, "", 303, "").header.Get("Location"); got != web+"/settings/accounts?"+query {
		t.Fatalf("landed at %s, want %s", got, query)
	}
}

func (c *client) accounts(t *testing.T) string {
	t.Helper()
	var out []string
	items, _ := c.want(t, "GET", "/v1/me/accounts", "", 200, "").body["items"].([]any)
	for _, i := range items {
		out = append(out, i.(string))
	}
	return strings.Join(out, " ")
}

func TestLinkedAccounts(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	id := c.want(t, "GET", "/v1/me", "", 200, "").s("id")
	before := c.cookies[auth.SessionCookie]
	c.want(t, "DELETE", "/v1/me/accounts/github", "", 409, "last_account")
	c.lands(t, c.link(t, "discord", "alice-d"), "linked=discord")
	c.lands(t, c.link(t, "google", "alice-g"), "linked=google")
	if got := c.accounts(t); got != "discord github google" {
		t.Fatalf("accounts = %s", got)
	}
	if c.cookies[auth.SessionCookie] != before {
		t.Error("linking changed the session")
	}
	// Each of them leads to the same account.
	for provider, login := range map[string]string{"discord": "alice-d", "google": "alice-g"} {
		if got := a.login(t, provider, login).want(t, "GET", "/v1/me", "", 200, "").s("id"); got != id {
			t.Errorf("%s signs in as %s, want %s", provider, got, id)
		}
	}
	// Again is no error; another account of the same provider is one.
	c.lands(t, c.link(t, "discord", "alice-d"), "linked=discord")
	c.lands(t, c.link(t, "discord", "alice-other"), "problem=second&provider=discord")

	c.want(t, "DELETE", "/v1/me/accounts/github", "", 204, "")
	c.want(t, "DELETE", "/v1/me/accounts/github", "", 404, "not_found")
	c.want(t, "DELETE", "/v1/me/accounts/google", "", 204, "")
	c.want(t, "DELETE", "/v1/me/accounts/discord", "", 409, "last_account")
	if got := c.accounts(t); got != "discord" {
		t.Fatalf("accounts = %s", got)
	}
	if got := a.login(t, "github", "alice").want(t, "GET", "/v1/me", "", 200, "").s("id"); got == id {
		t.Error("an unlinked account still signs in")
	}
	if n := a.str(t, "SELECT count(*)::text FROM audit_log WHERE action IN ('account.linked', 'account.unlinked') AND actor_id = $1", id); n != "4" {
		t.Errorf("%s audit entries, want 4", n)
	}
	c.want(t, "POST", "/v1/me/accounts/none", "", 404, "not_found")
}

func TestLinkingTakesNothingFromOthers(t *testing.T) {
	a := start(t)
	bob := a.login(t, "discord", "bob")
	c := a.login(t, "github", "alice")
	c.lands(t, c.link(t, "discord", "bob"), "problem=taken&provider=discord")
	if c.accounts(t) != "github" || bob.accounts(t) != "discord" {
		t.Fatal("the account moved")
	}

	// Another site cannot start it.
	csrf := c.csrf
	c.csrf = ""
	c.want(t, "POST", "/v1/me/accounts/gitlab", "", 403, "")
	c.csrf = csrf

	// Whoever comes back must be who left.
	callback := c.link(t, "gitlab", "alice")
	bob.cookies[flowCookie] = c.cookies[flowCookie]
	bob.lands(t, callback, "problem=expired&provider=gitlab")
	callback = c.link(t, "gitlab", "alice")
	c.want(t, "POST", "/v1/auth/logout", "", 204, "")
	c.lands(t, callback, "problem=expired&provider=gitlab")
	if n := a.str(t, "SELECT count(*)::text FROM oauth_accounts WHERE provider = 'gitlab'"); n != "0" {
		t.Error("it was linked all the same")
	}

	// A session that waits for the second factor cannot link, nor finish it.
	c = a.login(t, "github", "alice")
	callback = c.link(t, "gitlab", "alice")
	a.exec(t, "INSERT INTO mfa_credentials (user_id, totp_secret, confirmed_at) SELECT user_id, 'x', now() FROM oauth_accounts WHERE provider = 'github'")
	c.want(t, "POST", "/v1/me/accounts/gitlab", "", 403, "")
	c.lands(t, callback, "problem=expired&provider=gitlab")

	// Only providers that work here count as a way in.
	b := start(t, func(s *settings) { delete(s.Providers, "discord") })
	d := b.login(t, "github", "dora")
	b.exec(t, "INSERT INTO oauth_accounts (provider, provider_user_id, user_id) SELECT 'discord', '1', user_id FROM oauth_accounts")
	d.want(t, "DELETE", "/v1/me/accounts/github", "", 409, "last_account")
	d.want(t, "DELETE", "/v1/me/accounts/discord", "", 204, "")
}
