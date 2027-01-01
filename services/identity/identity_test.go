package main

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"

	"github.com/UnknowUser0/modkitsu/deploy/dev/fakeoauth/fake"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/config"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

const web = "https://web.example.test"

type app struct {
	url, grpc, provider string
	pool                *pgxpool.Pool
}

// start runs the whole service against real PostgreSQL, Redis and the fake provider.
func start(t *testing.T, tweak ...func(*settings)) app {
	t.Helper()
	natsURL, _, _ := testkit.NATS(t)
	redisURL, _ := testkit.Redis(t)
	provider := httptest.NewServer(fake.Handler())
	t.Cleanup(provider.Close)

	ln, grpcLn := listen(t), listen(t)
	grpcAddr := grpcLn.Addr().String()

	s := settings{
		Key: []byte(strings.Repeat("k", 32)), PublicURL: "http://" + ln.Addr().String(), WebURL: web, RedisURL: redisURL,
		LeaseKey: leaseKey,
		PerIP:    100000, PerCaller: 100000, AuthPerIP: 100000, Providers: map[string]providerConfig{},
	}
	for name := range providerDefaults {
		s.Providers[name] = providerConfig{
			ClientID: fake.ClientID, ClientSecret: fake.ClientSecret,
			AuthURL: provider.URL + "/authorize", TokenURL: provider.URL + "/token", UserURL: provider.URL + "/" + name + "/user",
		}
	}
	s.Providers[steam] = providerConfig{ClientSecret: fake.ClientSecret, AuthURL: provider.URL + "/steam/openid/login",
		TokenURL: provider.URL + "/steam/openid/login", UserURL: provider.URL + "/steam/user"}
	for _, f := range tweak {
		f(&s)
	}
	def, err := newService(s)
	if err != nil {
		t.Fatal(err)
	}
	def.GRPCListener = grpcLn
	cfg := config.Config{ServiceName: "identity", DatabaseURL: testkit.Postgres(t), NATSURL: natsURL,
		GRPCAddr: grpcAddr, ShutdownTimeout: 5 * time.Second}
	owner := cfg.DatabaseURL
	runtime := testkit.AsRole(t, owner)
	cfg.DatabaseRole = testkit.Role
	ctx, cancel := context.WithCancel(context.Background())
	if err := service.Migrate(ctx, cfg, def); err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL = runtime
	done := make(chan error, 1)
	go func() { done <- service.Serve(ctx, cfg, ln, def) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("serve: %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("service did not stop")
		}
	})
	svctest.Listening(t, s.PublicURL)
	pool, err := db.Open(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	appPool, err := db.Open(ctx, runtime)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(appPool.Close)
	svctest.AppendOnly(t, appPool, "audit_log")
	// The commands run as the service does.
	return app{s.PublicURL, grpcAddr, provider.URL, pool}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func (a app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (a app) str(t *testing.T, sql string, args ...any) (s string) {
	t.Helper()
	if err := a.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// client is a browser without redirect following; its cookie jar also works over plain HTTP.
type client struct {
	a            app
	cookies      map[string]string
	csrf, bearer string
	accept       string
	agent        string
}

func (a app) client() *client { return &client{a: a, cookies: map[string]string{}} }

type response struct {
	status int
	header http.Header
	raw    string
	set    []*http.Cookie
	body   map[string]any
}

func (r response) s(k string) string { v, _ := r.body[k].(string); return v }

var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c *client) do(t *testing.T, method, path, body string) response {
	t.Helper()
	req, err := http.NewRequest(method, c.a.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for n, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: n, Value: v})
	}
	if c.csrf != "" {
		req.Header.Set(auth.CSRFHeader, c.csrf)
	}
	if c.accept != "" {
		req.Header.Set("Accept", c.accept)
	}
	if c.agent != "" {
		req.Header.Set("User-Agent", c.agent)
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	res, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range res.Cookies() {
		if k.MaxAge < 0 {
			delete(c.cookies, k.Name)
		} else {
			c.cookies[k.Name] = k.Value
		}
	}
	r := response{status: res.StatusCode, header: res.Header, raw: string(b), set: res.Cookies()}
	_ = json.Unmarshal(b, &r.body)
	return r
}

func (c *client) want(t *testing.T, method, path, body string, status int, code string) response {
	t.Helper()
	r := c.do(t, method, path, body)
	if r.status != status || (code != "" && r.s("code") != code) {
		t.Fatalf("%s %s = %d %s, want %d %s", method, path, r.status, r.raw, status, code)
	}
	return r
}

// begin starts a flow and lets the fake provider approve it; it returns the callback path.
func (c *client) begin(t *testing.T, provider, login, redirect string, tamper ...func(url.Values)) string {
	t.Helper()
	r := c.want(t, "GET", "/v1/auth/"+provider+"/start?redirect="+url.QueryEscape(redirect), "", 302, "")
	to, err := url.Parse(r.header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := to.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" {
		t.Fatalf("authorization request lacks PKCE or state: %v", q)
	}
	q.Set("login", login)
	for _, f := range tamper {
		f(q)
	}
	to.RawQuery = q.Encode()
	res, err := noRedirect.Get(to.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	cb, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != 302 {
		t.Fatalf("provider: %d %v", res.StatusCode, err)
	}
	return cb.RequestURI()
}

func (a app) login(t *testing.T, provider, login string) *client {
	t.Helper()
	c := a.client()
	c.want(t, "GET", c.begin(t, provider, login, "/"), "", 303, "")
	c.csrf = c.want(t, "GET", "/v1/me", "", 200, "").s("csrf_token")
	return c
}

// seed creates a user with a session directly, for the role matrix.
func (a app) seed(t *testing.T, role auth.Role, mfa bool) (*client, uuid.UUID) {
	t.Helper()
	id := uuid.New()
	token, csrf := newSecret(), newSecret()
	a.exec(t, "INSERT INTO users (id, username, role) VALUES ($1, $2, $3)", id, "seed-"+id.String()[:13], role)
	if mfa {
		a.exec(t, "INSERT INTO mfa_credentials (user_id, totp_secret, confirmed_at) VALUES ($1, 'x', now())", id)
	}
	a.exec(t, "INSERT INTO sessions (token_hash, user_id, csrf_token, mfa_passed, expires_at) VALUES ($1, $2, $3, $4, now() + interval '1 hour')",
		digest(token), id, csrf, mfa)
	c := a.client()
	c.cookies[auth.SessionCookie], c.csrf = token, csrf
	return c, id
}

func code(t *testing.T, secretB32 string, offset int64) string {
	t.Helper()
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretB32)
	if err != nil {
		t.Fatal(err)
	}
	return `{"code":"` + hotp(secret, time.Now().Unix()/30+offset, 6) + `"}`
}

func TestLogin(t *testing.T) {
	a := start(t)
	ids := map[string]bool{}
	for _, provider := range []string{"github", "discord", "gitlab"} {
		c := a.client()
		cb := c.begin(t, provider, "Alice", "/projects?tab=1")
		r := c.want(t, "GET", cb, "", 303, "")
		if loc := r.header.Get("Location"); loc != web+"/projects?tab=1" {
			t.Errorf("redirect = %q", loc)
		}
		var session *http.Cookie
		for _, k := range r.set {
			if k.Name == auth.SessionCookie {
				session = k
			}
		}
		if session == nil || !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode || session.Path != "/" {
			t.Fatalf("session cookie = %+v", session)
		}
		me := c.want(t, "GET", "/v1/me", "", 200, "")
		if me.s("role") != "user" || !strings.HasPrefix(me.s("username"), "Alice") || me.s("csrf_token") == "" || me.header.Get("Cache-Control") != "no-store" {
			t.Errorf("me = %s", me.raw)
		}
		if n := a.str(t, "SELECT count(*)::text FROM sessions WHERE token_hash = $1", []byte(session.Value)); n != "0" {
			t.Error("session token stored in clear")
		}
		again := a.login(t, provider, "Alice").want(t, "GET", "/v1/me", "", 200, "")
		if again.s("id") != me.s("id") {
			t.Error("second login made a new user")
		}
		ids[me.s("id")] = true
		// The flow cookie and the provider code are single use.
		c.want(t, "GET", cb, "", 400, "")
		// Only the name is the same for the next one; TestSameAddress is about the address.
		a.exec(t, "UPDATE oauth_accounts SET email = ''")
	}
	if len(ids) != 3 {
		t.Error("accounts of different providers must not be merged by name")
	}

	// Session fixation: signing in replaces whatever session cookie was there.
	c := a.login(t, "github", "bob")
	old := c.cookies[auth.SessionCookie]
	c.want(t, "GET", c.begin(t, "github", "mallory", "/"), "", 303, "")
	if c.cookies[auth.SessionCookie] == old {
		t.Fatal("session token was reused")
	}
	stale := a.client()
	stale.cookies[auth.SessionCookie] = old
	stale.want(t, "GET", "/v1/me", "", 401, "unauthenticated")
}

func TestLoginTampering(t *testing.T) {
	a := start(t)
	for _, redirect := range []string{"https://evil.example", "//evil.example", `/\evil.example`, "javascript:alert(1)",
		"evil.example", "/a\r\nSet-Cookie: x=1", "/" + strings.Repeat("a", 3000)} {
		a.client().want(t, "GET", "/v1/auth/github/start?redirect="+url.QueryEscape(redirect), "", 400, "invalid_redirect")
	}
	a.client().want(t, "GET", "/v1/auth/none/start", "", 404, "not_found")

	set := func(path, key, value string) string {
		u, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		q.Set(key, value)
		u.RawQuery = q.Encode()
		return u.RequestURI()
	}
	c := a.client()
	cb := c.begin(t, "github", "eve", "/")
	c.want(t, "GET", set(cb, "state", "forged"), "", 400, "invalid_state")

	c = a.client()
	cb = c.begin(t, "github", "eve", "/")
	a.client().want(t, "GET", cb, "", 400, "invalid_state") // victim's browser has no flow cookie

	other := a.client()
	other.begin(t, "github", "victim", "/")
	other.want(t, "GET", cb, "", 400, "invalid_state") // nor does another flow's cookie fit

	c = a.client()
	cb = c.begin(t, "github", "eve", "/")
	c.cookies[flowCookie] = c.cookies[flowCookie][:len(c.cookies[flowCookie])-2] + "AA"
	c.want(t, "GET", cb, "", 400, "invalid_state")

	c = a.client()
	cb = c.begin(t, "github", "eve", "/")
	c.want(t, "GET", strings.Replace(cb, "/github/", "/discord/", 1), "", 400, "invalid_state")

	// A code obtained for another PKCE challenge cannot be redeemed.
	c = a.client()
	cb = c.begin(t, "github", "eve", "/", func(q url.Values) { q.Set("code_challenge", strings.Repeat("A", 43)) })
	c.want(t, "GET", cb, "", 400, "login_failed")

	c = a.client()
	cb = c.begin(t, "github", "eve", "/")
	c.want(t, "GET", set(set(cb, "code", ""), "error", "access_denied"), "", 400, "login_failed")

	if n := a.str(t, "SELECT count(*)::text FROM users"); n != "0" {
		t.Errorf("%s users created by rejected logins", n)
	}
}

// A person who cancels or comes back too late gets a page, not JSON.
func TestFailedLoginReturnsBrowsersToTheSite(t *testing.T) {
	a := start(t)
	browser := func() *client {
		c := a.client()
		c.accept = "text/html,application/xhtml+xml,*/*;q=0.8"
		return c
	}
	c := browser()
	cb := c.begin(t, "github", "eve", "/signin/2fa?next=%2Fx", func(q url.Values) { q.Set("cancel", "1") })
	r := c.want(t, "GET", cb, "", 303, "")
	if got, want := r.header.Get("Location"), web+"/signin?next=%2Fsignin%2F2fa%3Fnext%3D%252Fx&problem=cancelled"; got != want {
		t.Errorf("cancelled: %q, want %q", got, want)
	}
	// The flow is spent, and nothing in the request chooses where to go.
	r = c.want(t, "GET", cb+"&redirect=//evil.example", "", 303, "")
	if got := r.header.Get("Location"); got != web+"/signin?problem=expired" {
		t.Errorf("expired: %q", got)
	}
	c = browser()
	cb = c.begin(t, "github", "eve", "/", func(q url.Values) { q.Set("code_challenge", strings.Repeat("A", 43)) })
	r = c.want(t, "GET", cb, "", 303, "")
	if got := r.header.Get("Location"); got != web+"/signin?next=%2F&problem=failed" {
		t.Errorf("failed: %q", got)
	}
	if n := a.str(t, "SELECT count(*)::text FROM sessions"); n != "0" {
		t.Errorf("%s sessions", n)
	}
}

func TestSessions(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	csrf := c.csrf
	for _, bad := range []string{"", "wrong"} {
		c.csrf = bad
		c.want(t, "POST", "/v1/auth/logout", "", 403, "csrf_invalid")
		c.want(t, "DELETE", "/v1/me", "", 403, "csrf_invalid")
	}
	c.csrf = a.login(t, "github", "bob").csrf // another user's token is no good either
	c.want(t, "POST", "/v1/auth/logout", "", 403, "csrf_invalid")
	c.csrf = csrf
	old := c.cookies[auth.SessionCookie]
	c.want(t, "POST", "/v1/auth/logout", "", 204, "")
	if _, ok := c.cookies[auth.SessionCookie]; ok {
		t.Error("cookie not cleared")
	}
	c.cookies[auth.SessionCookie] = old
	c.want(t, "GET", "/v1/me", "", 401, "unauthenticated")

	c = a.login(t, "github", "alice")
	a.exec(t, "UPDATE sessions SET expires_at = now() - interval '1 second' WHERE token_hash = $1", digest(c.cookies[auth.SessionCookie]))
	c.want(t, "GET", "/v1/me", "", 401, "unauthenticated")
}

func TestTOTP(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	c.want(t, "POST", "/v1/auth/mfa", `{"code":"000000"}`, 409, "mfa_not_enabled")
	c.want(t, "POST", "/v1/me/mfa/totp/confirm", `{"code":"000000"}`, 409, "mfa_not_pending")
	enroll := c.want(t, "POST", "/v1/me/mfa/totp", "", 201, "")
	secret := enroll.s("secret")
	if !strings.HasPrefix(enroll.s("otpauth_url"), "otpauth://totp/") || secret == "" {
		t.Fatalf("enroll = %s", enroll.raw)
	}
	if a.str(t, "SELECT position(convert_to($1, 'UTF8') in totp_secret)::text FROM mfa_credentials", secret) != "0" {
		t.Error("secret stored in clear")
	}
	other := a.login(t, "github", "alice") // not yet confirmed: no second factor owed
	c.want(t, "POST", "/v1/me/mfa/totp/confirm", `{"code":"abc"}`, 422, "invalid_code")
	old := c.cookies[auth.SessionCookie]
	r := c.want(t, "POST", "/v1/me/mfa/totp/confirm", code(t, secret, 0), 200, "")
	if c.cookies[auth.SessionCookie] == old || r.s("csrf_token") == c.csrf {
		t.Error("session not rotated after enabling two-factor")
	}
	c.csrf = r.s("csrf_token")
	c.want(t, "GET", "/v1/me/export", "", 200, "")
	other.want(t, "GET", "/v1/me", "", 401, "") // other sessions are revoked
	c.want(t, "POST", "/v1/me/mfa/totp", "", 409, "mfa_already_enabled")

	// A new login owes the second factor and can do nothing else first.
	c = a.client()
	c.want(t, "GET", c.begin(t, "github", "alice", "/"), "", 303, "")
	me := c.want(t, "GET", "/v1/me", "", 200, "")
	if me.body["mfa_required"] != true || me.body["id"] != nil {
		t.Errorf("pending me = %s", me.raw)
	}
	c.csrf = me.s("csrf_token")
	for _, x := range [][2]string{{"GET", "/v1/me/export"}, {"GET", "/v1/me/tokens"}, {"POST", "/v1/me/tokens"},
		{"DELETE", "/v1/me"}, {"DELETE", "/v1/me/mfa/totp"}, {"POST", "/v1/me/mfa/totp"}} {
		c.want(t, x[0], x[1], "", 403, "mfa_required")
	}
	// The code that confirmed enrolment cannot be replayed.
	c.want(t, "POST", "/v1/auth/mfa", code(t, secret, 0), 422, "invalid_code")
	old = c.cookies[auth.SessionCookie]
	next := code(t, secret, 1)
	c.csrf = c.want(t, "POST", "/v1/auth/mfa", next, 200, "").s("csrf_token")
	if c.cookies[auth.SessionCookie] == old {
		t.Error("session not rotated after two-factor")
	}
	stale := a.client()
	stale.cookies[auth.SessionCookie] = old
	stale.want(t, "GET", "/v1/me", "", 401, "")
	c.want(t, "GET", "/v1/me/tokens", "", 200, "")
	c.want(t, "POST", "/v1/auth/mfa", next, 422, "invalid_code")

	// Disabling takes a fresh code: a stolen session alone is not enough.
	c.want(t, "DELETE", "/v1/me/mfa/totp", "", 400, "invalid_json")
	c.want(t, "DELETE", "/v1/me/mfa/totp", `{"code":"abc"}`, 422, "invalid_code")
	c.want(t, "DELETE", "/v1/me/mfa/totp", next, 422, "invalid_code")
	a.exec(t, "UPDATE mfa_credentials SET last_used_step = NULL") // instead of waiting for the next step
	c.want(t, "DELETE", "/v1/me/mfa/totp", code(t, secret, 0), 204, "")
	c.want(t, "DELETE", "/v1/me/mfa/totp", code(t, secret, 0), 409, "mfa_not_enabled")
	if me = c.want(t, "GET", "/v1/me", "", 200, ""); me.body["mfa_enabled"] != false || me.body["mfa_passed"] != false {
		t.Errorf("after disable = %s", me.raw)
	}

	// Guessing is stopped in the database, so it holds without Redis.
	secret = c.want(t, "POST", "/v1/me/mfa/totp", "", 201, "").s("secret")
	for range maxTOTPAttempts {
		c.want(t, "POST", "/v1/me/mfa/totp/confirm", `{"code":"abc"}`, 422, "invalid_code")
	}
	c.want(t, "POST", "/v1/me/mfa/totp/confirm", code(t, secret, 0), 429, "too_many_attempts")
}

func TestTOTPDailyCap(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	secret := c.want(t, "POST", "/v1/me/mfa/totp", "", 201, "").s("secret")
	c.csrf = c.want(t, "POST", "/v1/me/mfa/totp/confirm", code(t, secret, -1), 200, "").s("csrf_token")
	// Ages the short window, as if the guesser waited it out.
	wait := func() { a.exec(t, "UPDATE mfa_credentials SET window_start = now() - interval '1 hour'") }
	for i := range maxTOTPFailures {
		if i%maxTOTPAttempts == 0 {
			wait()
		}
		path, method := "/v1/auth/mfa", "POST"
		if i%2 == 0 {
			path, method = "/v1/me/mfa/totp", "DELETE" // one limit for both
		}
		c.want(t, method, path, `{"code":"abc"}`, 422, "invalid_code")
	}
	wait()
	c.want(t, "POST", "/v1/auth/mfa", code(t, secret, 0), 429, "too_many_attempts")
	c.want(t, "DELETE", "/v1/me/mfa/totp", code(t, secret, 0), 429, "too_many_attempts")
	if n := a.str(t, "SELECT count(*)::text FROM audit_log WHERE action = 'mfa.locked'"); n != "1" {
		t.Errorf("lockout audited %s times", n)
	}
	a.exec(t, "UPDATE mfa_credentials SET failed_since = now() - interval '25 hours'")
	c.csrf = c.want(t, "POST", "/v1/auth/mfa", code(t, secret, 0), 200, "").s("csrf_token")
	if n := a.str(t, "SELECT failures::text FROM mfa_credentials"); n != "0" {
		t.Errorf("a correct code counted as a failure: %s", n)
	}
}

func TestTokens(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	for name, body := range map[string]string{
		"no name": `{"scopes":["profile:read"]}`, "no scope": `{"name":"x","scopes":[]}`,
		"unknown scope": `{"name":"x","scopes":["admin"]}`, "too long lived": `{"name":"x","scopes":["profile:read"],"expires_in_days":366}`,
		"negative": `{"name":"x","scopes":["profile:read"],"expires_in_days":-1}`,
	} {
		if r := c.do(t, "POST", "/v1/me/tokens", body); r.status != 422 {
			t.Errorf("%s = %d %s", name, r.status, r.raw)
		}
	}
	made := c.want(t, "POST", "/v1/me/tokens", `{"name":"ci","scopes":["profile:read"]}`, 201, "")
	noProfile := c.want(t, "POST", "/v1/me/tokens", `{"name":"up","scopes":["version:write"]}`, 201, "")
	list := c.want(t, "GET", "/v1/me/tokens", "", 200, "")
	if len(list.body["items"].([]any)) != 2 || strings.Contains(list.raw, made.s("token")) || strings.Contains(list.raw, "hash") {
		t.Errorf("list = %s", list.raw)
	}
	if a.str(t, "SELECT count(*)::text FROM api_tokens WHERE token_hash = $1", []byte(made.s("token"))) != "0" {
		t.Error("token stored in clear")
	}

	cli := a.client()
	cli.bearer = made.s("token")
	me := cli.want(t, "GET", "/v1/me", "", 200, "")
	if me.body["csrf_token"] != nil {
		t.Error("tokens have no CSRF token")
	}
	if a.str(t, "SELECT (last_used_at IS NOT NULL)::text FROM api_tokens WHERE id = $1", made.s("id")) != "true" {
		t.Error("last_used_at not set")
	}
	cli.want(t, "POST", "/v1/me/tokens", `{"name":"x","scopes":["profile:read"]}`, 403, "insufficient_scope")
	cli.want(t, "DELETE", "/v1/me", "", 403, "insufficient_scope")
	cli.bearer = noProfile.s("token")
	cli.want(t, "GET", "/v1/me", "", 403, "insufficient_scope")

	a.login(t, "github", "bob").want(t, "DELETE", "/v1/me/tokens/"+made.s("id"), "", 404, "not_found")
	cli.bearer = made.s("token")
	a.exec(t, "UPDATE api_tokens SET expires_at = now() - interval '1 second' WHERE id = $1", made.s("id"))
	cli.want(t, "GET", "/v1/me", "", 401, "unauthenticated")
	c.want(t, "DELETE", "/v1/me/tokens/"+noProfile.s("id"), "", 204, "")
	cli.bearer = noProfile.s("token")
	cli.want(t, "GET", "/v1/me", "", 401, "unauthenticated")
}

// Every kind of caller against every protected route. The table is written out
// here on purpose, so that a changed rule fails the test.
func TestAccessMatrix(t *testing.T) {
	a := start(t)
	type caller struct {
		role       auth.Role
		mfa, token bool
	}
	callers := map[string]caller{
		"anonymous": {}, "user": {role: auth.RoleUser}, "creator": {role: auth.RoleCreator},
		"moderator without MFA": {role: auth.RoleModerator}, "moderator": {role: auth.RoleModerator, mfa: true},
		"admin without MFA": {role: auth.RoleAdmin}, "admin": {role: auth.RoleAdmin, mfa: true},
		"admin token": {role: auth.RoleAdmin, mfa: true, token: true},
	}
	// allowed lists who passes authorization; everyone else must get 401 or 403.
	people := []string{"user", "creator", "moderator without MFA", "moderator", "admin without MFA", "admin"}
	allowed := map[string][]string{
		"POST /v1/auth/logout":              people,
		"GET /v1/me":                        append(slices.Clone(people), "admin token"),
		"GET /v1/me/export":                 people,
		"DELETE /v1/me":                     people,
		"POST /v1/me/mfa/totp":              people,
		"POST /v1/me/mfa/totp/confirm":      people,
		"POST /v1/auth/mfa":                 people,
		"DELETE /v1/me/mfa/totp":            people,
		"GET /v1/me/accounts":               people,
		"POST /v1/me/accounts/pending":      people,
		"POST /v1/me/accounts/{provider}":   people,
		"DELETE /v1/me/accounts/{provider}": people,
		"GET /v1/me/sessions":               people,
		"DELETE /v1/me/sessions":            people,
		"DELETE /v1/me/sessions/{id}":       people,
		"GET /v1/me/tokens":                 people,
		"POST /v1/me/tokens":                people,
		"DELETE /v1/me/tokens/{id}":         people,
		"PUT /v1/users/{id}/role":           {"admin"},
		"PATCH /v1/me":                      people,
		"PUT /v1/me/avatar":                 people,
		"DELETE /v1/me/avatar":              people,
		"GET /v1/me/user-suggestions":       people,
		"GET /v1/users":                     {"admin"},
		"POST /v1/auth/launcher":            people,
		"DELETE /v1/auth/launcher/token":    append(slices.Clone(people), "admin token"),
		"GET /v1/me/skins":                  append(slices.Clone(people), "admin token"),
		"POST /v1/me/skins":                 append(slices.Clone(people), "admin token"),
		"PUT /v1/me/skins/active":           append(slices.Clone(people), "admin token"),
		"DELETE /v1/me/skins/{id}":          append(slices.Clone(people), "admin token"),
		"GET /v1/me/capes":                  append(slices.Clone(people), "admin token"),
		"POST /v1/me/capes":                 append(slices.Clone(people), "admin token"),
		"PUT /v1/me/capes/active":           append(slices.Clone(people), "admin token"),
		"DELETE /v1/me/capes/active":        append(slices.Clone(people), "admin token"),
		"DELETE /v1/me/capes/{id}":          append(slices.Clone(people), "admin token"),
		"POST /v1/me/offline-lease":         append(slices.Clone(people), "admin token"),
	}
	_, victim := a.seed(t, auth.RoleUser, false)
	protected := 0
	for _, rt := range (&api{}).routes() {
		if rt.rule == nil {
			continue
		}
		protected++
		who, known := allowed[rt.pattern]
		if !known {
			t.Errorf("%s is not in the access matrix", rt.pattern)
			continue
		}
		method, path, _ := strings.Cut(rt.pattern, " ")
		path = strings.ReplaceAll(path, "{id}", victim.String())
		path = strings.ReplaceAll(path, "{user}", victim.String())
		path = strings.ReplaceAll(path, "{provider}", "github")
		for name, k := range callers {
			c := a.client()
			if k.role != "" {
				c, _ = a.seed(t, k.role, k.mfa)
			}
			if k.token {
				made := c.want(t, "POST", "/v1/me/tokens", `{"name":"x","scopes":["profile:read","project:read","project:write","version:write","skin:write","player:write"]}`, 201, "")
				c = a.client()
				c.bearer = made.s("token")
			}
			r := c.do(t, method, path, `{"role":"creator"}`)
			denied := r.status == 401 || r.status == 403
			if denied == slices.Contains(who, name) || r.status >= 500 {
				t.Errorf("%s as %s = %d %s", rt.pattern, name, r.status, r.raw)
			}
			if name == "anonymous" && r.status != 401 {
				t.Errorf("%s anonymous = %d, want 401", rt.pattern, r.status)
			}
		}
	}
	if protected != len(allowed) {
		t.Errorf("%d protected routes, matrix has %d", protected, len(allowed))
	}
}

func TestRolesAndAudit(t *testing.T) {
	a := start(t)
	admin, adminID := a.seed(t, auth.RoleAdmin, true)
	user, userID := a.seed(t, auth.RoleUser, false)
	path := "/v1/users/" + userID.String() + "/role"
	admin.want(t, "PUT", path, `{"role":"root"}`, 422, "invalid_role")
	admin.want(t, "PUT", "/v1/users/"+uuid.NewString()+"/role", `{"role":"creator"}`, 404, "not_found")
	admin.want(t, "PUT", "/v1/users/x/role", `{"role":"creator"}`, 404, "not_found")
	admin.want(t, "PUT", "/v1/users/"+adminID.String()+"/role", `{"role":"user"}`, 409, "cannot_change_own_role")
	admin.want(t, "PUT", path, `{"role":"moderator"}`, 200, "")
	if me := user.want(t, "GET", "/v1/me", "", 200, ""); me.s("role") != "moderator" {
		t.Errorf("me = %s", me.raw)
	}
	got := a.str(t, "SELECT actor_id || ' ' || action || ' ' || target_id || ' ' || (data->>'old') || ' ' || (data->>'new') FROM audit_log")
	if want := adminID.String() + " user.role_changed " + userID.String() + " user moderator"; got != want {
		t.Errorf("audit = %q", got)
	}
	for _, sql := range []string{"UPDATE audit_log SET action = 'x'", "DELETE FROM audit_log", "TRUNCATE audit_log"} {
		if _, err := a.pool.Exec(t.Context(), sql); err == nil {
			t.Errorf("%s succeeded", sql)
		}
	}
}

// Teams are made of ids; people know names.
func TestFindUser(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "Alice")
	id := c.want(t, "GET", "/v1/me", "", 200, "").s("id")
	for _, who := range []string{"alice", "ALICE", id} {
		r := a.client().want(t, "GET", "/v1/users/"+who, "", 200, "")
		if r.s("id") != id || r.s("username") != "Alice" || len(r.body) != 5 { // and display_name, avatar_url, created_at
			t.Errorf("%s = %s", who, r.raw)
		}
	}
	for _, who := range []string{"nobody", uuid.NewString(), "a%00b"} {
		c.want(t, "GET", "/v1/users/"+who, "", 404, "not_found")
	}
	gone, goneID := a.seed(t, auth.RoleUser, false)
	gone.want(t, "DELETE", "/v1/me", "", 204, "")
	c.want(t, "GET", "/v1/users/"+goneID.String(), "", 404, "not_found")
	c.want(t, "GET", "/v1/users/deleted-"+goneID.String(), "", 404, "not_found")
}

func TestGrantAdmin(t *testing.T) {
	a := start(t)
	a.login(t, "github", "Owner")
	if err := grantAdmin(t.Context(), a.pool, []string{"nobody"}); err == nil {
		t.Error("unknown user accepted")
	}
	if err := grantAdmin(t.Context(), a.pool, nil); err == nil {
		t.Error("missing argument accepted")
	}
	if err := grantAdmin(t.Context(), a.pool, []string{"owner"}); err != nil {
		t.Fatal(err)
	}
	if a.str(t, "SELECT role FROM users") != "admin" || a.str(t, "SELECT count(*)::text FROM audit_log") != "1" {
		t.Error("not granted or not audited")
	}
}

func TestResetMFA(t *testing.T) {
	a := start(t)
	admin, id := a.seed(t, auth.RoleAdmin, true)
	name := a.str(t, "SELECT username FROM users WHERE id = $1", id)
	if err := resetMFA(t.Context(), a.pool, []string{"nobody"}); err == nil {
		t.Error("unknown user accepted")
	}
	if err := resetMFA(t.Context(), a.pool, nil); err == nil {
		t.Error("missing argument accepted")
	}
	if err := resetMFA(t.Context(), a.pool, []string{strings.ToUpper(name)}); err != nil {
		t.Fatal(err)
	}
	// Whoever held the old factor is signed out.
	admin.want(t, "GET", "/v1/me", "", 401, "unauthenticated")
	if a.str(t, "SELECT count(*)::text FROM mfa_credentials") != "0" ||
		a.str(t, "SELECT count(*)::text FROM audit_log WHERE action = 'mfa.reset' AND actor_id IS NULL") != "1" {
		t.Error("not reset or not audited")
	}
	if err := resetMFA(t.Context(), a.pool, []string{name}); err == nil {
		t.Error("reset without two-factor reported success")
	}
}

func TestExportAndDelete(t *testing.T) {
	a := start(t)
	c := a.login(t, "discord", "carol")
	token := c.want(t, "POST", "/v1/me/tokens", `{"name":"ci","scopes":["profile:read"]}`, 201, "").s("token")
	id := c.want(t, "GET", "/v1/me", "", 200, "").s("id")
	r := c.want(t, "GET", "/v1/me/export", "", 200, "")
	for _, want := range []string{id, "carol", "discord", `"ci"`, "carol@example.test"} {
		if !strings.Contains(r.raw, want) {
			t.Errorf("export lacks %s: %s", want, r.raw)
		}
	}
	for _, secret := range []string{token, c.cookies[auth.SessionCookie], c.csrf, "hash", "secret"} {
		if strings.Contains(r.raw, secret) {
			t.Errorf("export leaks %q", secret)
		}
	}
	session := c.cookies[auth.SessionCookie]
	c.want(t, "DELETE", "/v1/me", "", 204, "")
	c.cookies[auth.SessionCookie] = session
	c.want(t, "GET", "/v1/me", "", 401, "")
	cli := a.client()
	cli.bearer = token
	cli.want(t, "GET", "/v1/me", "", 401, "")
	left := a.str(t, `SELECT (SELECT count(*) FROM oauth_accounts) + (SELECT count(*) FROM user_avatars) + (SELECT count(*) FROM sessions) +
		(SELECT count(*) FROM api_tokens) + (SELECT count(*) FROM mfa_credentials)`)
	if left != "0" {
		t.Errorf("%s rows left", left)
	}
	if row := a.str(t, "SELECT username || '|' || display_name || '|' || avatar_url || '|' || (deleted_at IS NOT NULL) FROM users"); strings.Contains(row, "carol") || !strings.HasSuffix(row, "||true") {
		t.Errorf("user row = %q", row)
	}
	if got := a.str(t, "SELECT payload->'data'->>'user_id' FROM outbox WHERE subject = 'identity.user.deleted.v1'"); got != id {
		t.Errorf("event for %q", got)
	}
	again := a.login(t, "discord", "carol").want(t, "GET", "/v1/me", "", 200, "")
	if again.s("id") == id || again.s("username") != "carol" {
		t.Errorf("after delete = %s", again.raw)
	}
}

func TestIntrospection(t *testing.T) {
	a := start(t)
	in, err := auth.Dial(a.grpc)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	introspect := func(c auth.Credential) (auth.Principal, error) { return in.Introspect(t.Context(), c) }

	c, id := a.seed(t, auth.RoleAdmin, false)
	session := auth.Credential{Session: c.cookies[auth.SessionCookie]}
	p, err := introspect(session)
	if err != nil || p.UserID != id || p.Role != auth.RoleCreator || p.MFA || p.CSRF != c.csrf {
		t.Errorf("admin without MFA = %+v %v", p, err)
	}
	mfa, _ := a.seed(t, auth.RoleAdmin, true)
	p, err = introspect(auth.Credential{Session: mfa.cookies[auth.SessionCookie]})
	if err != nil || p.Role != auth.RoleAdmin || !p.MFA {
		t.Errorf("admin = %+v %v", p, err)
	}
	made := mfa.want(t, "POST", "/v1/me/tokens", `{"name":"x","scopes":["project:read"]}`, 201, "")
	p, err = introspect(auth.Credential{Token: made.s("token")})
	if err != nil || p.Role != auth.RoleCreator || !p.Token || !slices.Equal(p.Scopes, []string{"project:read"}) || p.CSRF != "" || p.MFA {
		t.Errorf("admin token = %+v %v", p, err)
	}
	a.exec(t, "UPDATE sessions SET mfa_passed = false")
	if p, err = introspect(auth.Credential{Session: mfa.cookies[auth.SessionCookie]}); err != nil || !p.MFAPending {
		t.Errorf("pending = %+v %v", p, err)
	}
	a.exec(t, "UPDATE sessions SET expires_at = now()")
	for _, cred := range []auth.Credential{session, {Token: "mk_nope"}, {Session: made.s("token")}, {Token: c.cookies[auth.SessionCookie]}, {}} {
		if _, err := introspect(cred); err != auth.ErrUnauthenticated {
			t.Errorf("%+v: %v", cred, err)
		}
	}
}

func TestAuthRateLimit(t *testing.T) {
	a := start(t, func(s *settings) { s.AuthPerIP = 3 })
	c := a.client()
	for range 3 {
		c.want(t, "GET", "/v1/auth/github/start", "", 302, "")
	}
	if r := c.want(t, "GET", "/v1/auth/github/start", "", 429, "rate_limited"); r.header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	// Looking at the sign-in page is no attempt to sign in.
	for range 4 {
		c.want(t, "GET", "/v1/auth/providers", "", 200, "")
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	patterns := []string{"GET /healthz", "GET /readyz"}
	for _, rt := range (&api{}).routes() {
		patterns = append(patterns, rt.pattern)
	}
	for _, p := range patterns {
		method, path, _ := strings.Cut(p, " ")
		if doc.Paths[path][strings.ToLower(method)] == nil {
			t.Errorf("api/openapi.yaml lacks %s", p)
		}
	}
}
