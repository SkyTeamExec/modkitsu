package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/agent/update"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func mfaUser() who { c := newUser(); c.MFA = true; return c }

func hello() nodeproto.Hello {
	return nodeproto.Hello{Version: "test", OS: "linux", Arch: "amd64", CPUs: 2, MemoryMB: 2048, Runtimes: []string{"native"}}
}

func (a app) token(t *testing.T, c who) string {
	t.Helper()
	r := a.want(t, c, "POST", "/v1/nodes/enrollments", "", 201, "")
	if !strings.Contains(r.S("command"), r.S("token")) {
		t.Fatalf("enrollment: %s", r.Raw)
	}
	return r.S("token")
}

func connect(t *testing.T, s link.State) (stopped chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stopped = make(chan error, 1)
	c := &link.Client{State: s, Hello: hello, Heartbeat: 100 * time.Millisecond,
		Handle: func(_ context.Context, cmd nodeproto.Command) (any, error) {
			if cmd.Kind != nodeproto.Diagnose {
				return nil, errors.New("unknown command")
			}
			return hello(), nil
		}}
	go func() { stopped <- c.Run(ctx) }()
	t.Cleanup(cancel)
	return stopped
}

func within10s(t *testing.T, what string, ok func() bool) {
	t.Helper()
	until(t, 10*time.Second, what, ok)
}

func until(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

func TestEnrollConnectAndRevoke(t *testing.T) {
	a := start(t)
	a.open(t)
	one, two := mfaUser(), mfaUser()
	ctx := context.Background()

	a.want(t, nil, "POST", "/v1/nodes/enrollments", "", 401, "")
	a.want(t, newUser(), "POST", "/v1/nodes/enrollments", "", 403, "mfa_required")

	token := a.token(t, one)
	state, err := link.Enroll(ctx, a.URL, token, hello())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := link.Enroll(ctx, a.URL, token, hello()); err == nil {
		t.Fatal("a token enrolled two nodes")
	}
	if _, err := link.Enroll(ctx, a.URL, "made-up", hello()); err == nil {
		t.Fatal("an unknown token enrolled a node")
	}
	// Free allows one node, whoever asks first.
	a.want(t, one, "POST", "/v1/nodes/enrollments", "", 409, "plan_limit")

	path := "/v1/nodes/" + state.NodeID.String()
	if r := a.want(t, one, "GET", path, "", 200, ""); r.Body["online"] != false {
		t.Fatalf("not connected yet: %s", r.Raw)
	}
	a.want(t, one, "POST", path+"/diagnostics", "", 409, "node_offline")

	// Another key cannot sign in as this node.
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	thief := state
	thief.Sign = other
	connect(t, thief)
	time.Sleep(time.Second)
	if r := a.want(t, one, "GET", path, "", 200, ""); r.Body["online"] != false {
		t.Fatalf("a wrong key signed in: %s", r.Raw)
	}

	stopped := connect(t, state)
	within10s(t, "node did not come online", func() bool {
		return a.want(t, one, "GET", path, "", 200, "").Body["online"] == true
	})
	if r := a.want(t, one, "GET", "/v1/nodes", "", 200, ""); !strings.Contains(r.Raw, state.NodeID.String()) {
		t.Fatalf("list: %s", r.Raw)
	}
	r := a.want(t, one, "POST", path+"/diagnostics", "", 200, "")
	if !strings.Contains(r.Raw, `"version":"test"`) {
		t.Fatalf("diagnostics: %s", r.Raw)
	}

	for _, p := range []string{"GET " + path, "DELETE " + path, "POST " + path + "/diagnostics"} {
		method, url, _ := strings.Cut(p, " ")
		a.want(t, two, method, url, "", 404, "")
	}
	a.want(t, two, "PATCH", path, `{"name":"mine"}`, 404, "")
	if r := a.want(t, two, "GET", "/v1/nodes", "", 200, ""); strings.Contains(r.Raw, state.NodeID.String()) {
		t.Fatalf("another's list: %s", r.Raw)
	}
	a.want(t, one, "PATCH", path, `{"name":"Jakarta","location":"ID","maintenance":true}`, 200, "")

	plain := *one
	plain.MFA = false
	a.want(t, &plain, "DELETE", path, "", 403, "mfa_required")
	a.want(t, one, "DELETE", path, "", 204, "")
	select {
	case err := <-stopped:
		if !errors.Is(err, link.ErrRevoked) {
			t.Fatalf("agent stopped with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a removed node stayed connected")
	}
	a.want(t, one, "GET", path, "", 404, "")
}

func TestOldAgentsAreShown(t *testing.T) {
	info := func(version string, updates bool) json.RawMessage {
		b, _ := json.Marshal(nodeproto.Hello{Version: version, Updates: updates})
		return b
	}
	for _, c := range []struct {
		name             string
		version          string
		updates, offered bool
		shown, byHand    bool
	}{
		{"current", update.Version, true, true, false, false},
		{"unknown", "test", true, true, false, false},
		{"does it by itself", "1", true, true, true, false},
		{"cannot", "1", false, true, true, true},
		{"nothing signed to take", "1", true, false, true, true},
	} {
		a := &api{publicURL: "https://site.example", offered: func() bool { return c.offered }}
		u := a.updateOf(info(c.version, c.updates))
		if (u != nil) != c.shown || u != nil && (u.Version != update.Version || (u.Command != "") != c.byHand || strings.Contains(u.Command, "--token")) {
			t.Errorf("%s: %+v", c.name, u)
		}
	}
}
