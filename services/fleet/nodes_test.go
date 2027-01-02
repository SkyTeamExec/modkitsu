package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
		{"is asked to", "3.9.0", true, true, true, false},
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

// The control plane decides when an agent looks for its newer version: on its own for a node
// that wants that, and otherwise when its owner presses the button.
func TestTheOwnerDecidesWhenAnAgentIsUpdated(t *testing.T) {
	dir := t.TempDir()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	release, err := update.Sign(key, update.Manifest{Version: update.Version})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(release)
	if err := os.WriteFile(filepath.Join(dir, "release.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	a := startWith(t, func(s *settings) { s.AgentDir = dir })
	a.open(t)
	one := mfaUser()
	ctx := context.Background()
	old := func() nodeproto.Hello {
		h := hello()
		h.Version, h.Updates = "3.9.0", true
		return h
	}
	state, err := link.Enroll(ctx, a.URL, a.token(t, one), old())
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/nodes/" + state.NodeID.String()
	if r := a.want(t, one, "PATCH", path, `{"auto_update":false}`, 200, ""); r.Body["auto_update"] != false {
		t.Fatalf("not switched off: %s", r.Raw)
	}
	asked := make(chan struct{}, 10)
	c := &link.Client{State: state, Hello: old, Heartbeat: 100 * time.Millisecond,
		Handle: func(_ context.Context, cmd nodeproto.Command) (any, error) {
			if cmd.Kind == nodeproto.AgentUpdate {
				asked <- struct{}{}
			}
			return nil, nil
		}}
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { _ = c.Run(run) }()
	within10s(t, "node did not come online", func() bool {
		return a.want(t, one, "GET", path, "", 200, "").Body["online"] == true
	})
	select {
	case <-asked:
		t.Fatal("updated although its owner switched that off")
	case <-time.After(time.Second):
	}
	wait := func(why string) {
		t.Helper()
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatal(why)
		}
	}
	a.want(t, newUser(), "POST", path+"/update", "", 404, "")
	a.want(t, one, "POST", path+"/update", "", 202, "")
	wait("the button did not reach the node")
	a.want(t, one, "PATCH", path, `{"auto_update":true}`, 200, "")
	wait("switching it on did not update the node")
}
