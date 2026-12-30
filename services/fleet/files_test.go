package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestFileManager(t *testing.T) {
	a := start(t)
	a.open(t)
	one, two := mfaUser(), mfaUser()
	n := a.node(t, one)
	id := a.want(t, one, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, one, id, "stopped")
	path := "/v1/servers/" + id + "/files"

	for _, p := range []string{"GET " + path, "GET " + path + "/content?path=a", "PUT " + path + "/content?path=a"} {
		method, url, _ := strings.Cut(p, " ")
		a.want(t, two, method, url, "", 404, "")
	}
	a.want(t, two, "POST", path, `{"op":"delete","paths":["world"]}`, 404, "")

	if r := a.want(t, one, "GET", path+"?path=config", "", 200, ""); !strings.Contains(r.Raw, `"name":"in config"`) {
		t.Fatalf("list: %s", r.Raw)
	}
	a.want(t, one, "POST", path, `{"op":"format"}`, 422, "invalid_operation")
	a.want(t, one, "POST", path, `{"op":"mkdir","path":"plugins"}`, 204, "")
	a.want(t, one, "POST", path, `{"op":"mkdir","path":"broken"}`, 422, "file_error")

	big := strings.Repeat("modkitsu ", 300_000) // larger than one buffer and one protocol message
	a.want(t, one, "PUT", path+"/content?path=world/big.txt", big, 204, "")
	if r := a.want(t, one, "GET", path+"/content?path=world/big.txt", "", 200, ""); r.Raw != big {
		t.Fatalf("got %d bytes, want %d", len(r.Raw), len(big))
	}
	a.want(t, one, "GET", path+"/content?path=nothing", "", 422, "file_error")
	a.want(t, one, "PUT", path+"/content?path=broken", "x", 422, "file_error")

	// A token works once and nobody else has one.
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		a.want(t, nil, method, "/v1/agent/transfers/nope", "", 404, "")
	}
}
