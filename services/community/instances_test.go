package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestSharedInstances(t *testing.T) {
	a := start(t)
	me, other := newUser(), newUser()
	const all = "/v1/shared-instances"
	body := func(name, items string) string {
		return fmt.Sprintf(`{"name":%q,"game":"1.21.4","loader":"fabric","options":"fov:1","items":[%s],"missing":["own.jar"]}`, name, items)
	}
	item := `{"kind":"mod","source":"modrinth","project":"AANobbMI","release":"v1","title":"Sodium","on":true}`
	a.want(t, nil, "POST", all, body("a", item), 401, "")
	for _, bad := range []string{
		body(" ", item),
		body("a", strings.Replace(item, `"mod"`, `"plugin"`, 1)),
		body("a", strings.Replace(item, `"modrinth"`, `"elsewhere"`, 1)),
		body("a", strings.Replace(item, `"AANobbMI"`, `"../x"`, 1)),
		strings.Replace(body("a", item), `"fabric"`, `"bukkit"`, 1),
		strings.Replace(body("a", item), `"1.21.4"`, `""`, 1),
		strings.Replace(body("a", item), `"fov:1"`, `"`+strings.Repeat("a", 64<<10+1)+`"`, 1),
		body("a", strings.Repeat(item+",", 500)+item),
	} {
		a.want(t, me, "POST", all, bad, 422, "invalid_instance")
	}

	made := a.want(t, me, "POST", all, body(" Skyblock ", item), 201, "")
	code, one := made.S("code"), all+"/"+made.S("id")
	if len(code) != 8 || made.Body["revision"] != 1.0 {
		t.Fatalf("made: %s", made.Raw)
	}
	for c, mine := range map[who]bool{nil: false, me: true, other: false} {
		// However somebody types it.
		r := a.want(t, c, "GET", all+"/"+strings.ToLower(code), "", 200, "")
		if r.S("name") != "Skyblock" || r.S("options") != "fov:1" || !strings.Contains(r.Raw, "Sodium") || !strings.Contains(r.Raw, "own.jar") || r.Body["mine"] != mine {
			t.Fatalf("read: %s", r.Raw)
		}
		if strings.Contains(r.Raw, me.ID.String()) {
			t.Fatalf("it says who shared it: %s", r.Raw)
		}
	}
	a.want(t, nil, "GET", all+"/ZZZZZZZZ", "", 404, "")

	a.want(t, other, "PUT", one, body("theirs", item), 404, "")
	a.want(t, other, "DELETE", one, "", 404, "")
	next := a.want(t, me, "PUT", one, body("Skyblock 2", ""), 200, "")
	if next.Body["revision"] != 2.0 || next.S("code") != code {
		t.Fatalf("changed: %s", next.Raw)
	}
	if got := a.want(t, me, "GET", "/v1/me/shared-instances", "", 200, "").Raw; !strings.Contains(got, "Skyblock 2") || strings.Contains(got, "fov") {
		t.Fatalf("mine: %s", got)
	}
	if got := a.want(t, other, "GET", "/v1/me/shared-instances", "", 200, "").Raw; strings.Contains(got, code) {
		t.Fatalf("theirs: %s", got)
	}

	for range maxShared - 1 {
		a.want(t, me, "POST", all, body("more", ""), 201, "")
	}
	a.want(t, me, "POST", all, body("one too many", ""), 409, "too_many_instances")
	a.want(t, me, "DELETE", one, "", 204, "")
	a.want(t, nil, "GET", all+"/"+code, "", 404, "")

	mine := a.want(t, other, "POST", all, body("a", ""), 201, "")
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": other.ID})
	svctest.Eventually(t, "erasure", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM shared_instances WHERE code = '"+mine.S("code")+"'") == "0"
	})
}
