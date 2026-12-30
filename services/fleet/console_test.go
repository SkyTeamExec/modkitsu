package main

import (
	"bufio"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

// follow reads the console as a browser would, one data line at a time.
func (a app) follow(t *testing.T, c who, server string) (lines <-chan string, status int, stop func()) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, a.URL+"/v1/servers/"+server+"/console", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: string(c.Role) + "." + c.ID.String() + ".mfa"})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan string, 100)
	go func() {
		defer close(out)
		for s := bufio.NewScanner(res.Body); s.Scan(); {
			if line, ok := strings.CutPrefix(s.Text(), "data: "); ok {
				out <- line
			}
		}
	}()
	t.Cleanup(func() { _ = res.Body.Close() })
	return out, res.StatusCode, func() { _ = res.Body.Close() }
}

func next(t *testing.T, lines <-chan string) string {
	t.Helper()
	select {
	case l, open := <-lines:
		if !open {
			return "<closed>"
		}
		return l
	case <-time.After(10 * time.Second):
		t.Fatal("no line")
		return ""
	}
}

func TestConsole(t *testing.T) {
	a := start(t)
	a.open(t)
	one, two := mfaUser(), mfaUser()
	n := a.node(t, one)
	id := a.want(t, one, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, one, id, "stopped")
	path := "/v1/servers/" + id + "/console"

	a.want(t, one, "POST", path, `{"line":"say hi"}`, 409, "not_running")
	a.want(t, one, "POST", "/v1/servers/"+id+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, one, id, "running")

	a.want(t, two, "POST", path, `{"line":"op two"}`, 404, "")
	if _, status, _ := a.follow(t, two, id); status != 404 {
		t.Fatalf("a stranger reads the console: %d", status)
	}
	lines, status, stop := a.follow(t, one, id)
	if status != 200 {
		t.Fatalf("console: %d", status)
	}
	if got := next(t, lines); got != "backlog of "+id {
		t.Fatalf("first line: %q", got)
	}
	a.want(t, one, "POST", path, `{"line":"two\nlines"}`, 422, "invalid_line")
	a.want(t, one, "POST", path, `{"line":""}`, 422, "invalid_line")
	a.want(t, one, "POST", path, `{"line":"say hi"}`, 202, "")
	if got := next(t, lines); got != "typed say hi" {
		t.Fatalf("after typing: %q", got)
	}
	// Leaving stops the stream on the node.
	stop()
	within10s(t, "the node still streams", func() bool { return n.watching() == 0 })

	// Removing the node closes consoles at once.
	lines, _, _ = a.follow(t, one, id)
	next(t, lines)
	a.want(t, one, "DELETE", "/v1/nodes/"+n.id.String(), "", 204, "")
	for end := time.After(5 * time.Second); ; {
		select {
		case _, open := <-lines:
			if !open {
				return
			}
		case <-end:
			t.Fatal("console stayed open")
		}
	}
}
