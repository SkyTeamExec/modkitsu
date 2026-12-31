package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

func pkce() (verifier, challenge string) {
	verifier = newSecret()
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestLauncherSignIn(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	verifier, challenge := pkce()
	for _, bad := range []string{"", "short", challenge + "=", strings.Repeat("ü", 22)} {
		c.want(t, "POST", "/v1/auth/launcher", `{"challenge":"`+bad+`"}`, 422, "invalid_challenge")
	}
	code := c.want(t, "POST", "/v1/auth/launcher", `{"challenge":"`+challenge+`"}`, 200, "").s("code")

	launcher := a.client()
	other, _ := pkce()
	for name, body := range map[string]string{
		"another verifier": `{"code":"` + code + `","verifier":"` + other + `","system":"Linux"}`,
		"no verifier":      `{"code":"` + code + `","system":"Linux"}`,
		"another code":     `{"code":"` + newSecret() + `","verifier":"` + verifier + `","system":"Linux"}`,
		"no code":          `{"verifier":"` + verifier + `"}`,
	} {
		if r := launcher.do(t, "POST", "/v1/auth/launcher/token", body); r.status != 422 || r.s("code") != "invalid_code" {
			t.Errorf("%s = %d %s", name, r.status, r.raw)
		}
	}
	launcher.want(t, "POST", "/v1/auth/launcher/token", `{"code":"`+code+`","verifier":"`+verifier+`","system":"<Linux>"}`, 422, "invalid_system")
	launcher.bearer = launcher.want(t, "POST", "/v1/auth/launcher/token", `{"code":"`+code+`","verifier":"`+verifier+`","system":"Linux"}`, 201, "").s("token")
	if me := launcher.want(t, "GET", "/v1/me", "", 200, ""); me.s("username") != "alice" || me.s("role") != "user" {
		t.Errorf("me = %s", me.raw)
	}
	// Its owner sees it on the site and can end it there.
	if list := c.want(t, "GET", "/v1/me/tokens", "", 200, ""); !strings.Contains(list.raw, `"ModKitsu Launcher on Linux"`) {
		t.Errorf("tokens = %s", list.raw)
	}
	// It is for skins, the name and the name to play offline with only.
	launcher.want(t, "GET", "/v1/me/skins", "", 200, "")
	launcher.want(t, "POST", "/v1/me/offline-lease", `{"nonce":"aaaaaaaaaaaaaaaaaaaaaa"}`, 200, "")
	launcher.want(t, "PATCH", "/v1/me", `{"username":"mallory"}`, 403, "insufficient_scope")
	launcher.want(t, "POST", "/v1/auth/launcher", `{"challenge":"`+challenge+`"}`, 403, "insufficient_scope")
	launcher.want(t, "DELETE", "/v1/auth/launcher/token", "", 204, "")
	launcher.want(t, "GET", "/v1/me", "", 401, "unauthenticated")
	c.want(t, "DELETE", "/v1/auth/launcher/token", "", 422, "no_token")
}

func TestLauncherCodeExpires(t *testing.T) {
	a := start(t)
	id := a.login(t, "github", "alice").want(t, "GET", "/v1/me", "", 200, "").s("id")
	verifier, challenge := pkce()
	key := &api{settings: settings{Key: []byte(strings.Repeat("k", 32))}} // as in start
	for left, status := range map[time.Duration]int{time.Minute: 201, -time.Second: 422} {
		code, err := key.launcherCode(launcherGrant{User: uuid.MustParse(id), Challenge: challenge, Until: time.Now().Add(left)})
		if err != nil {
			t.Fatal(err)
		}
		a.client().want(t, "POST", "/v1/auth/launcher/token", `{"code":"`+code+`","verifier":"`+verifier+`","system":"Windows"}`, status, "")
	}
}

// The site opens in the launcher too, but only if that was asked for and allowed.
func TestLauncherOpensTheSite(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	verifier, challenge := pkce()
	for _, site := range []bool{false, true} {
		code := c.want(t, "POST", "/v1/auth/launcher", fmt.Sprintf(`{"challenge":"%s","site":%t}`, challenge, site), 200, "").s("code")
		launcher := a.client()
		token := launcher.want(t, "POST", "/v1/auth/launcher/token", `{"code":"`+code+`","verifier":"`+verifier+`","system":"Linux"}`, 201, "").s("token")
		want := 401
		if site {
			want = 200
		}
		launcher.want(t, "GET", "/v1/me/sessions", "", want, "")
		if !site {
			continue
		}
		if list := launcher.do(t, "GET", "/v1/me/sessions", "").raw; !strings.Contains(list, "ModKitsu Launcher on Linux") {
			t.Errorf("sessions = %s", list)
		}
		session := launcher.cookies[auth.SessionCookie]
		mallory := a.login(t, "github", "mallory")
		mallory.want(t, "GET", "/v1/me", "", 200, "")
		end := a.client()
		end.bearer = token
		// Signing out ends both, and nobody else's session.
		end.want(t, "DELETE", "/v1/auth/launcher/token", `{"session":"`+mallory.cookies[auth.SessionCookie]+`"}`, 204, "")
		mallory.want(t, "GET", "/v1/me", "", 200, "")
		launcher.want(t, "GET", "/v1/me/sessions", "", 200, "")
		code = c.want(t, "POST", "/v1/auth/launcher", `{"challenge":"`+challenge+`"}`, 200, "").s("code")
		end.bearer = a.client().want(t, "POST", "/v1/auth/launcher/token", `{"code":"`+code+`","verifier":"`+verifier+`","system":"Linux"}`, 201, "").s("token")
		end.want(t, "DELETE", "/v1/auth/launcher/token", `{"session":"`+session+`"}`, 204, "")
		launcher.want(t, "GET", "/v1/me/sessions", "", 401, "")
	}
}

// skinFile has a picture's text next to its pixels, which must not be kept.
func skinFile(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.SetNRGBA(8, 8, color.NRGBA{200, 100, 50, 255})
	img.SetNRGBA(40, 8, color.NRGBA{10, 20, 30, 128})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	const head = 8 + 25 // signature and IHDR
	body := []byte("tEXtComment\x00Home")
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(body)-4))
	chunk = binary.BigEndian.AppendUint32(append(chunk, body...), crc32.ChecksumIEEE(body))
	return b.String()[:head] + string(chunk) + b.String()[head:]
}

func TestSkins(t *testing.T) {
	a := start(t)
	c, bob := a.login(t, "github", "alice"), a.login(t, "github", "bob")
	id := c.want(t, "GET", "/v1/me", "", 200, "").s("id")
	a.client().want(t, "GET", "/v1/users/"+id+"/skin", "", 404, "not_found")
	for name, body := range map[string]string{
		"not a picture": "<svg/>", "a photo": drawn(t, 600, 300), "nearly": skinFile(t, 64, 63), "too large": skinFile(t, 128, 128), "cut off": skinFile(t, 64, 64)[:150],
	} {
		if r := c.do(t, "POST", "/v1/me/skins?name=x&slim=false", body); r.status != 422 || r.s("code") != "invalid_skin" {
			t.Errorf("%s = %d %s", name, r.status, r.raw)
		}
	}
	c.want(t, "POST", "/v1/me/skins?name=x&slim=false", strings.Repeat("x", maxSkinBytes+1), 413, "body_too_large")
	c.want(t, "POST", "/v1/me/skins?name=&slim=false", skinFile(t, 64, 64), 422, "invalid_name")
	c.want(t, "POST", "/v1/me/skins?name=x&slim=false&edition=pocket", skinFile(t, 64, 64), 422, "invalid_edition")
	// A skin for Bedrock is kept and never worn here.
	stone := c.want(t, "POST", "/v1/me/skins?name=stone&slim=false&edition=bedrock", skinFile(t, 64, 64), 201, "")
	if stone.s("edition") != "bedrock" {
		t.Errorf("edition = %q", stone.s("edition"))
	}
	c.want(t, "PUT", "/v1/me/skins/active", `{"id":"`+stone.s("id")+`"}`, 404, "not_found")
	c.want(t, "DELETE", "/v1/me/skins/"+stone.s("id"), "", 204, "")
	c.want(t, "POST", "/v1/me/skins?name=a%0Ab&slim=false", skinFile(t, 64, 64), 422, "invalid_name")
	c.want(t, "POST", "/v1/me/skins?name=x&slim=maybe", skinFile(t, 64, 64), 422, "invalid_model")

	first := c.want(t, "POST", "/v1/me/skins?slim=true&name="+url.QueryEscape("Fox é"), skinFile(t, 64, 64), 201, "")
	old := c.want(t, "POST", "/v1/me/skins?name=Old&slim=false", skinFile(t, 64, 32), 201, "")
	if first.body["active"] != false || first.body["slim"] != true || first.s("name") != "Fox é" {
		t.Errorf("made = %s", first.raw)
	}
	got := a.client().want(t, "GET", first.s("url"), "", 200, "")
	if got.header.Get("Content-Type") != "image/png" || !strings.Contains(got.header.Get("Cache-Control"), "immutable") || strings.Contains(got.raw, "Home") {
		t.Errorf("picture: %v", got.header)
	}
	img, err := png.Decode(strings.NewReader(got.raw))
	if err != nil || img.Bounds().Dx() != 64 || img.At(8, 8) != (color.NRGBA{200, 100, 50, 255}) || img.At(40, 8) != (color.NRGBA{10, 20, 30, 128}) {
		t.Errorf("the picture changed: %v", err)
	}

	for _, s := range []response{first, old} {
		c.want(t, "PUT", "/v1/me/skins/active", `{"id":"`+s.s("id")+`"}`, 204, "")
		if worn := a.client().want(t, "GET", "/v1/users/"+id+"/skin", "", 200, ""); worn.s("url") != s.s("url") || worn.body["slim"] != s.body["slim"] {
			t.Errorf("worn = %s", worn.raw)
		}
	}

	// Capes are apart from skins, and go away without one taking their place.
	c.want(t, "POST", "/v1/me/capes?name=Square", skinFile(t, 64, 64), 422, "invalid_cape")
	c.want(t, "POST", "/v1/me/capes?name=Red", skinFile(t, 64, 32), 422, "invalid_cape")
	ours, err := os.ReadFile("testdata/cape.png")
	if err != nil {
		t.Fatal(err)
	}
	cape := c.want(t, "POST", "/v1/me/capes?name=ModKitsu", string(ours), 201, "")
	if again := c.want(t, "POST", "/v1/me/capes?name=ModKitsu", string(ours), 201, ""); again.s("id") != cape.s("id") {
		t.Errorf("the same cape is kept twice: %s", again.raw)
	}
	c.want(t, "PUT", "/v1/me/skins/active", `{"id":"`+cape.s("id")+`"}`, 404, "not_found")
	c.want(t, "PUT", "/v1/me/capes/active", `{"id":"`+old.s("id")+`"}`, 404, "not_found")
	c.want(t, "DELETE", "/v1/me/skins/"+cape.s("id"), "", 404, "not_found")
	bob.want(t, "PUT", "/v1/me/capes/active", `{"id":"`+cape.s("id")+`"}`, 404, "not_found")
	if r := a.client().want(t, "GET", "/v1/users/"+id+"/skin", "", 200, ""); r.body["cape"] != nil {
		t.Errorf("a cape nobody put on: %s", r.raw)
	}
	c.want(t, "PUT", "/v1/me/capes/active", `{"id":"`+cape.s("id")+`"}`, 204, "")
	if r := a.client().want(t, "GET", "/v1/users/"+id+"/skin", "", 200, ""); r.s("url") != old.s("url") || r.s("cape") != cape.s("url") {
		t.Errorf("worn with a cape = %s", r.raw)
	}
	a.client().want(t, "GET", cape.s("url"), "", 200, "")
	for path, n := range map[string]int{"/v1/me/skins": 2, "/v1/me/capes": 1} {
		if r := c.want(t, "GET", path, "", 200, ""); len(r.body["items"].([]any)) != n {
			t.Errorf("%s = %s", path, r.raw)
		}
	}
	bob.want(t, "DELETE", "/v1/me/capes/active", "", 204, "")
	c.want(t, "DELETE", "/v1/me/capes/active", "", 204, "")
	if r := a.client().want(t, "GET", "/v1/users/"+id+"/skin", "", 200, ""); r.body["cape"] != nil {
		t.Errorf("a cape that was taken off: %s", r.raw)
	}
	c.want(t, "DELETE", "/v1/me/capes/"+cape.s("id"), "", 204, "")

	bob.want(t, "PUT", "/v1/me/skins/active", `{"id":"`+first.s("id")+`"}`, 404, "not_found")
	bob.want(t, "DELETE", "/v1/me/skins/"+first.s("id"), "", 404, "not_found")
	if r := bob.want(t, "GET", "/v1/me/skins", "", 200, ""); len(r.body["items"].([]any)) != 0 {
		t.Errorf("bob has %s", r.raw)
	}
	if r := c.want(t, "GET", "/v1/me/export", "", 200, ""); !strings.Contains(r.raw, "Fox é") {
		t.Error("the export lacks skins")
	}
	c.want(t, "DELETE", "/v1/me/skins/"+old.s("id"), "", 204, "")
	a.client().want(t, "GET", old.s("url"), "", 404, "not_found")
	a.client().want(t, "GET", "/v1/users/"+id+"/skin", "", 404, "not_found")
	for range maxSkins - 1 {
		c.want(t, "POST", "/v1/me/skins?name=x&slim=false", skinFile(t, 64, 64), 201, "")
	}
	c.want(t, "POST", "/v1/me/skins?name=x&slim=false", skinFile(t, 64, 64), 409, "too_many_skins")
	c.want(t, "DELETE", "/v1/me", "", 204, "")
	a.client().want(t, "GET", first.s("url"), "", 404, "not_found")
}

func TestNamesAreHeld(t *testing.T) {
	a := start(t)
	c, bob := a.login(t, "github", "alice"), a.login(t, "github", "bob")
	rename := func(c *client, name string, status int, code string) {
		t.Helper()
		c.want(t, "PATCH", "/v1/me", `{"username":"`+name+`"}`, status, code)
	}
	rename(c, "ModKitsu", 422, "invalid_username")
	// Whoever is new may still look for a name.
	rename(c, "alicia", 200, "")
	rename(c, "alice", 200, "")
	a.exec(t, "UPDATE users SET created_at = now() - interval '2 days'")
	rename(c, "alice", 200, "")
	rename(c, "alicia", 200, "")
	// Capitals are how somebody writes a name, no other name: that would let people pass for each other.
	rename(c, "Alicia", 200, "")
	rename(c, "ALICIA", 200, "")
	rename(bob, "aLICIA", 409, "username_taken")
	rename(bob, "Alice", 409, "username_taken")
	if name := a.login(t, "discord", "Alicia").want(t, "GET", "/v1/me", "", 200, "").s("username"); !strings.HasPrefix(name, "Alicia-") {
		t.Errorf("a new account got the name %q", name)
	}
	rename(c, "alicia", 200, "")
	rename(bob, "alice", 409, "username_taken")
	rename(c, "alison", 409, "renamed_recently")
	// With the address of the other alice they would be asked whether to link the two (pending_test.go).
	a.exec(t, "UPDATE oauth_accounts SET email = ''")
	if name := a.login(t, "discord", "alice").want(t, "GET", "/v1/me", "", 200, "").s("username"); !strings.HasPrefix(name, "alice-") {
		t.Errorf("a new account got the held name %q", name)
	}
	rename(c, "alice", 200, "")
	rename(bob, "alicia", 200, "") // free again, and bob now holds his
	rename(c, "bob", 409, "username_taken")
	// Once a week, and what was given up stays held for longer than that.
	week := "UPDATE users SET renamed_at = renamed_at - interval '7 days'"
	rename(c, "alison", 409, "renamed_recently")
	if after := c.want(t, "GET", "/v1/me", "", 200, "").s("rename_after"); after == "" {
		t.Error("nobody is told when the next name can be taken")
	}
	a.exec(t, week)
	rename(c, "alison", 200, "")
	a.exec(t, week)
	rename(c, "alina", 200, "")
	for _, name := range []string{"alice", "alison"} {
		rename(bob, name, 409, "username_taken")
	}
	a.exec(t, "UPDATE former_names SET held_until = now()")
	a.exec(t, week)
	if after := c.want(t, "GET", "/v1/me", "", 200, "").s("rename_after"); after != "" {
		t.Errorf("rename_after = %q a week later", after)
	}
	rename(c, "bob", 200, "")
	if name := a.login(t, "gitlab", "admin").want(t, "GET", "/v1/me", "", 200, "").s("username"); name != "user-admin" {
		t.Errorf("a new account is called %q", name)
	}
	// Whoever had such a name before it was reserved keeps it: the form of the site always sends it.
	a.exec(t, "UPDATE users SET username = 'root' WHERE username = 'bob'")
	c.want(t, "PATCH", "/v1/me", `{"username":"root","display_name":"Root"}`, 200, "")
	rename(c, "Staff", 422, "invalid_username")
	rename(c, "Deleted-x", 422, "invalid_username")
}
