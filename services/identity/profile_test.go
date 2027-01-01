package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/picture"
)

func drawn(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{200, 30, 30, 255}
			if x >= w/2 {
				c = color.NRGBA{30, 30, 200, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestProvidersAreListed(t *testing.T) {
	a := start(t, func(s *settings) { delete(s.Providers, "google") })
	r := a.client().want(t, "GET", "/v1/auth/providers", "", 200, "")
	if r.raw = strings.TrimSpace(r.raw); r.raw != `{"items":["github","discord","gitlab","microsoft","modrinth","steam"]}` {
		t.Errorf("providers = %s", r.raw)
	}
}

// Google and Microsoft know people by their legal name, which must not become public.
func TestRealNamesStayPrivate(t *testing.T) {
	a := start(t)
	for _, provider := range []string{"google", "microsoft"} {
		c := a.client()
		r := c.want(t, "GET", c.begin(t, provider, "Jane Doe", "/projects?a=b"), "", 303, "")
		if got := r.header.Get("Location"); got != web+"/settings?next=%2Fprojects%3Fa%3Db&welcome=1" {
			t.Errorf("%s: a new account is sent to %q", provider, got)
		}
		me := c.want(t, "GET", "/v1/me", "", 200, "")
		// The proof is random, and spells it now and then.
		told := strings.ReplaceAll(me.raw, me.s("csrf_token"), "")
		if !strings.HasPrefix(me.s("username"), "player-") || strings.Contains(strings.ToLower(told), "doe") || me.s("avatar_url") != "" {
			t.Errorf("%s: me = %s", provider, me.raw)
		}
		c = a.client()
		r = c.want(t, "GET", c.begin(t, provider, "Jane Doe", "/projects"), "", 303, "")
		if got := r.header.Get("Location"); got != web+"/projects" {
			t.Errorf("%s: the second time goes to %q", provider, got)
		}
		if again := c.want(t, "GET", "/v1/me", "", 200, ""); again.s("id") != me.s("id") {
			t.Errorf("%s made a second account", provider)
		}
	}
}

// steam goes through Steam's OpenID page; tamper changes what comes back.
func (c *client) steam(t *testing.T, login string, tamper func(url.Values)) string {
	t.Helper()
	r := c.want(t, "GET", "/v1/auth/steam/start?redirect=%2Fx", "", 302, "")
	res, err := noRedirect.Get(r.header.Get("Location") + "&login=" + url.QueryEscape(login))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	cb, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != 302 {
		t.Fatalf("steam: %d %v", res.StatusCode, err)
	}
	q := cb.Query()
	if tamper != nil {
		tamper(q)
	}
	cb.RawQuery = q.Encode()
	return cb.RequestURI()
}

func TestSteam(t *testing.T) {
	a := start(t)
	c := a.client()
	cb := c.steam(t, "Gordon", nil)
	flow := c.cookies[flowCookie]
	if got := c.want(t, "GET", cb, "", 303, "").header.Get("Location"); got != web+"/x" {
		t.Errorf("redirect = %q", got)
	}
	me := c.want(t, "GET", "/v1/me", "", 200, "")
	if me.s("username") != "Gordon" || me.s("avatar_url") == "" {
		t.Errorf("me = %s", me.raw)
	}
	// Even with the flow cookie back, Steam confirms an answer once.
	c.cookies[flowCookie] = flow
	c.want(t, "GET", cb, "", 400, "login_failed")

	for name, tamper := range map[string]func(url.Values){
		"another account": func(q url.Values) {
			q.Set("openid.claimed_id", strings.TrimRight(q.Get("openid.claimed_id"), "0123456789")+"76561190000000001")
		},
		"another host":      func(q url.Values) { q.Set("openid.claimed_id", "https://evil.example/openid/id/76561190000000001") },
		"another end point": func(q url.Values) { q.Set("openid.op_endpoint", "https://evil.example/openid/login") },
		"another site":      func(q url.Values) { q.Set("openid.return_to", "https://evil.example/") },
		"unsigned account":  func(q url.Values) { q.Set("openid.signed", "op_endpoint,return_to,response_nonce") },
		"two accounts":      func(q url.Values) { q.Add("openid.claimed_id", "x") },
		"nothing":           func(q url.Values) { q.Del("openid.sig") },
	} {
		c := a.client()
		if r := c.do(t, "GET", c.steam(t, "Alyx", tamper), ""); r.status != 400 || r.s("code") != "login_failed" {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	c = a.client()
	c.accept = "text/html"
	r := c.want(t, "GET", c.steam(t, "Alyx", func(q url.Values) {
		q.Set("openid.mode", "cancel")
	}), "", 303, "")
	if got := r.header.Get("Location"); got != web+"/signin?next=%2Fx&problem=cancelled" {
		t.Errorf("cancelled: %q", got)
	}
	if n := a.str(t, "SELECT count(*)::text FROM users"); n != "1" {
		t.Errorf("%s users", n)
	}
}

func TestAvatar(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	get := func() (response, image.Image) {
		t.Helper()
		path := c.want(t, "GET", "/v1/me", "", 200, "").s("avatar_url")
		if path == "" {
			return response{}, nil
		}
		r := a.client().want(t, "GET", path, "", 200, "")
		img, err := jpeg.Decode(strings.NewReader(r.raw))
		if err != nil || r.header.Get("Content-Type") != "image/jpeg" || !strings.Contains(r.header.Get("Cache-Control"), "immutable") {
			t.Fatalf("%s: %v %v", path, err, r.header)
		}
		return r, img
	}
	// The provider's picture is copied; its address is not given to anybody.
	if _, img := get(); img == nil || img.Bounds().Dx() != 256 {
		t.Fatal("the picture of the provider was not copied")
	}
	if me := c.want(t, "GET", "/v1/me", "", 200, ""); strings.Contains(me.raw, "http") {
		t.Errorf("me = %s", me.raw)
	}

	c.want(t, "PUT", "/v1/me/avatar", drawn(t, 600, 300), 200, "")
	_, img := get()
	if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 256 {
		t.Fatalf("size %v", b)
	}
	// Cut from the middle: still red on the left and blue on the right.
	if r, _, b, _ := img.At(20, 128).RGBA(); r < b {
		t.Error("the left is not red")
	}
	if r, _, b, _ := img.At(236, 128).RGBA(); r > b {
		t.Error("the right is not blue")
	}
	// Small ones are not blown up.
	c.want(t, "PUT", "/v1/me/avatar", drawn(t, 40, 64), 200, "")
	if _, img = get(); img.Bounds().Dx() != 40 {
		t.Errorf("size %v", img.Bounds())
	}
	c.want(t, "PUT", "/v1/me/avatar", "<svg onload=alert(1)>", 422, "invalid_image")
	c.want(t, "PUT", "/v1/me/avatar", drawn(t, 4000, 2000), 422, "invalid_image")
	c.want(t, "PUT", "/v1/me/avatar", strings.Repeat("x", picture.MaxBytes+1), 413, "body_too_large")

	c.want(t, "DELETE", "/v1/me/avatar", "", 204, "")
	if _, img = get(); img != nil {
		t.Error("still there")
	}
	id := c.want(t, "GET", "/v1/me", "", 200, "").s("id")
	a.client().want(t, "GET", "/v1/users/"+id+"/avatar", "", 404, "not_found")
	// Removed stays removed: signing in does not bring the provider's back.
	if again := a.login(t, "github", "alice").want(t, "GET", "/v1/me", "", 200, ""); again.s("avatar_url") != "" {
		t.Errorf("me = %s", again.raw)
	}
}

// identity must not fetch whatever address a provider's answer contains.
func TestAvatarHosts(t *testing.T) {
	p := providerConfig{UserURL: "https://gitlab.example.org/api/v4/user"}
	for address, want := range map[string]bool{
		"https://avatars.githubusercontent.com/u/1?v=4":      true,
		"https://cdn.discordapp.com/avatars/1/a.png":         true,
		"https://avatars.steamstatic.com/a_full.jpg":         true,
		"https://secure.gravatar.com/avatar/a?s=80":          true,
		"https://gitlab.example.org/uploads/a.png":           true,
		"http://gitlab.example.org/uploads/a.png":            false,
		"http://avatars.githubusercontent.com/u/1":           false,
		"https://avatars.githubusercontent.com.evil.example": false,
		"https://avatars.githubusercontent.com:8443/u/1":     false,
		"https://user@169.254.169.254/latest":                false,
		"http://localhost/":                                  false,
		"":                                                   false,
	} {
		if allowedAvatar(p, address) != want {
			t.Errorf("%q: want %v", address, want)
		}
	}
}

func TestEditProfile(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	a.login(t, "github", "bob")
	r := c.want(t, "PATCH", "/v1/me", `{"username":"Alice_2","display_name":"  Alice  "}`, 200, "")
	if r.s("username") != "Alice_2" || r.s("display_name") != "Alice" {
		t.Errorf("changed to %s", r.raw)
	}
	c.want(t, "PATCH", "/v1/me", `{"display_name":""}`, 200, "")
	if me := c.want(t, "GET", "/v1/me", "", 200, ""); me.s("username") != "Alice_2" || me.s("display_name") != "" {
		t.Errorf("me = %s", me.raw)
	}
	c.want(t, "PATCH", "/v1/me", `{"username":"BOB"}`, 409, "username_taken")
	for _, name := range []string{"ab", strings.Repeat("a", 33), "a b c", "deleted-x", "ünal", strings.ReplaceAll(uuid.NewString(), "-", "")} {
		c.want(t, "PATCH", "/v1/me", `{"username":"`+name+`"}`, 422, "invalid_username")
	}
	c.want(t, "PATCH", "/v1/me", `{"display_name":"`+strings.Repeat("a", 65)+`"}`, 422, "invalid_display_name")
	c.want(t, "PATCH", "/v1/me", `{"display_name":"a\u202eb"}`, 422, "invalid_display_name")
}

func TestListUsers(t *testing.T) {
	a := start(t)
	admin, _ := a.seed(t, auth.RoleAdmin, true)
	for _, name := range []string{"alice", "alan", "bob"} {
		a.login(t, "github", name)
	}
	names := func(query string) (out []string, next string) {
		t.Helper()
		r := admin.want(t, "GET", "/v1/users?"+query, "", http.StatusOK, "")
		for _, i := range r.body["items"].([]any) {
			out = append(out, i.(map[string]any)["username"].(string))
		}
		return out, r.s("next_cursor")
	}
	if got, _ := names("q=AL"); strings.Join(got, " ") != "alan alice" {
		t.Errorf("q=AL: %v", got)
	}
	if got, _ := names("q=%25"); len(got) != 0 {
		t.Errorf("q=%%: %v", got)
	}
	// What an administrator should know before giving somebody more rights.
	for _, i := range admin.want(t, "GET", "/v1/users", "", http.StatusOK, "").body["items"].([]any) {
		m := i.(map[string]any)
		if m["username"] == "alice" && (fmt.Sprint(m["providers"]) != "[github]" || m["mfa"] != false || m["last_sign_in"] == nil) {
			t.Errorf("alice: %v", m)
		}
		if m["role"] == "admin" && m["mfa"] != true {
			t.Errorf("admin: %v", m)
		}
	}
	first, next := names("limit=2")
	second, end := names("limit=2&cursor=" + next)
	if len(first) != 2 || len(second) != 2 || first[1] == second[0] || end != "" {
		t.Errorf("pages %v %v %q", first, second, end)
	}
	admin.want(t, "GET", "/v1/users?cursor=x", "", 422, "invalid_cursor")
}

// Anybody signed in may complete a name, from its second letter on.
func TestUserSuggestions(t *testing.T) {
	a := start(t)
	c, _ := a.seed(t, auth.RoleUser, false)
	for _, name := range []string{"alice", "alan", "bob"} {
		a.login(t, "github", name)
	}
	var names []string
	for _, i := range c.want(t, "GET", "/v1/me/user-suggestions?q=AL", "", 200, "").body["items"].([]any) {
		names = append(names, i.(map[string]any)["username"].(string))
	}
	if strings.Join(names, " ") != "alan alice" {
		t.Errorf("q=AL: %v", names)
	}
	c.want(t, "GET", "/v1/me/user-suggestions?q=a", "", 422, "invalid_query")
}
