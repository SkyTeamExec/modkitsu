package host

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func filesHost(t *testing.T) (Host, uuid.UUID, string) {
	t.Helper()
	h := Host{Root: t.TempDir(), User: true, Policy: DefaultPolicy}
	id := uuid.New()
	for _, d := range []string{h.dir(id), filepath.Join(h.Root, "specs")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(h.spec(id), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.Root, "secret"), []byte("of the machine"), 0o600); err != nil {
		t.Fatal(err)
	}
	return h, id, h.dir(id)
}

func names(t *testing.T, out any) string {
	t.Helper()
	var n []string
	for _, e := range out.([]nodeproto.FileEntry) {
		n = append(n, e.Name)
	}
	return strings.Join(n, ",")
}

func TestFiles(t *testing.T) {
	h, id, dir := filesHost(t)
	ctx := context.Background()
	do := func(op nodeproto.FileOp) any {
		t.Helper()
		op.ID = id
		out, err := h.Files(ctx, op)
		if err != nil {
			t.Fatalf("%+v: %v", op, err)
		}
		return out
	}
	if err := h.WriteFile(ctx, id, "config/a.yml", strings.NewReader("one")); err != nil {
		t.Fatal(err)
	}
	do(nodeproto.FileOp{Op: "mkdir", Path: "world"})
	if got := names(t, do(nodeproto.FileOp{Op: "list", Path: ""})); got != "config,world" {
		t.Fatal(got)
	}
	do(nodeproto.FileOp{Op: "copy", Path: "config", To: "world/config"})
	do(nodeproto.FileOp{Op: "rename", Path: "world/config/a.yml", To: "world/b.yml"})
	do(nodeproto.FileOp{Op: "zip", Paths: []string{"world"}, To: "backup.zip"})
	do(nodeproto.FileOp{Op: "delete", Paths: []string{"world", "config"}})
	do(nodeproto.FileOp{Op: "unzip", Path: "backup.zip", To: "back"})
	var got bytes.Buffer
	if err := h.ReadFile(ctx, id, "back/world/b.yml", func(size int64, r io.Reader) error {
		_, err := io.Copy(&got, r)
		return err
	}); err != nil || got.String() != "one" {
		t.Fatalf("read: %q %v", got.String(), err)
	}
	if _, err := h.Files(ctx, nodeproto.FileOp{ID: uuid.New(), Op: "list"}); err == nil {
		t.Fatal("a server that is not here was listed")
	}
	_ = dir
}

func TestFilesStayInTheServer(t *testing.T) {
	h, id, dir := filesHost(t)
	ctx := context.Background()
	refused := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s was allowed", what)
		}
	}
	read := func(p string) error {
		return h.ReadFile(ctx, id, p, func(int64, io.Reader) error { return nil })
	}
	op := func(o nodeproto.FileOp) error {
		o.ID = id
		_, err := h.Files(ctx, o)
		return err
	}
	for _, p := range []string{"../../secret", "/etc/passwd", "a/../../../secret", ""} {
		refused("read "+p, read(p))
		refused("write "+p, h.WriteFile(ctx, id, p, strings.NewReader("x")))
	}
	refused("delete the server", op(nodeproto.FileOp{Op: "delete", Paths: []string{"."}}))
	refused("delete above", op(nodeproto.FileOp{Op: "delete", Paths: []string{".."}}))

	if runtime.GOOS != "windows" {
		// What a plugin could leave behind.
		if err := os.Symlink(filepath.Join(h.Root, "secret"), filepath.Join(dir, "link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(h.Root, filepath.Join(dir, "up")); err != nil {
			t.Fatal(err)
		}
		refused("read through a link", read("link"))
		refused("read through a linked folder", read("up/secret"))
		refused("write through a linked folder", h.WriteFile(ctx, id, "up/secret", strings.NewReader("x")))
		refused("copy through a link", op(nodeproto.FileOp{Op: "copy", Path: "up/secret", To: "stolen"}))
	}
	if b, _ := os.ReadFile(filepath.Join(h.Root, "secret")); string(b) != "of the machine" {
		t.Fatalf("the machine's file changed: %q", b)
	}

	archive := func(name string, size int) {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, _ := w.Create(name)
		_, _ = f.Write(make([]byte, size))
		_ = w.Close()
		if err := os.WriteFile(filepath.Join(dir, "x.zip"), b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive("../../escaped", 1)
	refused("zip slip", op(nodeproto.FileOp{Op: "unzip", Path: "x.zip", To: "out"}))
	if _, err := os.Stat(filepath.Join(h.Root, "servers", "escaped")); err == nil {
		t.Error("an entry escaped")
	}
	maxExtract = 1 << 20
	defer func() { maxExtract = 8 << 30 }()
	archive("big", 2<<20)
	refused("zip bomb", op(nodeproto.FileOp{Op: "unzip", Path: "x.zip", To: "out"}))
}

func TestFetchIsCheckedAndStaysInside(t *testing.T) {
	h, id, dir := filesHost(t)
	jar := []byte("a plugin")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(jar) }))
	defer s.Close()
	digest := sha512.Sum512(jar)
	good := nodeproto.Download{URL: s.URL + "/a.jar", SHA512: hex.EncodeToString(digest[:])}
	fetch := func(path string, from *nodeproto.Download) error {
		_, err := h.Files(context.Background(), nodeproto.FileOp{ID: id, Op: "fetch", Path: path, From: from})
		return err
	}
	if err := fetch("plugins/a.jar", &good); err == nil || !strings.Contains(err.Error(), "policy") {
		t.Fatalf("a host the policy does not name: %v", err)
	}
	h.Policy.DownloadHosts = []string{"127.0.0.1"}
	if err := fetch("plugins/a.jar", &good); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "plugins", "a.jar")); !bytes.Equal(got, jar) {
		t.Fatalf("got %q", got)
	}
	wrong := good
	wrong.SHA512 = strings.Repeat("0", 128)
	for name, bad := range map[string]error{
		"wrong hash": fetch("plugins/b.jar", &wrong),
		"no hash":    fetch("plugins/b.jar", &nodeproto.Download{URL: good.URL}),
		"no source":  fetch("plugins/b.jar", nil),
		"outside":    fetch("../b.jar", &good),
	} {
		if bad == nil {
			t.Errorf("%s was taken", name)
		}
	}
	left, _ := os.ReadDir(filepath.Join(dir, "plugins"))
	if len(left) != 1 {
		t.Fatalf("something refused was left: %v", left)
	}
}

// The fingerprints are from a plain MurmurHash2 with seed 1, over the bytes that are not white space.
func TestSums(t *testing.T) {
	h, id, dir := filesHost(t)
	if err := os.MkdirAll(filepath.Join(dir, "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, "mods", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("a.jar", "jar one")
	put("b.jar", "PK\x03\x04 mod \r\n\tbytes")
	put("notes.txt", "x")
	look := func() []nodeproto.FileSum {
		out, err := h.Files(context.Background(), nodeproto.FileOp{ID: id, Op: "sums", Path: "mods"})
		if err != nil {
			t.Fatal(err)
		}
		return out.([]nodeproto.FileSum)
	}
	got := look()
	sum := sha512.Sum512([]byte("jar one"))
	if len(got) != 2 || got[0].Name != "a.jar" || got[0].SHA512 != hex.EncodeToString(sum[:]) || got[0].Fingerprint != 1806096220 || got[1].Fingerprint != 3582367292 {
		t.Fatalf("sums: %+v", got)
	}
	put("a.jar", "another jar")
	if again := look(); again[0].SHA512 == got[0].SHA512 {
		t.Fatal("a changed file kept its old sum")
	}
}
