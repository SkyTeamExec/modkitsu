package main

import (
	"strings"
	"testing"
)

// Players get the scripts and settings of a server only once its owner says so, and only who may join it.
func TestClientFiles(t *testing.T) {
	a, _, owner, n, content := contentApp(t)
	if _, err := a.Pool.Exec(t.Context(), "UPDATE servers SET loader = 'fabric'"); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSuffix(content, "/content")
	files := path + "/client-files"
	code := a.Str(t, "SELECT code FROM servers")
	stranger := newUser()
	n.mu.Lock()
	n.files[".client-files.zip"] = []byte("PK the zip")
	n.mu.Unlock()

	a.want(t, stranger, "PUT", files, `{"on":true}`, 404, "")
	a.want(t, owner, "GET", "/v1/play/"+code+"/files", "", 404, "")
	if r := a.want(t, owner, "GET", "/v1/play/"+code, "", 200, ""); r.Body["client_files"] != false {
		t.Fatalf("off by itself: %s", r.Raw)
	}
	if r := a.want(t, owner, "PUT", files, `{"on":true}`, 200, ""); r.Body["on"] != true || r.Body["files"] != 2.0 || !strings.Contains(r.Raw, "config/secret.toml") {
		t.Fatalf("switched on: %s", r.Raw)
	}
	if r := a.want(t, owner, "GET", files, "", 200, ""); r.Body["on"] != true {
		t.Fatalf("kept: %s", r.Raw)
	}
	if r := a.want(t, owner, "GET", "/v1/play/"+code+"/files", "", 200, ""); r.Raw != "PK the zip" {
		t.Fatalf("downloaded: %q", r.Raw)
	}
	a.want(t, stranger, "GET", "/v1/play/"+code+"/files", "", 403, "")
	a.want(t, nil, "GET", "/v1/play/"+code+"/files", "", 401, "")
	a.want(t, owner, "PUT", files, `{"on":false}`, 200, "")
	a.want(t, owner, "GET", "/v1/play/"+code+"/files", "", 404, "")
}
