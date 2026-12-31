//go:build linux

package host

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// fakeJava stands in for a JRE: it behaves as a Minecraft server on its console.
const fakeJava = `#!/bin/sh
echo "Done (1.0s)! For help, type \"help\""
while read -r line; do
  echo "got: $line"
  case $line in
    stop) echo "saved"; exit 0 ;;
    crash) exit 1 ;;
  esac
done
exit 3
`

func targz(t *testing.T, name, content string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(content))
	_ = w.Close()
	_ = gz.Close()
	return b.Bytes()
}

// Servers that are made at the same time wait for one Java, and none sees half of it.
func TestJavaIsInstalledOnce(t *testing.T) {
	jre := targz(t, "jdk/bin/java", fakeJava)
	var asked atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write(jre)
	}))
	defer s.Close()
	h := Host{Root: t.TempDir(), Policy: Policy{DownloadHosts: []string{"127.0.0.1"}}}
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if err := h.java(t.Context(), nodeproto.Server{JavaMajor: 25, Java: nodeproto.Download{URL: s.URL, SHA256: sum(jre)}}); err != nil {
				t.Error(err)
			} else if _, err := os.Stat(filepath.Join(h.javaDir(25), "bin", "java")); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if asked.Load() != 1 {
		t.Errorf("downloaded %d times", asked.Load())
	}
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestNativeServerLifecycle(t *testing.T) {
	if os.Getenv("MODKITSU_SYSTEMD") == "" {
		t.Skip("set MODKITSU_SYSTEMD=1 on a machine with a user systemd")
	}
	ctx := context.Background()
	jre, jar := targz(t, "jdk/bin/java", fakeJava), []byte("not really a jar")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jre" {
			_, _ = w.Write(jre)
			return
		}
		_, _ = w.Write(jar)
	}))
	defer s.Close()
	h := Host{Root: t.TempDir(), User: true, Policy: Policy{DownloadHosts: []string{"127.0.0.1"}, MinPort: 1024, MaxPort: 65535}}
	spec := nodeproto.Server{ID: uuid.New(), Runtime: "native", MemoryMB: 512, CPUPercent: 50, Port: 25599, JavaMajor: 25, EULA: true,
		Java: nodeproto.Download{URL: s.URL + "/jre", SHA256: sum(jre)}, Jar: nodeproto.Download{URL: s.URL + "/jar", SHA256: sum(jar)},
		Properties: map[string]string{"motd": "hi"}}
	t.Cleanup(func() { _ = h.Delete(context.Background(), spec.ID) })

	bad := spec
	bad.Jar.SHA256 = strings.Repeat("0", 64)
	if err := h.Apply(ctx, nodeproto.Apply{Server: bad}); err == nil || !strings.Contains(err.Error(), "hash") {
		t.Fatalf("wrong hash: %v", err)
	}
	bad = spec
	bad.Jar.URL = "https://evil.example/server.jar"
	if err := h.Apply(ctx, nodeproto.Apply{Server: bad}); err == nil || !strings.Contains(err.Error(), "policy") {
		t.Fatalf("unlisted host: %v", err)
	}
	if err := h.Apply(ctx, nodeproto.Apply{Server: spec}); err != nil {
		t.Fatal(err)
	}
	props, _ := os.ReadFile(filepath.Join(h.dir(spec.ID), "server.properties"))
	if !strings.Contains(string(props), "motd=hi") || !strings.Contains(string(props), "server-port=25599") {
		t.Fatalf("properties: %s", props)
	}

	wait := func(status string) {
		t.Helper()
		var got []nodeproto.ServerState
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			var err error
			if got, err = h.States(ctx); err != nil {
				t.Fatal(err)
			}
			if len(got) == 1 && got[0].Status == status {
				return
			}
		}
		logs, _ := run(ctx, "journalctl", "--user", "-u", unit(spec.ID)+".service", "-n", "30", "--output=cat")
		t.Fatalf("never %s: %+v\n%s", status, got, logs)
	}
	power := func(action string) {
		t.Helper()
		if err := h.Power(ctx, nodeproto.Power{ID: spec.ID, Action: action}); err != nil {
			t.Fatal(err)
		}
	}
	wait(nodeproto.Stopped)
	if err := h.Send(spec.ID, "say early"); err == nil {
		t.Fatal("typed into a stopped server")
	}
	power("start")
	wait(nodeproto.Running)
	if err := h.Send(spec.ID, "two\nlines"); err == nil {
		t.Fatal("two commands as one")
	}
	if err := h.Send(spec.ID, "say hello"); err != nil {
		t.Fatal(err)
	}
	power("restart")
	wait(nodeproto.Running)
	power("stop")
	wait(nodeproto.Stopped)
	logs, _ := run(ctx, "journalctl", "--user", "-u", unit(spec.ID)+".service", "--output=cat")
	if !strings.Contains(logs, "got: say hello") || !strings.Contains(logs, "saved") {
		t.Fatalf("console:\n%s", logs)
	}
	power("start")
	wait(nodeproto.Running)
	power("kill")
	wait(nodeproto.Stopped)
	time.Sleep(12 * time.Second) // past RestartSec: a killed server must stay down
	wait(nodeproto.Stopped)
	power("start")
	wait(nodeproto.Running)
	if err := h.Send(spec.ID, "crash"); err != nil {
		t.Fatal(err)
	}
	wait(nodeproto.Crashed) // AutoRestart is off
	if states, _ := h.States(t.Context()); len(states) != 1 || states[0].Reason != nodeproto.CrashError {
		t.Fatalf("states after a crash: %+v", states)
	}
	// One that ended by itself is not told to stop: its next start would read that.
	power("start")
	wait(nodeproto.Running)
	time.Sleep(3 * time.Second)
	wait(nodeproto.Running)

	if err := h.Delete(ctx, spec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.dir(spec.ID)); !os.IsNotExist(err) {
		t.Fatal("files remain")
	}
}

func TestUnpackStaysInside(t *testing.T) {
	outside := t.TempDir()
	dir := filepath.Join(outside, "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = unpack(bytes.NewReader(targz(t, "jdk/../../escaped", "x")), dir)
	if _, err := os.Stat(filepath.Join(outside, "escaped")); err == nil {
		t.Fatal("an entry escaped")
	}
}
