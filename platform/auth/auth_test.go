package auth_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

var userID = uuid.MustParse("01900000-0000-7000-8000-000000000001")

type fake map[auth.Credential]auth.Principal

func (f fake) Introspect(_ context.Context, c auth.Credential) (auth.Principal, error) {
	if c.Token == "boom" {
		return auth.Principal{}, errors.New("database password=hunter2")
	}
	p, ok := f[c]
	if !ok {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	return p, nil
}

var principals = fake{
	{Session: "s"}:       {UserID: userID, Username: "u", Role: auth.RoleUser, CSRF: "c"},
	{Session: "mod"}:     {UserID: userID, Username: "m", Role: auth.RoleModerator, MFA: true, CSRF: "c"},
	{Session: "pending"}: {UserID: userID, Username: "p", Role: auth.RoleUser, CSRF: "c", MFAPending: true},
	{Token: "t"}:         {UserID: userID, Username: "u", Role: auth.RoleCreator, Scopes: []string{"project:read"}, Token: true},
}

type req struct {
	method, cookie, authz, csrf string
}

func serve(m *auth.Middleware, rule auth.Rule, c req) *httptest.ResponseRecorder {
	h := m.Protect(rule, func(w http.ResponseWriter, r *http.Request) {
		if p, ok := auth.From(r.Context()); !ok || p.UserID != userID {
			w.WriteHeader(599)
		}
	})
	r := httptest.NewRequest(c.method, "/", nil)
	if c.cookie != "" {
		r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.cookie})
	}
	if c.authz != "" {
		r.Header.Set("Authorization", c.authz)
	}
	if c.csrf != "" {
		r.Header.Set("X-CSRF-Token", c.csrf)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestProtect(t *testing.T) {
	m := &auth.Middleware{Introspector: principals}
	user := auth.Rule{Role: auth.RoleUser}
	mod := auth.Rule{Role: auth.RoleModerator}
	read := auth.Rule{Role: auth.RoleUser, Scope: "project:read"}
	for name, c := range map[string]struct {
		rule   auth.Rule
		req    req
		status int
	}{
		"anonymous":                    {user, req{method: "GET"}, 401},
		"unknown session":              {user, req{method: "GET", cookie: "x"}, 401},
		"session":                      {user, req{method: "GET", cookie: "s"}, 200},
		"post without CSRF":            {user, req{method: "POST", cookie: "s"}, 403},
		"post with wrong CSRF":         {user, req{method: "POST", cookie: "s", csrf: "d"}, 403},
		"delete without CSRF":          {user, req{method: "DELETE", cookie: "s"}, 403},
		"post with CSRF":               {user, req{method: "POST", cookie: "s", csrf: "c"}, 200},
		"user on moderator route":      {mod, req{method: "GET", cookie: "s"}, 403},
		"moderator":                    {mod, req{method: "GET", cookie: "mod"}, 200},
		"pending MFA":                  {user, req{method: "GET", cookie: "pending"}, 403},
		"pending MFA allowed":          {auth.Rule{Role: auth.RoleUser, AllowMFAPending: true}, req{method: "GET", cookie: "pending"}, 200},
		"token in scope":               {read, req{method: "POST", authz: "Bearer t"}, 200},
		"token out of scope":           {auth.Rule{Role: auth.RoleUser, Scope: "project:write"}, req{method: "GET", authz: "Bearer t"}, 403},
		"token on session-only route":  {user, req{method: "GET", authz: "Bearer t"}, 403},
		"token below role":             {auth.Rule{Role: auth.RoleModerator, Scope: "project:read"}, req{method: "GET", authz: "Bearer t"}, 403},
		"bad token ignores the cookie": {read, req{method: "GET", authz: "Bearer x", cookie: "s"}, 401},
		"basic ignores the cookie":     {user, req{method: "GET", authz: "Basic x", cookie: "s"}, 401},
		"introspection down":           {read, req{method: "GET", authz: "Bearer boom"}, 503},
	} {
		w := serve(m, c.rule, c.req)
		if w.Code != c.status {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, c.status)
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control %q", name, got)
		}
	}
}

func TestRateLimit(t *testing.T) {
	url, _ := testkit.Redis(t)
	l, err := ratelimit.New(url)
	if err != nil {
		t.Fatal(err)
	}
	m := &auth.Middleware{Introspector: principals, Limiter: l, PerIP: 100, PerCaller: 2}
	rule := auth.Rule{Role: auth.RoleUser}
	for range 2 {
		if w := serve(m, rule, req{method: "GET", cookie: "s"}); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	w := serve(m, rule, req{method: "GET", cookie: "s"})
	if w.Code != 429 || w.Header().Get("Retry-After") == "" || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("per account: %d %v", w.Code, w.Header())
	}

	m = &auth.Middleware{Introspector: principals, Limiter: l, Name: "ip", PerIP: 2, PerCaller: 100}
	for range 2 {
		serve(m, rule, req{method: "GET"})
	}
	if w := serve(m, rule, req{method: "GET"}); w.Code != 429 {
		t.Errorf("per IP: %d", w.Code)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.9:1234"
	r.Header.Add("X-Forwarded-For", "6.6.6.6, 1.2.3.4")
	for hops, want := range map[int]string{0: "10.0.0.9", 1: "1.2.3.4", 2: "6.6.6.6", 3: "10.0.0.9"} {
		if got := (&auth.Middleware{TrustedHops: hops}).ClientIP(r); got != want {
			t.Errorf("hops %d: %q, want %q", hops, got, want)
		}
	}
	r.RemoteAddr = "[2001:db8:1:2:3:4:5:6]:1"
	if got := (&auth.Middleware{}).ClientIP(r); got != "2001:db8:1:2::" {
		t.Errorf("IPv6 must be grouped by /64: %q", got)
	}
}

func TestGRPC(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	auth.RegisterServer(s, principals)
	go func() { _ = s.Serve(ln) }()
	defer s.Stop()
	client, err := auth.Dial(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	p, err := client.Introspect(t.Context(), auth.Credential{Session: "mod"})
	if err != nil || p.UserID != userID || p.Role != auth.RoleModerator || !p.MFA || p.CSRF != "c" || p.Token {
		t.Errorf("session: %+v %v", p, err)
	}
	p, err = client.Introspect(t.Context(), auth.Credential{Token: "t"})
	if err != nil || !p.Token || len(p.Scopes) != 1 {
		t.Errorf("token: %+v %v", p, err)
	}
	if _, err = client.Introspect(t.Context(), auth.Credential{Session: "x"}); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("unknown: %v", err)
	}
	if p, err = client.Introspect(t.Context(), auth.Credential{Session: "pending"}); err != nil || !p.MFAPending || p.UserID != uuid.Nil {
		t.Errorf("pending: %+v %v", p, err)
	}
	_, err = client.Introspect(t.Context(), auth.Credential{Token: "boom"})
	if err == nil || errors.Is(err, auth.ErrUnauthenticated) || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("internal error: %v", err)
	}
}
