// Package host is what the agent does to its machine: a fixed set of operations on
// Minecraft servers, each of them one systemd unit. Nothing here runs a command
// line it was given.
package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/machine"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// Policy is what the owner of the machine allows. It is read from a file only they
// can write: nothing ModKitsu sends can loosen it.
type Policy struct {
	// DownloadHosts are the only places server software, Java, mods and plugins come from.
	DownloadHosts []string `json:"download_hosts"`
	MinPort       int      `json:"min_port"`
	MaxPort       int      `json:"max_port"`
	// AutoUpdate lets the agent replace itself by a newer one that its makers signed.
	AutoUpdate bool `json:"auto_update"`
	// SnapshotDir is where snapshots are kept, such as on another disk; empty: beside the servers.
	SnapshotDir string `json:"snapshot_dir"`
	// Bucket is from bucket.json beside the policy, which only root reads.
	Bucket *Bucket `json:"-"`
}

// DefaultPolicy allows the official sources.
var DefaultPolicy = Policy{
	DownloadHosts: []string{"piston-data.mojang.com", "fill-data.papermc.io", "meta.fabricmc.net",
		"api.purpurmc.org", "api.leavesmc.org", "maven.quiltmc.org", "maven.minecraftforge.net", "maven.neoforged.net",
		"github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com",
		// Mods and plugins: of ModKitsu, Modrinth and CurseForge.
		"modkitsu.com", "storage.modkitsu.com", "cdn.modrinth.com", "edge.forgecdn.net", "mediafilez.forgecdn.net"},
	MinPort: 1024, MaxPort: 65535, AutoUpdate: true,
}

// LoadPolicy reads path over the default; a missing file is the default.
func LoadPolicy(path string) (Policy, error) {
	p := DefaultPolicy
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		b = []byte("{}")
	case err != nil:
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	if p.SnapshotDir != "" && !filepath.IsAbs(p.SnapshotDir) {
		return p, fmt.Errorf("%s: snapshot_dir must be a whole path", path)
	}
	p.Bucket, err = loadBucket(filepath.Join(filepath.Dir(path), "bucket.json"))
	return p, err
}

// Host runs the servers of one machine.
type Host struct {
	Root   string // servers, Java and the console pipes live below it
	Policy Policy
	// User runs units in the caller's own systemd, without a user per server.
	// It is for development: the servers can then read each other's files.
	User bool
}

// Runtimes lists what this machine can run servers with.
func (h Host) Runtimes() []string {
	out := []string{"native"}
	for _, engine := range []string{"podman", "docker"} {
		if _, err := os.Stat("/usr/bin/" + engine); err == nil {
			out = append(out, engine)
		}
	}
	return out
}

func (h Host) dir(id uuid.UUID) string  { return filepath.Join(h.Root, "servers", id.String()) }
func (h Host) pipe(id uuid.UUID) string { return filepath.Join(h.Root, "run", id.String()+".stdin") }
func (h Host) spec(id uuid.UUID) string { return filepath.Join(h.Root, "specs", id.String()+".json") }

func unit(id uuid.UUID) string { return "modkitsu-" + id.String() }

// account is the Linux user of one server.
func account(id uuid.UUID) string {
	s := strings.ReplaceAll(id.String(), "-", "")
	return "mks-" + s[len(s)-12:]
}

func (h Host) unitDir() (string, error) {
	if !h.User {
		return "/etc/systemd/system", nil
	}
	config, err := os.UserConfigDir()
	return filepath.Join(config, "systemd", "user"), err
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (h Host) systemctl(ctx context.Context, args ...string) (string, error) {
	if h.User {
		args = append([]string{"--user"}, args...)
	}
	return run(ctx, "systemctl", args...)
}

func (h Host) check(s nodeproto.Server) error {
	switch {
	case s.ID == uuid.Nil:
		return errors.New("no server id")
	case !slices.Contains(h.Runtimes(), s.Runtime):
		return fmt.Errorf("this node has no %q runtime", s.Runtime)
	case s.Port < h.Policy.MinPort || s.Port > h.Policy.MaxPort:
		return fmt.Errorf("port %d is outside what this node allows", s.Port)
	case s.MemoryMB < 512 || s.MemoryMB > 1<<20 || s.CPUPercent < 0 || s.CPUPercent > 100_000:
		return errors.New("memory or processor limit out of range")
	case s.JavaMajor < 8 || s.JavaMajor > 99:
		return errors.New("unknown Java version")
	case !s.EULA:
		return errors.New("the Minecraft EULA was not accepted")
	case s.Setup != nil && !known(s.Setup):
		return errors.New("this agent does not know how to install that; update it")
	}
	return nil
}

// Apply installs a server or changes it. A running one takes the change at its
// next start.
func (h Host) Apply(ctx context.Context, a nodeproto.Apply) error {
	s := a.Server
	if err := h.check(s); err != nil {
		return err
	}
	if err := settle(ctx, s.ID); err != nil {
		return err
	}
	dir := h.dir(s.ID)
	for _, d := range []string{filepath.Dir(dir), filepath.Join(h.Root, "run"), filepath.Join(h.Root, "specs")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if s.Runtime == "native" {
		if err := h.java(ctx, s); err != nil {
			return fmt.Errorf("install Java %d: %w", s.JavaMajor, err)
		}
	}
	// Writes into the server's directory go through a Root: what runs there may
	// have left links that point elsewhere.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	previous, _ := h.read(s.ID)
	fresh := a.Reinstall || previous.Jar != s.Jar || !reflect.DeepEqual(previous.Setup, s.Setup) || launcher(root, s.Setup) == ""
	if fresh {
		name := "server.jar"
		if s.Setup != nil {
			name = installer
		}
		if err := h.fetchInto(ctx, root, name, s.Jar); err != nil {
			return fmt.Errorf("download the server: %w", err)
		}
	}
	if err := root.WriteFile("eula.txt", []byte("# Accepted in ModKitsu by the owner: https://aka.ms/MinecraftEULA\neula=true\n"), 0o640); err != nil {
		return err
	}
	if err := writeProperties(root, s); err != nil {
		return err
	}
	if !h.User {
		if err := h.own(ctx, s.ID, dir); err != nil {
			return err
		}
	}
	if fresh && s.Setup != nil {
		if err := h.setup(ctx, root, s); err != nil {
			return err
		}
	}
	if err := h.writeUnits(s); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(h.spec(s.ID), b, 0o600); err != nil {
		return err
	}
	_, err = h.systemctl(ctx, "daemon-reload")
	return err
}

// own gives the server's directory to its own user.
func (h Host) own(ctx context.Context, id uuid.UUID, dir string) error {
	name := account(id)
	if _, err := run(ctx, "id", "-u", name); err != nil {
		if _, err := run(ctx, "useradd", "--system", "--user-group", "--no-create-home", "--home-dir", dir,
			"--shell", "/usr/sbin/nologin", name); err != nil {
			return err
		}
	}
	// -h changes links themselves, never what they point at.
	_, err := run(ctx, "chown", "-R", "-h", name+":"+name, dir)
	return err
}

func (h Host) writeUnits(s nodeproto.Server) error {
	units, err := h.unitDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(units, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(units) // nothing is written beside it
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	socket, service := h.units(s)
	for name, content := range map[string]string{unit(s.ID) + ".socket": socket, unit(s.ID) + ".service": service} {
		if err := root.WriteFile(name, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// writeProperties keeps what the server or its owner wrote and sets what
// ModKitsu was asked to.
func writeProperties(root *os.Root, s nodeproto.Server) error {
	set := map[string]string{}
	for k, v := range s.Properties {
		if strings.ContainsAny(k, "=:\r\n") || strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("server.properties: %q is more than one setting", k)
		}
		set[k] = v
	}
	set["server-port"] = strconv.Itoa(s.Port)
	set["enable-rcon"] = "false"
	set["server-ip"] = ""
	// In a container the engine decides who reaches the port.
	if s.Local && s.Runtime == "native" {
		set["server-ip"] = "127.0.0.1"
	}
	_, err := rewrite(root, "server.properties", set)
	return err
}

// rewrite sets these lines of a properties file and keeps the others.
func rewrite(root *os.Root, name string, set map[string]string) (changed bool, err error) {
	old, err := root.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	var out []string
	for line := range strings.Lines(string(old)) {
		line = strings.TrimRight(line, "\r\n")
		key, _, _ := strings.Cut(line, "=")
		if _, replaced := set[strings.TrimSpace(key)]; !replaced && line != "" {
			out = append(out, line)
		}
	}
	for _, k := range slices.Sorted(mapsKeys(set)) {
		out = append(out, k+"="+set[k])
	}
	now := strings.Join(out, "\n") + "\n"
	if now == string(old) {
		return false, nil
	}
	return true, root.WriteFile(name, []byte(now), 0o640)
}

func (h Host) read(id uuid.UUID) (s nodeproto.Server, err error) {
	b, err := os.ReadFile(h.spec(id))
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

// Power starts or ends a server.
func (h Host) Power(ctx context.Context, p nodeproto.Power) error {
	if _, err := h.read(p.ID); err != nil {
		return errors.New("no such server on this node")
	}
	service, socket := unit(p.ID)+".service", unit(p.ID)+".socket"
	stop := func() error {
		// The socket goes too, so nothing typed now waits for the next start.
		_, err := h.systemctl(ctx, "stop", service, socket)
		return err
	}
	start := func() error {
		if err := settled(p.ID); err != nil {
			return err
		}
		s, err := h.read(p.ID)
		if err != nil {
			return err
		}
		if err := h.space(s); err != nil {
			return err
		}
		if err := h.voice(ctx, s); err != nil {
			return err
		}
		if err := h.writeUnits(s); err != nil { // those of an older agent may lack what this one knows
			return err
		}
		if _, err := h.systemctl(ctx, "daemon-reload"); err != nil {
			return err
		}
		_, _ = h.systemctl(ctx, "reset-failed", service)
		_, err = h.systemctl(ctx, "start", service)
		return err
	}
	switch p.Action {
	case "start":
		return start()
	case "stop":
		return stop()
	case "restart":
		if err := stop(); err != nil {
			return err
		}
		return start()
	case "kill":
		// Stopping afterwards cancels the automatic restart a killed unit gets.
		_, _ = h.systemctl(ctx, "kill", "--signal=KILL", service)
		err := stop()
		_, _ = h.systemctl(ctx, "reset-failed", service)
		return err
	}
	return fmt.Errorf("unknown action %q", p.Action)
}

// Delete ends a server and removes its files.
func (h Host) Delete(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return errors.New("no server id")
	}
	abandon(id)
	if _, err := h.read(id); err == nil {
		if err := h.Power(ctx, nodeproto.Power{ID: id, Action: "kill"}); err != nil {
			return err
		}
	}
	units, err := h.unitDir()
	if err != nil {
		return err
	}
	for _, path := range []string{filepath.Join(units, unit(id)+".service"), filepath.Join(units, unit(id)+".socket"),
		h.spec(id), h.pipe(id)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, dir := range []string{h.dir(id), h.snapshots(id)} {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	if !h.User {
		_, _ = run(ctx, "userdel", account(id))
	}
	_, err = h.systemctl(ctx, "daemon-reload")
	return err
}

// Send types one line into the console of a running server.
func (h Host) Send(id uuid.UUID, line string) error {
	if len(line) > 1000 || strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return errors.New("a command is one line of at most 1000 characters")
	}
	info, err := os.Lstat(h.pipe(id))
	if err != nil || info.Mode()&fs.ModeNamedPipe == 0 {
		return errors.New("the server is not running")
	}
	f, err := openPipe(h.pipe(id))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_ = f.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err = f.WriteString(line + "\n")
	return err
}

// Logs writes the last lines of a server's console and then what comes, until
// ctx ends.
func (h Host) Logs(ctx context.Context, id uuid.UUID, line func(string)) error {
	if _, err := h.read(id); err != nil {
		return errors.New("no such server on this node")
	}
	args := []string{"--follow", "--lines=500", "--output=cat", "--unit=" + unit(id) + ".service"}
	if h.User {
		args = append([]string{"--user"}, args...)
	}
	cmd := exec.CommandContext(ctx, "journalctl", args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = scan(out, line)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// readyStarts are the runs of units already seen ready, so their logs are read once.
var readyStarts sync.Map

// States says what every server of the node is doing.
func (h Host) States(ctx context.Context) ([]nodeproto.ServerState, error) {
	entries, err := os.ReadDir(filepath.Join(h.Root, "specs"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []nodeproto.ServerState
	for _, e := range entries {
		id, err := uuid.Parse(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			continue
		}
		s, err := h.state(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (h Host) state(ctx context.Context, id uuid.UUID) (nodeproto.ServerState, error) {
	out := nodeproto.ServerState{ID: id, Status: nodeproto.Stopped}
	shown, err := h.systemctl(ctx, "show", unit(id)+".service", "-p", "ActiveState", "-p", "Result", "-p", "ExecMainStatus", "-p", "ControlGroup", "-p", "InvocationID", "-p", "ActiveEnterTimestampMonotonic",
		"-p", "IPIngressBytes", "-p", "IPEgressBytes")
	if err != nil {
		return out, err
	}
	property := map[string]string{}
	for line := range strings.Lines(shown) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		property[k] = v
	}
	s, err := h.read(id)
	out.Port, out.DiskMB, out.OnlineMode = s.Port, h.folderMB(id), h.onlineMode(id)
	if s.DiskMB > 0 && out.DiskMB > s.DiskMB {
		out.Reason = nodeproto.DiskFull
		if property["ActiveState"] == "active" {
			slog.WarnContext(ctx, "a server filled its storage and is stopped", "server", id, "mb", out.DiskMB)
			go func() { _ = h.Power(context.WithoutCancel(ctx), nodeproto.Power{ID: id, Action: "stop"}) }()
		}
	}
	if property["ActiveState"] == "active" {
		group := property["ControlGroup"]
		if err == nil && s.Runtime != "native" {
			group = "" // the unit itself holds only the engine's client
			if pid := containerPID(ctx, s); pid != "" {
				group = groupOf(pid)
				received, sent := machine.Traffic(pid)
				out.Traffic = &nodeproto.Traffic{Received: received, Sent: sent}
			}
		} else {
			out.Traffic = h.traffic(ctx, unit(id)+".service", property)
		}
		out.MemoryMB, out.CPUPercent = consumption(id, group)
	}
	switch property["ActiveState"] {
	case "failed":
		out.Status = nodeproto.Crashed
		if out.Reason == nodeproto.DiskFull {
			break
		}
		out.Reason = nodeproto.CrashError
		// An engine reports the kill of its container as status 137.
		if property["Result"] == "oom-kill" || property["ExecMainStatus"] == "137" {
			out.Reason = nodeproto.CrashMemory
		}
	case "activating", "reloading":
		out.Status = nodeproto.Starting
	case "deactivating":
		out.Status = nodeproto.Stopping
	case "active":
		out.Status, out.Since = nodeproto.Starting, startedAt(property["ActiveEnterTimestampMonotonic"])
		// Minecraft says "Done (" when the world is loaded and players may join.
		// No --lines: before systemd 252 it limits what is searched, not what is found.
		start := property["InvocationID"]
		if _, ready := readyStarts.Load(start); ready {
			if out.Status, out.Players = nodeproto.Running, players(ctx, s.Port); out.Players != nil {
				known, _ := crowds.LoadOrStore(id, &crowd{})
				known.(*crowd).add(out.Players, time.Now())
			}
			break
		}
		args := []string{"--quiet", "--output=cat", "--grep=Done \\(", "_SYSTEMD_INVOCATION_ID=" + start}
		if h.User {
			args = append([]string{"--user"}, args...)
		}
		if found, err := run(ctx, "journalctl", args...); err == nil && strings.Contains(found, "Done (") {
			readyStarts.Store(start, true)
			out.Status = nodeproto.Running
		}
	}
	return out, nil
}
