package main

import (
	"context"
	"strings"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestHide(t *testing.T) {
	for in, want := range map[string]string{
		`args [--username, Kit, --accessToken, eyJh.secret, --uuid, 1]`:      `args [--username, Kit, --accessToken, [hidden], --uuid, 1]`,
		"(Session ID is token:abc.def:0123)":                                 "(Session ID is token:[hidden]:0123)",
		"Authorization: Bearer abc-1.2":                                      "Authorization: Bearer [hidden]",
		"got eyJhbGciOiJI.eyJzdWIiOiI.sig here":                              "got [hidden] here",
		`{"password":"hunter2","a":1} rcon.password=x y`:                     `{"password":"[hidden]","a":1} rcon.password=[hidden] y`,
		"mail kit.fox+a@mail.example.com now":                                "mail [hidden] now",
		`C:\Users\Kit Fox\AppData, C:\\Users\\Kit\\x, c:/Users/Kit/y`:        `C:\Users\[hidden]\AppData, C:\\Users\\[hidden]\\x, c:/Users/[hidden]/y`,
		"in /home/kit/.minecraft and /Users/kit/Library, not net/home/kit/x": "in /home/[hidden]/.minecraft and /Users/[hidden]/Library, not net/home/kit/x",
		"to 203.0.113.9:25565, /198.51.100.7:4 and 203.0.113.9.":             "to [hidden]:25565, /[hidden]:4 and [hidden].",
		"home 192.168.1.4 127.0.0.1:25565 0.0.0.0":                           "home 192.168.1.4 127.0.0.1:25565 0.0.0.0",
		"Java 21.0.13.1+2-LTS, mod-1.2.3.4.jar, v1.2.3.4":                    "Java 21.0.13.1+2-LTS, mod-1.2.3.4.jar, v1.2.3.4",
		"from [2a00:1450:4001::200e]:443 and fe80::1:2:3":                    "from [[hidden]]:443 and fe80::1:2:3",
		"[12:00:00] [main/INFO]: a.B$C::add at Map::face, 1:2:3:4":           "[12:00:00] [main/INFO]: a.B$C::add at Map::face, 1:2:3:4",
	} {
		if got := hide(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestLogs(t *testing.T) {
	a := start(t)
	me, other, moderator := newUser(), newUser(), svctest.NewCaller(auth.RoleModerator)
	const all = "/v1/logs"
	a.want(t, nil, "POST", all, `{"title":"a","text":"b"}`, 401, "")
	for _, bad := range []string{`{"title":" ","text":"b"}`, `{"title":"a\nb","text":"b"}`, `{"title":"` + strings.Repeat("a", 101) + `","text":"b"}`} {
		a.want(t, me, "POST", all, bad, 422, "invalid_title")
	}
	a.want(t, me, "POST", all, `{"title":"a","text":" \u0000 "}`, 422, "invalid_text")
	a.want(t, me, "POST", all, `{"title":"a","text":"`+strings.Repeat("a", 1<<20)+`"}`, 413, "")

	made := a.want(t, me, "POST", all, `{"title":" latest.log ","text":"one\u0000\nof 203.0.113.9"}`, 201, "")
	one := all + "/" + made.S("id")
	for c, mine := range map[who]bool{nil: false, me: true, other: false} {
		r := a.want(t, c, "GET", one, "", 200, "")
		if r.S("text") != "one\nof [hidden]" || r.S("title") != "latest.log" || r.Body["mine"] != mine {
			t.Fatalf("read: %s", r.Raw)
		}
		if strings.Contains(r.Raw, me.ID.String()) {
			t.Fatalf("a log says who shared it: %s", r.Raw)
		}
	}
	if got := a.want(t, me, "GET", "/v1/me/logs", "", 200, "").Raw; !strings.Contains(got, made.S("id")) || strings.Contains(got, "text") {
		t.Fatalf("mine: %s", got)
	}
	if got := a.want(t, other, "GET", "/v1/me/logs", "", 200, "").Raw; strings.Contains(got, made.S("id")) {
		t.Fatalf("theirs: %s", got)
	}
	a.want(t, nil, "GET", "/v1/me/logs", "", 401, "")
	if got := a.Str(t, "SELECT (expires_at = created_at + interval '3 months')::text FROM logs"); got != "true" {
		t.Fatal("a log stays for three months")
	}

	a.want(t, nil, "DELETE", one, "", 401, "")
	a.want(t, other, "DELETE", one, "", 403, "")
	a.want(t, me, "DELETE", one, "", 204, "")
	a.want(t, me, "GET", one, "", 404, "")
	a.want(t, me, "DELETE", one, "", 404, "")
	removed := a.want(t, me, "POST", all, `{"title":"a","text":"b"}`, 201, "").S("id")
	a.want(t, &moderator, "DELETE", all+"/"+removed, "", 204, "")
	if got := a.Str(t, "SELECT string_agg(actor_id::text || ' ' || action || ' ' || target_id, ',') FROM audit_log"); got != moderator.ID.String()+" log.remove "+removed {
		t.Fatalf("audit: %s", got)
	}

	// Once its time is over nobody reads it, and then it is deleted.
	old := a.want(t, me, "POST", all, `{"title":"old","text":"b"}`, 201, "").S("id")
	fresh := a.want(t, me, "POST", all, `{"title":"new","text":"b"}`, 201, "").S("id")
	a.Str(t, "UPDATE logs SET expires_at = now() WHERE id = $1 RETURNING ''", old)
	a.want(t, me, "GET", all+"/"+old, "", 404, "")
	if got := a.want(t, me, "GET", "/v1/me/logs", "", 200, "").Raw; strings.Contains(got, old) {
		t.Fatalf("mine: %s", got)
	}
	if err := sweep(context.Background(), a.App); err != nil {
		t.Fatal(err)
	}
	if got := a.Str(t, "SELECT string_agg(id::text, ',') FROM logs"); got != fresh {
		t.Fatalf("left: %s", got)
	}

	a.Str(t, `WITH more AS (INSERT INTO logs (id, owner_id, title, body)
		SELECT gen_random_uuid(), $1, 'n', 'b' FROM generate_series(2, $2) RETURNING 1) SELECT count(*)::text FROM more`, me.ID, maxLogs)
	a.want(t, me, "POST", all, `{"title":"a","text":"b"}`, 409, "too_many_logs")

	a.Publish(t, event.UserDeleted, map[string]any{"user_id": me.ID})
	svctest.Eventually(t, "erasure", func() bool { return a.Str(t, "SELECT count(*)::text FROM logs") == "0" })
}
