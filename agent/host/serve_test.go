package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

type recorder struct{ did []string }

func (r *recorder) Runtimes() []string { return []string{"native"} }
func (r *recorder) Apply(_ context.Context, a nodeproto.Apply) error {
	r.did = append(r.did, "apply "+a.Server.Runtime)
	return errors.New("disk is full")
}
func (r *recorder) Power(_ context.Context, p nodeproto.Power) error {
	r.did = append(r.did, p.Action)
	return nil
}
func (r *recorder) Send(_ uuid.UUID, line string) error {
	r.did = append(r.did, "typed "+line)
	return nil
}
func (r *recorder) Logs(_ context.Context, _ uuid.UUID, line func(string)) error {
	line("one")
	line(strings.Repeat("x", 100_000))
	line("two")
	return nil
}
func (r *recorder) Files(_ context.Context, op nodeproto.FileOp) (any, error) {
	return []nodeproto.FileEntry{{Name: op.Op}}, nil
}
func (r *recorder) ReadFile(_ context.Context, _ uuid.UUID, path string, send func(int64, io.Reader) error) error {
	if path == "missing" {
		return errors.New("no such file")
	}
	return send(int64(len(path)), strings.NewReader(path))
}
func (r *recorder) Snapshots(_ context.Context, op nodeproto.SnapshotOp) (any, error) {
	return nodeproto.SnapshotList{Doing: op.Op}, nil
}
func (r *recorder) ReadSnapshot(_ context.Context, _ uuid.UUID, name string, send func(int64, io.Reader) error) error {
	return send(1, strings.NewReader("s"))
}
func (r *recorder) WriteFile(_ context.Context, _ uuid.UUID, path string, body io.Reader) error {
	b, err := io.ReadAll(body)
	r.did = append(r.did, "wrote "+path+"="+string(b))
	return err
}
func (r *recorder) Delete(context.Context, uuid.UUID) error {
	r.did = append(r.did, "delete")
	return nil
}
func (r *recorder) States(context.Context) ([]nodeproto.ServerState, error) {
	return []nodeproto.ServerState{{Status: "running"}}, nil
}

func TestHelperSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nodes run Linux")
	}
	socket := filepath.Join(t.TempDir(), "h.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Skip("no unix sockets here:", err)
	}
	r := &recorder{}
	s := &http.Server{Handler: Handler(r)}
	go func() { _ = s.Serve(ln) }()
	defer func() { _ = s.Close() }()
	remote, ctx := Dial(socket), context.Background()

	if err := remote.Apply(ctx, nodeproto.Apply{Server: nodeproto.Server{Runtime: "native"}}); err == nil || err.Error() != "disk is full" {
		t.Fatalf("apply: %v", err)
	}
	if err := remote.Power(ctx, nodeproto.Power{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if err := remote.Delete(ctx, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if states, err := remote.States(ctx); err != nil || len(states) != 1 || remote.Runtimes()[0] != "native" {
		t.Fatalf("states: %v %v", states, err)
	}
	var got []string
	if err := remote.Logs(ctx, uuid.New(), func(l string) { got = append(got, l) }); err != nil || len(got) != 3 || got[2] != "two" || len(got[1]) > 20_000 {
		t.Fatalf("logs: %d %v", len(got), err)
	}
	if out, err := remote.Files(ctx, nodeproto.FileOp{Op: "list"}); err != nil || !strings.Contains(string(out.(json.RawMessage)), `"name":"list"`) {
		t.Fatalf("files: %v %v", out, err)
	}
	var read []byte
	if err := remote.ReadFile(ctx, uuid.New(), "a b&c", func(_ int64, body io.Reader) (err error) {
		read, err = io.ReadAll(body)
		return err
	}); err != nil || string(read) != "a b&c" {
		t.Fatalf("read: %q %v", read, err)
	}
	if err := remote.ReadFile(ctx, uuid.New(), "missing", nil); err == nil || err.Error() != "no such file" {
		t.Fatalf("missing: %v", err)
	}
	if err := remote.WriteFile(ctx, uuid.New(), "new", strings.NewReader("body")); err != nil {
		t.Fatal(err)
	}
	if _, err := Do(ctx, r, nodeproto.Command{Kind: "shell", Payload: []byte(`"rm -rf /"`)}); err == nil {
		t.Fatal("an unknown command ran")
	}
	if got := strings.Join(r.did, ","); got != "apply native,start,delete,wrote new=body" {
		t.Fatal(got)
	}
}

// systemd runs ExecStop for a server that ended by itself too, without $MAINPID. A "stop" left in the
// pipe then would start the unit through its socket and end that start at once.
func TestStopIsOnlySaidToARunningServer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs sh")
	}
	pipe := filepath.Join(t.TempDir(), "console")
	for pid, want := range map[string]string{"": "", "gone": "", "alive": "stop\n"} {
		c := exec.Command("sh", "-c", stopScript(pipe))
		switch pid {
		case "gone":
			ended := exec.Command("true")
			if err := ended.Run(); err != nil {
				t.Fatal(err)
			}
			c.Env = append(os.Environ(), "MAINPID="+strconv.Itoa(ended.Process.Pid))
		case "alive":
			server := exec.Command("sleep", "1")
			if err := server.Start(); err != nil {
				t.Fatal(err)
			}
			go func() { _ = server.Wait() }()
			c.Env = append(os.Environ(), "MAINPID="+strconv.Itoa(server.Process.Pid))
		}
		if err := os.WriteFile(pipe, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%q: %v: %s", pid, err, out)
		}
		if got, _ := os.ReadFile(pipe); string(got) != want {
			t.Errorf("%q: the console got %q", pid, got)
		}
	}
}

func TestUnitsHoldNoWayOut(t *testing.T) {
	h := Host{Root: "/var/lib/modkitsu"}
	s := nodeproto.Server{ID: uuid.New(), Runtime: "native", MemoryMB: 2048, CPUPercent: 150, Port: 25565, JavaMajor: 25, AutoRestart: true}
	_, service := h.units(s)
	for _, want := range []string{"User=mks-", "NoNewPrivileges=yes", "ProtectSystem=strict", "MemoryMax=2048M", "CPUQuota=150%",
		"-Xmx1639M", "Environment=MALLOC_ARENA_MAX=2", "Restart=on-failure", "IPAddressDeny=169.254.169.254"} {
		if !strings.Contains(service, want) {
			t.Errorf("native unit lacks %q", want)
		}
	}
	s.Runtime = "docker"
	_, service = h.units(s)
	for _, want := range []string{"--cap-drop", "no-new-privileges", "--read-only", "$$(id -u mks-", "MALLOC_ARENA_MAX=2", "docker.io/library/eclipse-temurin:25-jre"} {
		if !strings.Contains(service, want) {
			t.Errorf("docker unit lacks %q:\n%s", want, service)
		}
	}
	s.JavaMajor, s.Setup = 16, &nodeproto.Setup{Kind: "forge"} // there is no JRE of 16
	if _, service = h.units(s); !strings.Contains(service, "eclipse-temurin:16-jdk") || !strings.Contains(service, "-Xmx1408M") {
		t.Errorf("Forge 1.17.1:\n%s", service)
	}
	if strings.Contains(service, "--privileged") || strings.Contains(service, "docker.sock") {
		t.Error("the container can reach the machine")
	}
}
