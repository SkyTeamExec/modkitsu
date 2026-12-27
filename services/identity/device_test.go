package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

const (
	firefox = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"
	safari  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1"
)

func TestDevice(t *testing.T) {
	const chrome = "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 "
	for agent, want := range map[string]string{
		firefox: "Firefox on Windows",
		safari:  "Safari on iPhone",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) " + chrome + "Safari/537.36":                         "Chrome on Windows",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) " + chrome + "Safari/537.36 Edg/140.0":               "Edge on Windows",
		"Mozilla/5.0 (X11; Linux x86_64) " + chrome + "Safari/537.36 OPR/120.0":                         "Opera on Linux",
		"Mozilla/5.0 (Linux; Android 15; K) " + chrome + "Mobile Safari/537.36":                         "Chrome on Android",
		"Mozilla/5.0 (Linux; Android 15) SamsungBrowser/28.0 " + chrome + "Mobile Safari/537.36":        "Samsung Internet on Android",
		"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) " + chrome + "Safari/537.36":                          "Chrome on ChromeOS",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605 Version/18.5 Safari/605":       "Safari on macOS",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605 CriOS/140.0 Safari/604": "Chrome on iPhone",
		"Mozilla/5.0 (Something new; Windows NT 10.0)":                                                  "Windows",
		"curl/8.5.0 <script>": "",
		"":                    "",
	} {
		if got := device(agent); got != want {
			t.Errorf("%s = %q, want %q", agent, got, want)
		}
	}
}

func TestSessionList(t *testing.T) {
	a := start(t)
	enter := func(login, agent string) *client {
		c := a.client()
		c.agent = agent
		c.want(t, "GET", c.begin(t, "github", login, "/"), "", 303, "")
		c.csrf = c.want(t, "GET", "/v1/me", "", 200, "").s("csrf_token")
		return c
	}
	type item struct {
		ID      uuid.UUID `json:"id"`
		Device  string    `json:"device"`
		Current bool      `json:"current"`
	}
	list := func(c *client) []item {
		t.Helper()
		var out struct {
			Items []item `json:"items"`
		}
		r := c.want(t, "GET", "/v1/me/sessions", "", 200, "")
		if err := json.Unmarshal([]byte(r.raw), &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(r.raw, c.cookies[auth.SessionCookie]) || strings.Contains(r.raw, c.csrf) || strings.Contains(r.raw, "Mozilla") {
			t.Errorf("list tells too much: %s", r.raw)
		}
		return out.Items
	}
	phone, desk, third, bob := enter("alice", safari), enter("alice", firefox), enter("alice", ""), enter("bob", firefox)
	a.exec(t, "UPDATE sessions SET last_used_at = now() - interval '3 days' WHERE device = 'Safari on iPhone'")

	// The caller's own first, then by use; nobody else's.
	got := list(desk)
	if len(got) != 3 || !got[0].Current || got[0].Device != "Firefox on Windows" || got[1].Current || got[1].Device != "" || got[2].Device != "Safari on iPhone" {
		t.Fatalf("sessions = %+v", got)
	}
	// Use is noticed again.
	phone.want(t, "GET", "/v1/me", "", 200, "")
	if n := a.str(t, "SELECT count(*)::text FROM sessions WHERE last_used_at > now() - interval '1 minute'"); n != "4" {
		t.Errorf("%s sessions used lately", n)
	}

	phoneID := got[2].ID.String()
	bob.want(t, "DELETE", "/v1/me/sessions/"+phoneID, "", 404, "not_found")
	desk.want(t, "DELETE", "/v1/me/sessions/x", "", 404, "not_found")
	desk.want(t, "DELETE", "/v1/me/sessions/"+got[0].ID.String(), "", 409, "current_session")
	phone.want(t, "GET", "/v1/me", "", 200, "")
	desk.want(t, "DELETE", "/v1/me/sessions/"+phoneID, "", 204, "")
	phone.want(t, "GET", "/v1/me", "", 401, "")
	third.want(t, "GET", "/v1/me", "", 200, "")

	csrf := desk.csrf
	desk.csrf = "wrong"
	desk.want(t, "DELETE", "/v1/me/sessions", "", 403, "csrf_invalid")
	desk.csrf = csrf
	desk.want(t, "DELETE", "/v1/me/sessions", "", 204, "")
	third.want(t, "GET", "/v1/me", "", 401, "")
	bob.want(t, "GET", "/v1/me", "", 200, "")
	if got := list(desk); len(got) != 1 || !got[0].Current {
		t.Errorf("left = %+v", got)
	}
}
