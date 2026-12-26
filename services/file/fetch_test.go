package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestFetchFromModrinth(t *testing.T) {
	a := start(t)
	const name = "caves.jar"
	res, err := http.Get(a.modrinth + "/data/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	jar, version, user := string(raw), uuid.New(), uuid.New()
	want := fetchData{ProjectID: a.catalog.project, VersionID: &version, UserID: user, Purpose: "file",
		URL: a.modrinth + "/data/" + name, Filename: name, SHA512: sum(jar), Primary: true}

	// What is not Modrinth's, not a mod, or missing leaves nothing behind.
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Errorf("asked %s", r.URL) }))
	defer elsewhere.Close()
	for _, change := range []func(*fetchData){
		func(d *fetchData) { d.URL = elsewhere.URL + "/data/" + name },
		func(d *fetchData) { d.URL = a.modrinth + ".example.test/data/" + name },
		func(d *fetchData) { d.Filename = "../caves.jar" },
		func(d *fetchData) { d.URL = a.modrinth + "/data/missing.zip" },
		func(d *fetchData) { d.Purpose, d.VersionID = "icon", nil }, // a jar is no picture
	} {
		d := want
		change(&d)
		a.Publish(t, fetchRequested, d)
	}
	// Events are handled in turn, so these come after all of the above.
	a.Publish(t, fetchRequested, want)
	icon := want
	icon.Purpose, icon.VersionID, icon.URL, icon.Filename, icon.SHA512 = "icon", nil, a.modrinth+"/data/icon.png", "", ""
	a.Publish(t, fetchRequested, icon)

	svctest.Eventually(t, "the icon", func() bool { return strings.Contains(a.events(t, imageUploaded), `"icon"`) })
	events := a.events(t, fileUploaded)
	if strings.Count(events, "upload_id") != 1 || !containsAll(events, sum(jar), version.String(), user.String(), name) {
		t.Errorf("events = %s", events)
	}
	if n := a.Str(t, "SELECT count(*)::text FROM uploads WHERE status = 'completed'"); n != "2" {
		t.Errorf("%s uploads", n)
	}
	if got, err := read(a.store, "blobs/"+sum(jar)); err != nil || got != jar {
		t.Errorf("blob = %q %v", got, err)
	}
	if code, _, _ := get(t, a.public(sum(jar))); code == 200 {
		t.Error("the file is public before its review")
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
