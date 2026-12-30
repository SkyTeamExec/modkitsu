package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"strings"
	"testing"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"

	"github.com/google/uuid"
)

func (c *client) email(t *testing.T) string {
	t.Helper()
	return c.want(t, "GET", "/v1/me", "", 200, "").s("email")
}

func TestEmail(t *testing.T) {
	a := start(t)
	// GitHub lists several: only the primary counts.
	c := a.login(t, "github", "alice")
	if got := c.email(t); got != "alice@example.test" {
		t.Fatalf("email = %q", got)
	}
	for _, provider := range []string{"google", "gitlab", "discord", "modrinth"} {
		if got := a.login(t, provider, "bob-"+provider).email(t); got != "bob-"+provider+"@example.test" {
			t.Errorf("%s: email = %q", provider, got)
		}
	}
	if got := a.login(t, "discord", "unconfirmed").email(t); got != "" {
		t.Errorf("an unconfirmed address was kept: %q", got)
	}

	// The same address elsewhere is another person until they link it themselves.
	if a.login(t, "gitlab", "alice").s(t, "id") == c.s(t, "id") {
		t.Fatal("an address signed somebody in")
	}
	c.lands(t, c.link(t, "discord", "alice-d"), "linked=discord")
	if got := c.email(t); got != "alice@example.test" {
		t.Errorf("linking changed the address to %q", got)
	}
	c.want(t, "DELETE", "/v1/me/accounts/github", "", 204, "")
	if got := c.email(t); got != "alice-d@example.test" {
		t.Errorf("email = %q after unlinking its provider", got)
	}

	id := uuid.MustParse(c.s(t, "id"))
	c.want(t, "DELETE", "/v1/me", "", 204, "")
	if got, err := contact(t.Context(), a.pool, id); got != "" || err != nil {
		t.Errorf("left after deletion: %q %v", got, err)
	}
}

func (c *client) s(t *testing.T, field string) string {
	t.Helper()
	return c.want(t, "GET", "/v1/me", "", 200, "").s(field)
}

func TestMicrosoftEmail(t *testing.T) {
	token := func(claims string) string { return "h." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".s" }
	if got := microsoftEmail(token(`{"tid":"` + consumers + `","email":"a@example.test"}`)); got != "a@example.test" {
		t.Errorf("personal account: %q", got)
	}
	// Whoever runs a tenant can claim any address.
	for _, bad := range []any{token(`{"tid":"0","email":"victim@example.test"}`), "nonsense", "a.!.c", nil} {
		if got := microsoftEmail(bad); got != "" {
			t.Errorf("%v gave %q", bad, got)
		}
	}
}

// The application is registered for personal accounts only, and Microsoft refuses such a one
// at the endpoint every account uses.
func TestMicrosoftSignsInPersonalAccounts(t *testing.T) {
	p := providerDefaults["microsoft"]
	for _, u := range []string{p.AuthURL, p.TokenURL} {
		if !strings.Contains(u, "login.microsoftonline.com/consumers/") {
			t.Errorf("not the endpoint of personal accounts: %s", u)
		}
	}
}

func TestCleanEmail(t *testing.T) {
	for in, want := range map[string]string{"a@example.test": "a@example.test", "A <a@example.test>": "", "a@b\r\nBcc: c@d": "", "x": "", "": ""} {
		if got := cleanEmail(in); got != want {
			t.Errorf("cleanEmail(%q) = %q", in, got)
		}
	}
}

func TestOnlyNotificationReadsEmail(t *testing.T) {
	as := func(name string) context.Context {
		cert := &x509.Certificate{DNSNames: []string{name}}
		return peer.NewContext(t.Context(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}}})
	}
	if !calledBy(as("notification"), "notification") || calledBy(as("catalog"), "notification") || calledBy(t.Context(), "notification") {
		t.Error("the wrong services may read addresses")
	}
}
