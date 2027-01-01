package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

const newsBody = `{"title":"Relays in Germany","summary":"A second relay.","body":"It is up.","date":"2027-01-01"}`

func TestNewsIsWrittenByAdministrators(t *testing.T) {
	a := start(t)
	admin, moderator := svctest.NewCaller(auth.RoleAdmin), svctest.NewCaller(auth.RoleModerator)
	list := func(c who, path string) []any {
		t.Helper()
		return a.want(t, c, "GET", path, "", 200, "").Body["items"].([]any)
	}
	slugs := func(items []any) (all []string) {
		for _, one := range items {
			all = append(all, one.(map[string]any)["slug"].(string))
		}
		return all
	}
	// The posts that were files of the website are there from the start.
	before := len(list(nil, "/v1/news"))
	if before != 4 {
		t.Fatalf("%d posts from the start, want 4", before)
	}
	a.want(t, nil, "POST", "/v1/admin/news", newsBody, 401, "")
	a.want(t, &moderator, "POST", "/v1/admin/news", newsBody, 403, "")
	a.want(t, &moderator, "GET", "/v1/admin/news", "", 403, "")
	a.want(t, &admin, "POST", "/v1/admin/news", `{"title":" ","summary":"s","body":"b","date":null}`, 422, "invalid_post")
	a.want(t, &admin, "POST", "/v1/admin/news", `{"title":"t","summary":"s","body":"b","date":"2027-02-30"}`, 422, "invalid_post")
	a.want(t, &admin, "POST", "/v1/admin/news", `{"title":"t","summary":"s","body":"`+strings.Repeat("b", 50001)+`","date":null}`, 422, "invalid_post")

	made := a.want(t, &admin, "POST", "/v1/admin/news", newsBody, 201, "").Body
	id := made["id"].(string)
	if made["slug"] != "relays-in-germany" || made["banner"] != "" {
		t.Fatalf("made %v", made)
	}
	// The same title again gets an address of its own.
	if again := a.want(t, &admin, "POST", "/v1/admin/news", newsBody, 201, "").Body; again["slug"] != "relays-in-germany-2" {
		t.Fatalf("second slug = %v", again["slug"])
	}
	if got := slugs(list(nil, "/v1/news")); len(got) != before+2 {
		t.Fatalf("published: %v", got)
	}
	if got := a.want(t, nil, "GET", "/v1/news/relays-in-germany", "", 200, "").Body["body"]; got != "It is up." {
		t.Fatalf("body = %v", got)
	}

	// A draft and a post of a later day are seen by administrators only.
	for _, date := range []string{"null", `"2999-01-01"`} {
		a.want(t, &admin, "PUT", "/v1/admin/news/"+id, `{"title":"Relays","summary":"s","body":"b","date":`+date+`}`, 200, "")
		a.want(t, nil, "GET", "/v1/news/relays-in-germany", "", 404, "")
		a.want(t, &moderator, "GET", "/v1/news/relays-in-germany", "", 404, "")
		a.want(t, &admin, "GET", "/v1/news/relays-in-germany", "", 200, "")
		if got := slugs(list(nil, "/v1/news")); len(got) != before+1 {
			t.Fatalf("with %s still listed: %v", date, got)
		}
	}
	if got := list(&admin, "/v1/admin/news"); len(got) != before+2 {
		t.Fatalf("all posts: %v", slugs(got))
	}

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	a.want(t, &moderator, "PUT", "/v1/admin/news/"+id+"/banner", picture.String(), 403, "")
	a.want(t, &admin, "PUT", "/v1/admin/news/"+id+"/banner", "not a picture", 422, "invalid_image")
	banner := a.want(t, &admin, "PUT", "/v1/admin/news/"+id+"/banner", picture.String(), 200, "").Body["banner"].(string)
	if !strings.HasPrefix(banner, "/v1/news/relays-in-germany/banner?v=") {
		t.Fatalf("banner = %q", banner)
	}
	// The picture of a draft is not for everybody either.
	get := func(want int) {
		t.Helper()
		res, err := http.Get(a.URL + banner)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want || want == 200 && res.Header.Get("Content-Type") != "image/jpeg" {
			t.Fatalf("banner: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
	get(404)
	a.want(t, &admin, "PUT", "/v1/admin/news/"+id, newsBody, 200, "")
	get(200)

	a.want(t, &moderator, "DELETE", "/v1/admin/news/"+id, "", 403, "")
	a.want(t, &admin, "DELETE", "/v1/admin/news/"+id, "", 204, "")
	a.want(t, &admin, "DELETE", "/v1/admin/news/"+id, "", 404, "")
	a.want(t, nil, "GET", "/v1/news/relays-in-germany", "", 404, "")
}
