package main

// The whole thing on a real machine: a container that boots systemd installs the
// agent with agent.sh, and real Minecraft servers are made, started and removed.
//
//	MODKITSU_NODE_E2E=debian:13 go test -run TestRealNode -timeout 30m ./services/fleet/
//
// MODKITSU_NODE_RUNTIME=docker or podman tests those instead of native.

import (
	"bufio"
	"cmp"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/agent/update"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// machine is a container that boots systemd, with the agent on it.
type machine struct {
	app
	owner  who
	name   string
	node   string
	builds string // what fleet hands out as the agent
}

func command(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

func (m machine) run(t *testing.T, args ...string) string {
	t.Helper()
	return command(t, "docker", append([]string{"exec", m.name}, args...)...)
}

// online tells which version is connected, or "".
func (m machine) online(t *testing.T) string {
	t.Helper()
	items, _ := m.want(t, m.owner, "GET", "/v1/nodes", "", 200, "").Body["items"].([]any)
	if len(items) != 1 {
		return ""
	}
	n := items[0].(map[string]any)
	if n["online"] != true {
		return ""
	}
	return n["info"].(map[string]any)["version"].(string)
}

// build makes an agent of this version, which believes releases signed by key.
func build(t *testing.T, dir, version, key string) {
	t.Helper()
	of := "github.com/UnknowUser0/modkitsu/agent/update."
	for _, name := range agentBuilds {
		_ = os.Remove(filepath.Join(dir, name)) // go build does not replace what is no program
		c := exec.Command("go", "build", "-ldflags=-X "+of+"Version="+version+" -X "+of+"PublicKey="+key, "-o", filepath.Join(dir, name), "github.com/UnknowUser0/modkitsu/agent")
		c.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+name[strings.LastIndex(name, "-")+1:])
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
	}
}

func boot(t *testing.T, runtime, version, key string) machine {
	t.Helper()
	base := os.Getenv("MODKITSU_NODE_E2E")
	if base == "" {
		t.Skip("set MODKITSU_NODE_E2E to the image of the machine to test, e.g. debian:13")
	}
	builds := t.TempDir()
	build(t, builds, version, key)
	if key != "" {
		// A release from the start: fleet looks once whether its image carries one.
		if err := os.WriteFile(filepath.Join(builds, "release.json"), []byte(`{"manifest":"e30=","signature":""}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := startWith(t, func(s *settings) { s.Sources, s.AgentDir = upstream, builds })
	a.open(t)
	admin := newAdmin()
	admin.MFA = true
	one := mfaUser()
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+one.ID.String()+"/plan",
		`{"plan_id":"`+a.plan(t, admin, `{"name":"Test","limits":{}}`)+`"}`, 204, "")

	extra := map[string]string{"docker": "docker.io docker-cli", "podman": "podman nftables dbus"}[runtime]
	image := "modkitsu-node-e2e-" + runtime
	command(t, "docker", "build", "-t", image, "--build-arg", "BASE="+base, "--build-arg", "EXTRA="+extra, "../../deploy/e2e/node")
	m := machine{app: a, owner: one, builds: builds, name: "modkitsu-node-" + uuid.NewString()[:8]}
	// The machine has a network of its own: the engines in it rewrite firewall rules.
	command(t, "docker", "run", "-d", "--name", m.name, "--privileged", "--add-host", "host.docker.internal:host-gateway",
		"--tmpfs", "/run", "-v", "/var/lib/docker", "-v", "/var/lib/containers", image)
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "exec", m.name, "journalctl", "--no-pager", "-n", "60", "--output=short").CombinedOutput()
			t.Logf("journal of the node:\n%s", out)
		}
		_ = exec.Command("docker", "rm", "-f", "-v", m.name).Run()
	})
	until(t, time.Minute, "systemd did not boot", func() bool {
		out, _ := exec.Command("docker", "exec", m.name, "systemctl", "is-system-running").CombinedOutput()
		s := strings.TrimSpace(string(out))
		return s == "running" || s == "degraded"
	})

	at, _ := url.Parse(a.URL)
	// The agent accepts plain HTTP from its own machine only: forward that to the test.
	port := at.Port()
	command(t, "docker", "exec", "-d", m.name, "socat", "TCP-LISTEN:"+port+",bind=127.0.0.1,fork,reuseaddr",
		"TCP:host.docker.internal:"+reachable(t, at.Host))
	address := "http://127.0.0.1:" + port
	install := a.want(t, one, "POST", "/v1/nodes/enrollments", `{"name":"e2e"}`, 201, "").S("command")
	token := install[strings.LastIndex(install, " ")+1:]
	t.Log(m.run(t, "sh", "-c", "curl -fsSL "+address+"/agent.sh | sh -s -- --url "+address+" --token "+token))
	until(t, 30*time.Second, "node never came online", func() bool { return m.online(t) == version })
	m.node = a.want(t, one, "GET", "/v1/nodes", "", 200, "").Body["items"].([]any)[0].(map[string]any)["id"].(string)
	return m
}

// relay runs one beside the test. The node reaches it as host.docker.internal.
func (m machine) relay(t *testing.T) {
	t.Helper()
	program := filepath.Join(t.TempDir(), "relay")
	command(t, "go", "build", "-o", program, "../../relay")
	_, port, _ := net.SplitHostPort(freePort(t))
	made := m.want(t, newAdmin(), "POST", "/v1/admin/fleet/relays", `{"name":"e2e","address":"host.docker.internal:`+port+`"}`, 201, "")
	c := exec.Command(program, "--url", m.URL, "--listen", ":"+port, "--state", filepath.Join(t.TempDir(), "state.json"))
	c.Env = append(os.Environ(), "RELAY_TOKEN="+made.S("token"))
	c.Stdout, c.Stderr = t.Output(), t.Output()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
}

// look asks a server through the relay what its place in the server list shows.
func (m machine) look(t *testing.T, id string) string {
	t.Helper()
	var way svctest.Response
	until(t, 30*time.Second, "the node did not connect to the relay", func() bool {
		way = svctest.Do(t, m.owner, "POST", m.URL+"/v1/servers/"+id+"/relay-ticket", "")
		return way.Status == 201
	})
	x := way.Body["relays"].([]any)[0].(map[string]any)
	c := through(t, strings.Replace(x["address"].(string), "host.docker.internal", "127.0.0.1", 1), x["pin"].(string), way.S("ticket"), 1)
	if _, err := c.Write([]byte{1, 0}); err != nil {
		t.Fatal(err)
	}
	in := bufio.NewReader(c)
	size, err := binary.ReadUvarint(in)
	if err != nil || size > 1<<20 {
		t.Fatalf("no answer through the relay: %d, %v", size, err)
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(in, b); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A release that does not work is undone, one that works stays, and neither stops a unit
// that runs a server.
func TestRealNodeUpdate(t *testing.T) {
	t.Parallel()
	public, private, _ := ed25519.GenerateKey(nil)
	key := base64.StdEncoding.EncodeToString(public)
	m := boot(t, "native", "3.1", key)
	offer := func(version string) {
		t.Helper()
		of := update.Manifest{Version: version, SHA256: map[string]string{}}
		for _, name := range agentBuilds {
			sum, err := update.Sum(filepath.Join(m.builds, name))
			if err != nil {
				t.Fatal(err)
			}
			of.SHA256[name] = sum
		}
		r, err := update.Sign(private, of)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(r)
		if err := os.WriteFile(filepath.Join(m.builds, "release.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
		m.run(t, "systemctl", "restart", "modkitsu-agent") // fleet asks it to update when it connects
	}
	hash := func() string { return m.run(t, "sha256sum", "/usr/local/bin/modkitsu-agent") }
	first := hash()
	m.run(t, "systemd-run", "--unit=modkitsu-stand-in", "sleep", "infinity")
	started := m.run(t, "systemctl", "show", "-P", "ExecMainPID", "modkitsu-stand-in")
	// What carries players is not restarted by an update.
	link := func() string { return m.run(t, "systemctl", "show", "-P", "ExecMainPID", "modkitsu-link") }
	carries := link()

	for _, name := range agentBuilds {
		if err := os.WriteFile(filepath.Join(m.builds, name), []byte("#!/bin/sh\nexit 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	offer("3.2")
	until(t, 2*time.Minute, "the broken agent was not tried", func() bool { return hash() != first })
	until(t, 3*time.Minute, "the broken agent was not undone", func() bool { return hash() == first && m.online(t) == "3.1" })

	build(t, m.builds, "3.3", key)
	offer("3.3")
	until(t, 2*time.Minute, "the working agent was not installed", func() bool { return m.online(t) == "3.3" })
	until(t, 30*time.Second, "the update was not settled", func() bool {
		_, err := exec.Command("docker", "exec", m.name, "test", "-e", "/var/lib/modkitsu/update/pending").CombinedOutput()
		return err != nil
	})
	if now := m.run(t, "systemctl", "show", "-P", "ExecMainPID", "modkitsu-stand-in"); now != started || started == "0" {
		t.Fatalf("another unit was restarted: %q, then %q", started, now)
	}

	// By hand, as for agents from before the key: the machine stays the node it was.
	at := m.run(t, "sh", "-c", "sed 's/.*\"url\":\"\\([^\"]*\\)\".*/\\1/' /var/lib/modkitsu-agent/state.json")
	build(t, m.builds, "3.4", key)
	t.Log(m.run(t, "sh", "-c", "curl -fsSL "+at+"/agent.sh | sh -s -- --url "+at))
	until(t, 30*time.Second, "the agent was not updated by hand", func() bool { return m.online(t) == "3.4" })
	if now := m.run(t, "systemctl", "show", "-P", "ExecMainPID", "modkitsu-stand-in"); now != started {
		t.Fatalf("updating by hand restarted another unit: %q, then %q", started, now)
	}
	if now := link(); now != carries || carries == "0" {
		t.Fatalf("the relay link was restarted: %q, then %q", carries, now)
	}
}

func TestRealNode(t *testing.T) {
	t.Parallel()
	runtime := cmp.Or(os.Getenv("MODKITSU_NODE_RUNTIME"), "native")
	m := boot(t, runtime, "1", "")
	a, one, machine, node := m.app, m.owner, m.name, m.node
	command := func(name string, args ...string) string { t.Helper(); return command(t, name, args...) }
	m.relay(t)

	version := a.latest(t, one, "fabric")
	ids := []string{}
	for i, loader := range []string{"vanilla", "paper", "fabric"} {
		v := a.latest(t, one, loader)
		if loader == "vanilla" {
			v = version
		}
		first := v
		if loader == "paper" { // made with the version before, then moved to v
			first = a.stable(t, one, loader)[1]
		}
		port, relayed := 25570+i, loader != "vanilla"
		id := a.want(t, one, "POST", "/v1/servers", `{"node_id":"`+node+`","name":"`+loader+`","loader":"`+loader+
			`","game_version":"`+first+`","runtime":"`+runtime+`","memory_mb":1536,"port":`+strconv.Itoa(port)+
			`,"eula":true,"properties":{"online-mode":"true","view-distance":"3","simulation-distance":"3"},"relay":`+strconv.FormatBool(relayed)+`}`, 201, "").S("id")
		ids = append(ids, id)
		a.await(t, one, id, "stopped", 10*time.Minute)
		if first != v {
			a.want(t, one, "POST", "/v1/servers/"+id+"/reinstall", `{"game_version":"`+v+`"}`, 202, "")
			a.await(t, one, id, "stopped", 10*time.Minute)
		}
		a.want(t, one, "POST", "/v1/servers/"+id+"/power", `{"action":"start"}`, 202, "")
		a.await(t, one, id, "running", 10*time.Minute)
		until(t, 20*time.Second, "nothing listens on the port", func() bool {
			out, _ := exec.Command("docker", "exec", machine, "ss", "-ltn").CombinedOutput()
			return strings.Contains(string(out), ":"+strconv.Itoa(port))
		})
		if relayed {
			// Reached through the relay, and from the network in no other way.
			for line := range strings.Lines(m.run(t, "ss", "-Hltn", "sport = :"+strconv.Itoa(port))) {
				if at := strings.Fields(line)[3]; !strings.Contains(at, "127.0.0.1") {
					t.Fatalf("the server listens on %s", at)
				}
			}
			if got := m.look(t, id); !strings.Contains(got, `"version"`) || !strings.Contains(got, v) {
				t.Fatalf("through the relay: %q", got)
			}
		}
		// The server runs as its own user, not root.
		// Inside a container it has the number of that user, which may show as either.
		if who := command("docker", "exec", machine, "sh", "-c", "ps -o user:32= -C java | head -1"); !strings.HasPrefix(who, "mks-") {
			t.Fatalf("java runs as %q", who)
		}
		// Measured where the server really runs, which for a container is not its unit.
		until(t, 30*time.Second, "no memory, processor, storage or network use is reported", func() bool {
			items, _ := a.want(t, one, "GET", "/v1/servers/"+id+"/metrics", "", 200, "").Body["items"].([]any)
			for _, s := range items {
				if s := s.(map[string]any); s["memory_mb"].(float64) > 200 && s["cpu_percent"].(float64) > 0 && s["disk_mb"].(float64) > 0 &&
					(!relayed || s["received_total"] != nil && s["received_total"].(float64) > 0 && s["sent_total"].(float64) > 0) {
					return true
				}
			}
			return false
		})
		t.Logf("%s %s is running", loader, v)
		lines, status, leave := a.follow(t, one, id)
		if status != 200 {
			t.Fatalf("console: %d", status)
		}
		a.want(t, one, "POST", "/v1/servers/"+id+"/console", `{"line":"say modkitsu-e2e"}`, 202, "")
		for seen := false; !seen; {
			line := next(t, lines)
			if line == "<closed>" {
				t.Fatal("the console closed")
			}
			// The server's own echo, not the backlog of an earlier run.
			seen = strings.Contains(line, "modkitsu-e2e") && strings.Contains(line, "[Server]")
		}
		leave()
		a.want(t, one, "POST", "/v1/servers/"+id+"/power", `{"action":"restart"}`, 202, "")
		a.await(t, one, id, "running", 5*time.Minute)
		a.want(t, one, "POST", "/v1/servers/"+id+"/power", `{"action":"stop"}`, 202, "")
		a.await(t, one, id, "stopped", 3*time.Minute)
		if log := command("docker", "exec", machine, "journalctl", "-u", "modkitsu-"+id+".service", "--output=cat"); !strings.Contains(log, "Saving") {
			t.Fatalf("stop did not save:\n%s", log)
		}
	}

	// The file manager, on the files of a real server.
	files := "/v1/servers/" + ids[0] + "/files"
	listing := a.want(t, one, "GET", files+"?path=", "", 200, "").Raw
	for _, want := range []string{"server.properties", "eula.txt", "world"} {
		if !strings.Contains(listing, `"name":"`+want+`"`) {
			t.Fatalf("no %s in %s", want, listing)
		}
	}
	content := strings.Repeat("kept ", 500_000)
	a.want(t, one, "PUT", files+"/content?path=notes/a.txt", content, 204, "")
	a.want(t, one, "POST", files, `{"op":"zip","paths":["notes","world"],"to":"backup.zip"}`, 204, "")
	a.want(t, one, "POST", files, `{"op":"delete","paths":["notes"]}`, 204, "")
	a.want(t, one, "POST", files, `{"op":"unzip","path":"backup.zip","to":"restored"}`, 204, "")
	if got := a.want(t, one, "GET", files+"/content?path=restored/notes/a.txt", "", 200, ""); got.Raw != content {
		t.Fatalf("got back %d bytes of %d", len(got.Raw), len(content))
	}
	// What a plugin could leave behind must not open the machine.
	command("docker", "exec", machine, "ln", "-s", "/etc", "/var/lib/modkitsu/servers/"+ids[0]+"/etc")
	a.want(t, one, "GET", files+"/content?path=etc/shadow", "", 422, "file_error")
	a.want(t, one, "GET", files+"/content?path=../../../../etc/shadow", "", 422, "file_error")
	a.want(t, one, "PUT", files+"/content?path=etc/modkitsu-was-here", "x", 422, "file_error")
	// Restored files belong to the server, so that it can still change them.
	if owner := command("docker", "exec", machine, "stat", "-c", "%U", "/var/lib/modkitsu/servers/"+ids[0]+"/restored/notes/a.txt"); !strings.HasPrefix(owner, "mks-") {
		t.Fatalf("owned by %q", owner)
	}

	// A snapshot of a stopped server, and one of a running one, which goes on saving afterwards.
	kept := a.snapshot(t, one, ids[0])
	a.want(t, one, "PUT", files+"/content?path=server.properties", "motd=changed", 204, "")
	a.want(t, one, "PUT", files+"/content?path=world/later.txt", "x", 204, "")
	a.want(t, one, "POST", "/v1/servers/"+ids[0]+"/snapshots/"+kept+"/restore", "", 202, "")
	a.settled(t, one, ids[0])
	if got := a.want(t, one, "GET", files+"/content?path=server.properties", "", 200, "").Raw; !strings.Contains(got, "view-distance") {
		t.Fatalf("after going back: %q", got)
	}
	a.want(t, one, "GET", files+"/content?path=world/later.txt", "", 422, "file_error")
	if owner := command("docker", "exec", machine, "stat", "-c", "%U", "/var/lib/modkitsu/servers/"+ids[0]+"/world"); !strings.HasPrefix(owner, "mks-") {
		t.Fatalf("what came back is owned by %q", owner)
	}
	a.want(t, one, "POST", "/v1/servers/"+ids[0]+"/power", `{"action":"start"}`, 202, "")
	a.await(t, one, ids[0], "running", 5*time.Minute)
	lines, _, leave := a.follow(t, one, ids[0])
	a.snapshot(t, one, ids[0])
	for !strings.Contains(next(t, lines), "Automatic saving is now enabled") {
	}
	leave()
	a.want(t, one, "POST", "/v1/servers/"+ids[0]+"/power", `{"action":"stop"}`, 202, "")
	a.await(t, one, ids[0], "stopped", 3*time.Minute)

	// "stop" on the console ends it as the button does: it does not come back, and starts again.
	a.want(t, one, "POST", "/v1/servers/"+ids[0]+"/power", `{"action":"start"}`, 202, "")
	a.await(t, one, ids[0], "running", 5*time.Minute)
	a.want(t, one, "POST", "/v1/servers/"+ids[0]+"/console", `{"line":"stop"}`, 202, "")
	a.await(t, one, ids[0], "stopped", 3*time.Minute)
	time.Sleep(5 * time.Second)
	a.await(t, one, ids[0], "stopped", time.Second)

	// Servers go on without the control plane's agent.
	a.want(t, one, "POST", "/v1/servers/"+ids[0]+"/power", `{"action":"start"}`, 202, "")
	a.await(t, one, ids[0], "running", 5*time.Minute)
	command("docker", "exec", machine, "systemctl", "stop", "modkitsu-agent", "modkitsu-helper")
	command("docker", "exec", machine, "systemctl", "is-active", "modkitsu-"+ids[0]+".service")
	command("docker", "exec", machine, "systemctl", "start", "modkitsu-agent")
	a.await(t, one, ids[0], "running", time.Minute)

	for _, id := range ids {
		a.want(t, one, "DELETE", "/v1/servers/"+id, "", 204, "")
	}
	until(t, time.Minute, "files were not removed", func() bool {
		return strings.TrimSpace(command("docker", "exec", machine, "sh", "-c", "ls /var/lib/modkitsu/servers; getent passwd | grep mks- || true")) == ""
	})
}

// Every other kind of server starts, also where it has an installer or needs an old Java.
func TestRealNodeLoaders(t *testing.T) {
	t.Parallel()
	runtime := cmp.Or(os.Getenv("MODKITSU_NODE_RUNTIME"), "native")
	m := boot(t, runtime, "1", "")
	room := make(chan struct{}, 3) // for as many at once as a small machine holds
	for i, of := range [][2]string{{"purpur", ""}, {"folia", ""}, {"leaves", ""}, {"quilt", ""}, {"neoforge", ""}, {"forge", ""}, {"forge", "1.17.1"}} {
		version := of[1]
		if version == "" {
			version = m.latest(t, m.owner, of[0])
		}
		t.Run(of[0]+" "+version, func(t *testing.T) {
			t.Parallel()
			room <- struct{}{}
			defer func() { <-room }()
			port := strconv.Itoa(25570 + i)
			id := m.want(t, m.owner, "POST", "/v1/servers", `{"node_id":"`+m.node+`","name":"`+of[0]+`","loader":"`+of[0]+
				`","game_version":"`+version+`","runtime":"`+runtime+`","memory_mb":2048,"port":`+port+
				`,"eula":true,"properties":{"view-distance":"3","simulation-distance":"3"}}`, 201, "").S("id")
			m.await(t, m.owner, id, "stopped", 10*time.Minute)
			m.want(t, m.owner, "POST", "/v1/servers/"+id+"/power", `{"action":"start"}`, 202, "")
			m.await(t, m.owner, id, "running", 10*time.Minute)
			until(t, 20*time.Second, "nothing listens on the port", func() bool {
				return strings.Contains(m.run(t, "ss", "-ltn"), ":"+port)
			})
			m.snapshot(t, m.owner, id)
			m.want(t, m.owner, "POST", "/v1/servers/"+id+"/power", `{"action":"stop"}`, 202, "")
			m.await(t, m.owner, id, "stopped", 3*time.Minute)
			m.want(t, m.owner, "DELETE", "/v1/servers/"+id, "", 204, "") // the disk does not hold them all
		})
	}
}

// Simple Voice Chat as Modrinth has it, on a server that was started once without us: it is
// moved to the port of the game, and answers through the relay.
func TestRealNodeVoice(t *testing.T) {
	t.Parallel()
	m := boot(t, "native", "1", "")
	m.relay(t)
	id := m.want(t, m.owner, "POST", "/v1/servers", `{"node_id":"`+m.node+`","name":"voice","loader":"neoforge","game_version":"1.21.1",
		"runtime":"native","memory_mb":2048,"port":25570,"eula":true,"properties":{"view-distance":"3","simulation-distance":"3"},"relay":true}`, 201, "").S("id")
	m.await(t, m.owner, id, "stopped", 10*time.Minute)
	m.want(t, m.owner, "POST", "/v1/servers/"+id+"/content", `{"source":"modrinth","project_id":"9eGKb6K1","version_id":""}`, 200, "")
	listens := func(want string) {
		t.Helper()
		until(t, 5*time.Minute, "voice chat is not at "+want, func() bool { return strings.Contains(m.run(t, "ss", "-Hlun"), want+" ") })
	}
	// As when the machine starts: systemd brings the server up, and nobody pressed anything.
	unit := "modkitsu-" + id + ".service"
	m.run(t, "systemctl", "stop", "modkitsu-helper.service")
	m.run(t, "rm", "-rf", "/var/lib/modkitsu/servers/"+id+"/config/voicechat")
	m.run(t, "systemctl", "start", unit)
	listens(":24454")
	m.run(t, "systemctl", "start", "modkitsu-helper.service", "modkitsu-agent.service") // it stopped along with the helper
	until(t, time.Minute, "voice chat was not moved", func() bool {
		return strings.Contains(m.run(t, "cat", "/var/lib/modkitsu/servers/"+id+"/config/voicechat/voicechat-server.properties"), "port=-1")
	})
	m.run(t, "systemctl", "restart", unit)
	listens(":25570")

	var way svctest.Response
	until(t, 30*time.Second, "the node did not connect to the relay", func() bool {
		way = svctest.Do(t, m.owner, "POST", m.URL+"/v1/servers/"+id+"/relay-ticket", "")
		return way.Status == 201
	})
	x := way.Body["relays"].([]any)[0].(map[string]any)
	c, err := tls.Dial("tcp", strings.Replace(x["address"].(string), "host.docker.internal", "127.0.0.1", 1), &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // a test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	// Its own ping: the mark of its packets, the name of this question, then a name and a time to give back.
	ask := uuid.MustParse("58bc9ae9-c7a8-45e4-a11c-efbb67199425")
	payload := append(append([]byte{0xff}, ask[:]...), 24)
	mine := append([]byte("0123456789abcdef"), 0, 0, 0, 0, 0, 0, 0, 7)
	payload = append(payload, mine...)
	packet := append(binary.BigEndian.AppendUint16([]byte(way.S("ticket")+" voice\n"), uint16(len(payload))), payload...)
	if _, err := c.Write(packet); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 3+len(mine)) // that it is ready, the length, and what was asked
	if _, err := io.ReadFull(c, got); err != nil || got[0] != 0 || string(got[3:]) != string(mine) {
		t.Fatalf("voice chat answered %v, %v", got, err)
	}
}

// settled waits until a server's snapshots are neither made nor put back.
func (a app) settled(t *testing.T, c who, id string) (r svctest.Response) {
	t.Helper()
	until(t, 5*time.Minute, "the snapshot was never done", func() bool {
		r = a.want(t, c, "GET", "/v1/servers/"+id+"/snapshots", "", 200, "")
		return r.S("doing") == ""
	})
	if r.S("failed") != "" {
		t.Fatalf("snapshot: %s", r.S("failed"))
	}
	return r
}

// snapshot makes one of the whole server and returns its name.
func (a app) snapshot(t *testing.T, c who, id string) string {
	t.Helper()
	before, _ := a.settled(t, c, id).Body["items"].([]any)
	a.want(t, c, "POST", "/v1/servers/"+id+"/snapshots", `{"worlds_only":false}`, 202, "")
	items, _ := a.settled(t, c, id).Body["items"].([]any)
	if len(items) != len(before)+1 {
		t.Fatalf("%d snapshots, then %d", len(before), len(items))
	}
	return items[0].(map[string]any)["name"].(string)
}

// reachable forwards a port that the machine under test can dial to target.
func reachable(t *testing.T, target string) string {
	t.Helper()
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = in.Close() }()
				out, err := net.Dial("tcp", target)
				if err != nil {
					return
				}
				defer func() { _ = out.Close() }()
				go func() { _, _ = io.Copy(out, in) }()
				_, _ = io.Copy(in, out)
			}()
		}
	}()
	return strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
}

func (a app) latest(t *testing.T, c who, loader string) string {
	t.Helper()
	return a.stable(t, c, loader)[0]
}

// stable is every stable version of the game that loader has a server for, the newest first.
func (a app) stable(t *testing.T, c who, loader string) (out []string) {
	t.Helper()
	items, _ := a.want(t, c, "GET", "/v1/loaders/"+loader+"/versions", "", 200, "").Body["items"].([]any)
	for _, i := range items {
		if v := i.(map[string]any); v["stable"] == true {
			out = append(out, v["id"].(string))
		}
	}
	if len(out) < 2 {
		t.Fatalf("stable versions of %s: %q", loader, out)
	}
	return out
}

func (a app) await(t *testing.T, c who, id, status string, d time.Duration) {
	t.Helper()
	until(t, d, "server never became "+status, func() bool {
		s := a.want(t, c, "GET", "/v1/servers/"+id, "", 200, "")
		if got := s.S("status"); got == "failed" || got == "crashed" && status != "crashed" {
			t.Fatalf("server %s: %s", got, s.S("error"))
		}
		return s.S("status") == status
	})
}
