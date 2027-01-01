package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// fakeUpstream answers like Mojang, PaperMC, Fabric and Adoptium for one version.
func fakeUpstream(t *testing.T) Sources {
	t.Helper()
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.URL.Path {
		case "/mc/game/version_manifest_v2.json":
			body = `{"versions":[{"id":"26.4.2","type":"release","url":"` + s.URL + `/v.json"},{"id":"26.4.1","type":"release","url":"` + s.URL + `/v.json"},{"id":"old","type":"old_beta","url":""}]}`
		case "/v.json":
			body = `{"javaVersion":{"majorVersion":25},"downloads":{"server":{"url":"https://example.net/server.jar","sha1":"aa"}}}`
		case "/v3/projects/paper":
			body = `{"versions":{"26.4":["26.4.1","26.4.1-rc-1"],"1.21":["1.21.11"]}}`
		case "/v3/projects/paper/versions/26.4.1/builds/latest":
			body = `{"id":94,"channel":"BETA","downloads":{"server:default":{"url":"https://example.net/paper.jar","checksums":{"sha256":"bb"}}}}`
		case "/v3/projects/paper/versions/26.4.2/builds/latest":
			body = `{"id":7,"channel":"STABLE","downloads":{"server:default":{"url":"https://example.net/paper-new.jar","checksums":{"sha256":"dd"}}}}`
		case "/v2/versions/game", "/v2/versions/loader", "/v2/versions/installer":
			body = `[{"version":"26.4.1","stable":true}]`
		case "/v3/projects/folia":
			body = `{"versions":{"26.4":["26.4.1"]}}`
		case "/v3/projects/folia/versions/26.4.1/builds/latest":
			body = `{"id":3,"channel":"ALPHA","downloads":{"server:default":{"url":"https://example.net/folia.jar","checksums":{"sha256":"f0"}}}}`
		case "/v2/purpur":
			body = `{"versions":["1.21.11","26.4.1"]}`
		case "/v2/purpur/26.4.1/latest":
			body = `{"build":"2500"}`
		case "/v2/projects/leaves":
			body = `{"versions":["1.21.11","26.4.1-rc-1","26.4.1"]}`
		case "/v2/projects/leaves/versions/26.4.1/builds":
			body = `{"builds":[{"build":1},{"build":9,"channel":"default","downloads":{"application":{"sha256":"1e"}}}]}`
		case "/v3/versions/game":
			body = `[{"version":"26.4.1","stable":true}]`
		case "/v3/versions/loader":
			body = `[{"version":"0.31.0-beta.1"},{"version":"0.30.0"}]`
		case "/v3/versions/installer":
			body = `[{"url":"https://example.net/quilt.jar","hashes":{"sha256":"9a"}}]`
		case "/api/maven/versions/releases/net/neoforged/neoforge":
			body = `{"versions":["26.4.1.5","26.4.1.6","26.4.1.7-beta","26.4.2.1-beta","26.4.2.2-beta"]}`
		case "/releases/net/neoforged/neoforge/26.4.1.6/neoforge-26.4.1.6-installer.jar.sha256":
			body = "ab12"
		case "/net/minecraftforge/forge/promotions_slim.json":
			body = `{"promos":{"26.4.1-latest":"70.1","26.4.1-recommended":"70.0","26.4.2-latest":"71.0"}}`
		case "/net/minecraftforge/forge/26.4.1-70.0/forge-26.4.1-70.0-installer.jar.sha1":
			body = "cd34\n"
		case "/v3/assets/latest/25/hotspot":
			body = `[{"binary":{"package":{"link":"https://example.net/jre.tar.gz","checksum":"cc"}}}]`
		case "/v3/assets/latest/16/hotspot":
			if body = `[]`; r.URL.Query().Get("image_type") == "jdk" {
				body = `[{"binary":{"package":{"link":"https://example.net/jdk16.tar.gz","checksum":"16"}}}]`
			}
		default:
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return Sources{s.URL, s.URL, s.URL, s.URL, s.URL, s.URL, s.URL, s.URL, s.URL, s.URL}
}

// fakeNode is an agent that obeys: it remembers what it was told.
type fakeNode struct {
	id    uuid.UUID
	stop  func()
	mu    sync.Mutex
	told  []nodeproto.Command
	state map[uuid.UUID]string
	fail  string
	// reason goes along with every server's state.
	reason string
	typed  []chan string // open console streams
	files  map[string][]byte
	shots  []nodeproto.Snapshot
	in     *nodeproto.Players
	mods   []nodeproto.FileSum
	forAll []nodeproto.FileSum // in client-mods
	jars   map[string]bool     // what is in the folder of plugins, and with its folder what is in others; nil: there is no such folder
}

func (n *fakeNode) ReadFile(_ context.Context, _ uuid.UUID, path string, send func(int64, io.Reader) error) error {
	n.mu.Lock()
	b, ok := n.files[path]
	n.mu.Unlock()
	if !ok {
		return errors.New("no such file")
	}
	return send(int64(len(b)), bytes.NewReader(b))
}

func (n *fakeNode) ReadSnapshot(ctx context.Context, id uuid.UUID, name string, send func(int64, io.Reader) error) error {
	return n.ReadFile(ctx, id, "snapshot "+name, send)
}

func (n *fakeNode) WriteFile(_ context.Context, _ uuid.UUID, path string, r io.Reader) error {
	if path == "broken" {
		return errors.New("disk is full")
	}
	b, err := io.ReadAll(r)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.files[path] = b
	return err
}

func (n *fakeNode) watching() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.typed)
}

func (n *fakeNode) logs(ctx context.Context, server uuid.UUID, line func(string)) error {
	typed := make(chan string, 10)
	n.mu.Lock()
	n.typed = append(n.typed, typed)
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		n.typed = slices.DeleteFunc(n.typed, func(c chan string) bool { return c == typed })
		n.mu.Unlock()
	}()
	line("backlog of " + server.String())
	for {
		select {
		case l := <-typed:
			line("typed " + l)
		case <-ctx.Done():
			return nil
		}
	}
}

func (n *fakeNode) handle(_ context.Context, c nodeproto.Command) (any, error) {
	if c.Kind == nodeproto.FileSend || c.Kind == nodeproto.FileReceive {
		return nil, errors.New("handled by link")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.told = append(n.told, c)
	if n.fail != "" {
		return nil, errors.New(n.fail)
	}
	switch c.Kind {
	case nodeproto.ServerApply:
		var a nodeproto.Apply
		if err := json.Unmarshal(c.Payload, &a); err != nil {
			return nil, err
		}
		// A change leaves a running server running, as the real node does.
		if n.state[a.Server.ID] == "" || a.Reinstall {
			n.state[a.Server.ID] = nodeproto.Stopped
		}
	case nodeproto.ServerPower:
		var p nodeproto.Power
		if err := json.Unmarshal(c.Payload, &p); err != nil {
			return nil, err
		}
		n.state[p.ID] = map[string]string{"start": nodeproto.Running, "restart": nodeproto.Running, "stop": nodeproto.Stopped, "kill": nodeproto.Stopped}[p.Action]
	case nodeproto.ServerConsole:
		var p nodeproto.Console
		_ = json.Unmarshal(c.Payload, &p)
		for _, typed := range n.typed {
			typed <- p.Line
		}
	case nodeproto.Files:
		var op nodeproto.FileOp
		_ = json.Unmarshal(c.Payload, &op)
		if op.Path == "broken" {
			return nil, errors.New("disk is full")
		}
		if op.From != nil && op.From.SHA512 == "damaged" {
			return nil, errors.New("the download does not match its hash")
		}
		if op.Op == "share" {
			return nodeproto.Shared{Files: 2, KeptBack: []string{"config/secret.toml"}}, nil
		}
		if op.Op == "sums" && op.Path == "client-mods" {
			return n.forAll, nil
		}
		if op.Op == "sums" {
			return n.mods, nil
		}
		folder, _, _ := strings.Cut(op.Path, "/")
		name := strings.TrimPrefix(op.Path, "plugins/")
		switch {
		case !slices.Contains([]string{"plugins", "mods", "client-mods"}, folder) && op.Op != "delete":
		case op.Op == "list" && n.jars == nil:
			return nil, errors.New("openat plugins: no such file or directory")
		case op.Op == "list":
			list := []nodeproto.FileEntry{{Name: "a folder", Dir: true}, {Name: "notes.txt"}}
			for jar := range n.jars {
				in, name, nested := strings.Cut(jar, "/")
				if !nested {
					in, name = "plugins", jar
				}
				if in == folder {
					list = append(list, nodeproto.FileEntry{Name: name, Size: 7})
				}
			}
			return list, nil
		case op.Op == "fetch":
			if n.jars == nil {
				n.jars = map[string]bool{}
			}
			n.jars[name] = true
		case op.Op == "rename":
			delete(n.jars, name)
			n.jars[strings.TrimPrefix(op.To, "plugins/")] = true
		case op.Op == "delete":
			for _, p := range op.Paths {
				delete(n.jars, strings.TrimPrefix(p, "plugins/"))
			}
		}
		if op.Op == "list" {
			return []nodeproto.FileEntry{{Name: "in " + op.Path}}, nil
		}
	case nodeproto.Snapshots:
		var op nodeproto.SnapshotOp
		_ = json.Unmarshal(c.Payload, &op)
		switch op.Op {
		case "list":
			return nodeproto.SnapshotList{Items: n.shots, Free: 5 << 30, Folder: "/there"}, nil
		case "make":
			n.shots = append(n.shots, nodeproto.Snapshot{Name: "20261230-040000-hand", Size: 3, WorldsOnly: op.WorldsOnly})
		case "restore":
			if n.state[op.ID] == nodeproto.Running {
				return nil, errors.New("stop the server first")
			}
		case "delete":
			n.shots = nil
		}
	case nodeproto.ServerDelete:
		var p nodeproto.Power
		_ = json.Unmarshal(c.Payload, &p)
		delete(n.state, p.ID)
	}
	return nil, nil
}

func (n *fakeNode) usage() (u nodeproto.Usage) {
	n.mu.Lock()
	defer n.mu.Unlock()
	u.DiskTotalMB, u.DiskFreeMB = 20_000, 10_000
	for id, s := range n.state {
		state := nodeproto.ServerState{ID: id, Status: s, MemoryMB: 100, Reason: n.reason, Players: n.in}
		if s == nodeproto.Running {
			state.Since = new(time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC))
		}
		if s == nodeproto.Crashed {
			state.Reason = nodeproto.CrashMemory
		}
		u.Servers = append(u.Servers, state)
	}
	return u
}

func (n *fakeNode) commands(kind string) (out []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, c := range n.told {
		if c.Kind == kind {
			out = append(out, string(c.Payload))
		}
	}
	return out
}

func (a app) node(t *testing.T, owner who) *fakeNode {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s, err := link.Enroll(ctx, a.URL, a.token(t, owner), hello())
	if err != nil {
		t.Fatal(err)
	}
	n := &fakeNode{id: s.NodeID, stop: cancel, state: map[uuid.UUID]string{}, files: map[string][]byte{}}
	c := &link.Client{State: s, Hello: hello, Handle: n.handle, Logs: n.logs, Files: n, Usage: n.usage, Heartbeat: 100 * time.Millisecond}
	go func() { _ = c.Run(ctx) }()
	within10s(t, "node did not come online", func() bool {
		return a.want(t, owner, "GET", "/v1/nodes/"+s.NodeID.String(), "", 200, "").Body["online"] == true
	})
	return n
}

func server(node uuid.UUID, more string) string {
	return `{"node_id":"` + node.String() + `","name":"Kebun","loader":"paper","game_version":"26.4.1","runtime":"native","memory_mb":1024,"port":25565,"eula":true` + more + `}`
}

func (a app) waitStatus(t *testing.T, c who, id, status string) {
	t.Helper()
	within10s(t, "server never became "+status, func() bool {
		return a.want(t, c, "GET", "/v1/servers/"+id, "", 200, "").S("status") == status
	})
}

func TestServerLifecycle(t *testing.T) {
	a := start(t)
	a.open(t)
	one, two := mfaUser(), mfaUser()

	if r := a.want(t, one, "GET", "/v1/loaders", "", 200, ""); !strings.Contains(r.Raw, `"paper"`) {
		t.Fatalf("loaders: %s", r.Raw)
	}
	if r := a.want(t, one, "GET", "/v1/loaders/paper/versions", "", 200, ""); !strings.Contains(r.Raw, `[{"id":"26.4.1","stable":true},{"id":"26.4.1-rc-1","stable":false},{"id":"1.21.11","stable":true}]`) {
		t.Fatalf("paper versions out of order: %s", r.Raw)
	}
	if r := a.want(t, one, "GET", "/v1/loaders/vanilla/versions", "", 200, ""); strings.Contains(r.Raw, "old") {
		t.Fatalf("vanilla versions: %s", r.Raw)
	}
	a.want(t, one, "GET", "/v1/loaders/nope/versions", "", 404, "")
	// The builder of modpacks asks without anybody being signed in.
	if r := a.want(t, nil, "GET", "/v1/loaders/quilt/build?game_version=26.4.1", "", 200, ""); r.S("build") != "0.30.0" {
		t.Fatalf("build: %s", r.Raw)
	}
	a.want(t, nil, "GET", "/v1/loaders/paper/build?game_version=26.4.1", "", 422, "unknown_loader")
	if r := a.want(t, nil, "GET", "/v1/loaders/quilt/games", "", 200, ""); !strings.Contains(r.Raw, `["26.4.1"]`) {
		t.Fatalf("games: %s", r.Raw)
	}

	n := a.node(t, one)
	a.want(t, one, "POST", "/v1/servers", strings.Replace(server(n.id, ""), `"eula":true`, `"eula":false`, 1), 422, "eula_required")
	for code, bad := range map[string]string{
		"invalid_runtime":    strings.Replace(server(n.id, ""), `"native"`, `"docker"`, 1), // the node has no Docker
		"invalid_memory":     strings.Replace(server(n.id, ""), `1024`, `4096`, 1),
		"invalid_port":       strings.Replace(server(n.id, ""), `25565`, `80`, 1),
		"unknown_version":    strings.Replace(server(n.id, ""), `"26.4.1"`, `"9.9"`, 1),
		"invalid_properties": server(n.id, `,"properties":{"enable-rcon":"true"}`),
	} {
		a.want(t, one, "POST", "/v1/servers", bad, 422, code)
	}
	a.want(t, two, "POST", "/v1/servers", server(n.id, ""), 404, "") // not their node

	id := a.want(t, one, "POST", "/v1/servers", server(n.id, `,"properties":{"motd":"hi"}`), 201, "").S("id")
	a.waitStatus(t, one, id, "stopped")
	applied := n.commands(nodeproto.ServerApply)
	if len(applied) != 1 {
		t.Fatalf("applied %d times", len(applied))
	}
	var apply nodeproto.Apply
	if err := json.Unmarshal([]byte(applied[0]), &apply); err != nil {
		t.Fatal(err)
	}
	if s := apply.Server; s.Jar.SHA256 != "bb" || s.Java.SHA256 != "cc" || s.JavaMajor != 25 || !s.EULA || s.Properties["motd"] != "hi" {
		t.Fatalf("spec: %+v", s)
	}
	// Free allows one server.
	a.want(t, one, "POST", "/v1/servers", strings.Replace(server(n.id, ""), `25565`, `25566`, 1), 409, "plan_limit")

	path := "/v1/servers/" + id
	for _, p := range []string{"GET " + path, "DELETE " + path, "POST " + path + "/reinstall"} {
		method, url, _ := strings.Cut(p, " ")
		a.want(t, two, method, url, "", 404, "")
	}
	a.want(t, two, "POST", path+"/power", `{"action":"start"}`, 404, "")
	a.want(t, two, "PATCH", path, `{"name":"mine"}`, 404, "")

	a.want(t, one, "POST", path+"/power", `{"action":"explode"}`, 422, "invalid_action")
	a.want(t, one, "POST", path+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, one, id, "running")
	a.want(t, one, "POST", path+"/power", `{"action":"stop"}`, 202, "")
	a.waitStatus(t, one, id, "stopped")

	a.want(t, one, "PATCH", path, `{"memory_mb":1536,"name":"Kebun 2"}`, 200, "")
	within10s(t, "change did not reach the node", func() bool { return len(n.commands(nodeproto.ServerApply)) == 2 })

	plain := *one
	plain.MFA = false
	a.want(t, &plain, "DELETE", path, "", 403, "mfa_required")
	a.want(t, &plain, "POST", path+"/reinstall", "", 403, "mfa_required")
	a.want(t, one, "POST", path+"/reinstall", "", 202, "")
	a.waitStatus(t, one, id, "stopped")

	// Another version of the game, but not under a server that runs.
	newer := `{"game_version":"26.4.2"}`
	a.want(t, one, "POST", path+"/reinstall", `{"game_version":"1.0"}`, 422, "unknown_version")
	a.want(t, one, "POST", path+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, one, id, "running")
	a.want(t, one, "POST", path+"/reinstall", newer, 409, "running")
	a.want(t, one, "POST", path+"/power", `{"action":"stop"}`, 202, "")
	a.waitStatus(t, one, id, "stopped")
	a.want(t, one, "POST", path+"/reinstall", newer, 202, "")
	a.waitStatus(t, one, id, "stopped")
	if r := a.want(t, one, "GET", path, "", 200, ""); r.S("game_version") != "26.4.2" || r.S("build") != "7 stable" {
		t.Fatalf("version: %s", r.Raw)
	}
	told := n.commands(nodeproto.ServerApply)
	if last := told[len(told)-1]; !strings.Contains(last, "paper-new.jar") {
		t.Fatalf("the node was told %s", last)
	}

	a.want(t, one, "DELETE", path, "", 204, "")
	a.want(t, one, "GET", path, "", 404, "")
	within10s(t, "delete did not reach the node", func() bool { return len(n.commands(nodeproto.ServerDelete)) == 1 })
}

func TestFailedInstallIsShown(t *testing.T) {
	a := start(t)
	a.open(t)
	one := mfaUser()
	n := a.node(t, one)
	n.fail = "disk is full"
	id := a.want(t, one, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, one, id, "failed")
	if r := a.want(t, one, "GET", "/v1/servers/"+id, "", 200, ""); r.S("error") != "disk is full" {
		t.Fatalf("error: %s", r.Raw)
	}
}

func TestCrashIsExplained(t *testing.T) {
	a := start(t)
	a.open(t)
	owner := mfaUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	n.mu.Lock()
	n.state[uuid.MustParse(id)] = nodeproto.Crashed
	n.mu.Unlock()
	a.waitStatus(t, owner, id, "crashed")
	if why := a.want(t, owner, "GET", "/v1/servers/"+id, "", 200, "").S("error"); !strings.Contains(why, "memory") {
		t.Fatalf("error = %q", why)
	}
}

// alerts are the kinds of alert waiting for or taken by the event bus, for user.
func (a app) alerts(t *testing.T, user who) string {
	t.Helper()
	return a.Str(t, `SELECT coalesce(string_agg(payload->'data'->>'alert', ',' ORDER BY id), '') FROM outbox
		WHERE subject = '`+alertRaised+`' AND payload->'data'->'user_ids' ? '`+user.ID.String()+`'`)
}

func TestPeopleAreToldOnce(t *testing.T) {
	a := startWith(t, func(s *settings) { s.OfflineAfter = 2 * time.Second })
	a.open(t)
	owner, operator, viewer := mfaUser(), mfaUser(), mfaUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	a.invite(t, owner, operator, "server", id, "operator")
	a.invite(t, owner, viewer, "server", id, "viewer")

	set := func(state string) {
		n.mu.Lock()
		n.state[uuid.MustParse(id)] = state
		n.mu.Unlock()
		a.waitStatus(t, owner, id, state)
	}
	// A crash loop is one message, not one for each crash.
	for range 3 {
		set(nodeproto.Crashed)
		set(nodeproto.Running)
	}
	// Changing settings is no install.
	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"memory_mb":1500}`, 200, "")
	within10s(t, "alerts", func() bool { return a.alerts(t, owner) == "installed,crashed" })
	if got := a.alerts(t, operator) + "/" + a.alerts(t, viewer); got != "crashed/" {
		t.Fatalf("operator and viewer were told %q", got)
	}
	r := a.want(t, viewer, "GET", "/v1/servers/"+id+"/metrics", "", 200, "")
	if items, _ := r.Body["items"].([]any); len(items) == 0 {
		t.Fatalf("metrics: %s", r.Raw)
	}
	a.want(t, viewer, "GET", "/v1/nodes/"+n.id.String()+"/metrics", "", 404, "")
	a.want(t, owner, "GET", "/v1/nodes/"+n.id.String()+"/metrics", "", 200, "")

	n.stop()
	within10s(t, "the owner was not told of the silent node", func() bool {
		return a.alerts(t, owner) == "installed,crashed,node_offline"
	})
	time.Sleep(3 * time.Second)
	if got := a.alerts(t, owner); got != "installed,crashed,node_offline" {
		t.Fatalf("told again: %s", got)
	}
}

// Open pages of everybody who may see a server hear that it changed, and nobody else's.
func TestChangesAreTold(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, viewer, player, stranger := mfaUser(), mfaUser(), mfaUser(), mfaUser()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	nc, _, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	told, beats := map[string]int{}, map[string]beat{}
	var mu sync.Mutex
	if _, err := nc.Subscribe(event.LiveSubject+"user.*", func(m *nats.Msg) {
		mu.Lock()
		defer mu.Unlock()
		person := strings.TrimPrefix(m.Subject, event.LiveSubject+"user.")
		if len(m.Data) > 0 {
			var b beat
			if err := json.Unmarshal(m.Data, &b); err != nil {
				t.Errorf("a beat: %v", err)
			}
			// Samples are rarer than beats: keep the one that had one.
			if had := beats[person]; len(b.Servers) == 1 && len(had.Servers) == 1 && b.Servers[0].Sample == nil {
				b.Servers[0].Sample = had.Servers[0].Sample
			}
			beats[person] = b
			return
		}
		told[person]++
	}); err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
	hears := func(what string, people ...who) {
		t.Helper()
		within10s(t, "hears of "+what, func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, p := range people {
				if told[p.ID.String()] == 0 {
					return false
				}
			}
			if told[stranger.ID.String()] != 0 {
				t.Errorf("a stranger was told of %s", what)
			}
			clear(told)
			return true
		})
	}
	a.invite(t, owner, viewer, "server", id, "viewer")
	hears("the invitation", viewer)
	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"memory_mb":1500}`, 200, "")
	hears("the settings", owner, viewer)
	n.mu.Lock()
	n.state[uuid.MustParse(id)] = nodeproto.Running
	n.mu.Unlock()
	a.waitStatus(t, owner, id, "running") // the settings are told of once more when the node has them
	hears("the start", owner, viewer)
	// The figures reach everybody who may see the server, and those of the node only its owner.
	a.invite(t, owner, player, "server", id, "player")
	within10s(t, "figures", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, p := range []who{owner, viewer, player} {
			b := beats[p.ID.String()]
			if len(b.Servers) != 1 || b.Servers[0].ID.String() != id || b.Servers[0].Status != nodeproto.Running {
				return false
			}
			if (b.Node != nil) != (p.ID == owner.ID) {
				t.Fatalf("the node was shown to the wrong person: %+v", b)
			}
		}
		if beats[player.ID.String()].Servers[0].Sample != nil {
			t.Fatal("a player got the figures of the console")
		}
		if _, ok := beats[stranger.ID.String()]; ok {
			t.Fatal("a stranger got figures")
		}
		return beats[viewer.ID.String()].Servers[0].Sample != nil
	})
	// What was refused, only read or typed into the console changes no page.
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	clear(told)
	mu.Unlock()
	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"memory_mb":1}`, 422, "")
	a.want(t, owner, "GET", "/v1/servers/"+id, "", 200, "")
	a.want(t, owner, "POST", "/v1/servers/"+id+"/console", `{"line":"list"}`, 202, "")
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	if len(told) != 0 {
		t.Errorf("told for nothing: %v", told)
	}
	mu.Unlock()
	a.want(t, owner, "DELETE", "/v1/servers/"+id, "", 204, "")
	hears("the end", owner, viewer)
}
