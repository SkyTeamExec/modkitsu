package host

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func get(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		return "<" + filepath.Base(err.(*os.PathError).Path) + " is not there>"
	}
	return string(b)
}

func snapshotOf(t *testing.T, h Host, op nodeproto.SnapshotOp) nodeproto.SnapshotList {
	t.Helper()
	if op.Op != "list" {
		if _, err := h.Snapshots(t.Context(), op); err != nil {
			t.Fatalf("%s: %v", op.Op, err)
		}
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		out, err := h.Snapshots(t.Context(), nodeproto.SnapshotOp{ID: op.ID, Op: "list"})
		if err != nil {
			t.Fatal(err)
		}
		if l := out.(nodeproto.SnapshotList); l.Doing == "" {
			return l
		} else if time.Now().After(end) {
			t.Fatalf("still %s", l.Doing)
		}
	}
}

func TestSnapshotComesBack(t *testing.T) {
	h, id, dir := filesHost(t)
	put(t, dir, map[string]string{"world/level.dat": "old", "world/region/r.mca": "blocks", "plugins/a.jar": "a",
		"server.jar": "software 1", "libraries/x.jar": "x", "server.properties": "motd=then\n"})
	l := snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "make"})
	if len(l.Items) != 1 || l.Failed != "" || l.Items[0].Auto || l.Items[0].Size == 0 {
		t.Fatalf("%+v", l)
	}
	name := l.Items[0].Name

	put(t, dir, map[string]string{"world/level.dat": "broken", "world/new.dat": "later", "bad.txt": "x", "server.jar": "software 2", "server.properties": "motd=now\n"})
	if l = snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "restore", Name: name}); l.Failed != "" {
		t.Fatal(l.Failed)
	}
	for path, want := range map[string]string{"world/level.dat": "old", "world/region/r.mca": "blocks", "plugins/a.jar": "a",
		"server.jar": "software 2", "libraries/x.jar": "x"} {
		if got := get(t, dir, path); got != want {
			t.Errorf("%s is %q, want %q", path, got, want)
		}
	}
	for _, gone := range []string{"world/new.dat", "bad.txt"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
	if p := get(t, dir, "server.properties"); !strings.Contains(p, "motd=then") || !strings.Contains(p, "server-port=") {
		t.Errorf("properties: %q", p)
	}

	var sent bytes.Buffer
	if err := h.ReadSnapshot(t.Context(), id, name, func(size int64, r io.Reader) error {
		n, err := io.Copy(&sent, r)
		if n != size {
			t.Errorf("%d bytes, said %d", n, size)
		}
		return err
	}); err != nil || !bytes.HasPrefix(sent.Bytes(), []byte("PK")) {
		t.Fatalf("download: %v", err)
	}
	if l = snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "delete", Name: name}); len(l.Items) != 0 {
		t.Fatalf("not deleted: %+v", l)
	}
}

func TestSnapshotOfTheWorldsLeavesTheRest(t *testing.T) {
	h, id, dir := filesHost(t)
	put(t, dir, map[string]string{"world/level.dat": "old", "plugins/a.jar": "a"})
	l := snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "make", WorldsOnly: true})
	put(t, dir, map[string]string{"world/level.dat": "new", "plugins/a.jar": "b"})
	snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "restore", Name: l.Items[0].Name})
	if get(t, dir, "world/level.dat") != "old" || get(t, dir, "plugins/a.jar") != "b" {
		t.Fatal("more or less than the world came back")
	}
}

func TestRestoreThatWasCutOff(t *testing.T) {
	h, id, dir := filesHost(t)
	put(t, dir, map[string]string{"plugins/a.jar": "new"})
	put(t, filepath.Join(h.Root, "servers", ".old-"+id.String()), map[string]string{"world/level.dat": "the world", "plugins/a.jar": "old"})
	if err := h.takeBack(id); err != nil {
		t.Fatal(err)
	}
	if get(t, dir, "world/level.dat") != "the world" || get(t, dir, "plugins/a.jar") != "new" {
		t.Fatal("the world was lost")
	}
}

// A link is left where it is, unless a world would be missing from the snapshot.
func TestSnapshotDoesNotFollowLinks(t *testing.T) {
	h, id, dir := filesHost(t)
	other := t.TempDir()
	put(t, dir, map[string]string{"world/level.dat": "old"})
	if err := os.Symlink(other, filepath.Join(dir, "elsewhere")); err != nil {
		t.Skip(err) // Windows wants a privilege for it
	}
	l := snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "make"})
	if l.Failed != "" || len(l.Items) != 1 {
		t.Fatalf("%+v", l)
	}
	if l = snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "restore", Name: l.Items[0].Name}); l.Failed != "" {
		t.Fatal(l.Failed)
	}
	if _, err := os.Readlink(filepath.Join(dir, "elsewhere")); err != nil {
		t.Errorf("the link is gone: %v", err)
	}
	put(t, other, map[string]string{"level.dat": "world"})
	if l = snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "make"}); !strings.Contains(l.Failed, "elsewhere is a link") {
		t.Fatalf("a world is missing without a word: %+v", l)
	}
}

func TestSnapshotNamesAndFailures(t *testing.T) {
	h, id, dir := filesHost(t)
	for _, name := range []string{"", "../../secret", "../" + id.String(), "20260101-000000-hand"} {
		for _, op := range []string{"restore", "delete"} {
			if _, err := h.Snapshots(t.Context(), nodeproto.SnapshotOp{ID: id, Op: op, Name: name}); err == nil {
				t.Errorf("%s %q worked", op, name)
			}
		}
		if err := h.ReadSnapshot(t.Context(), id, name, func(int64, io.Reader) error { return nil }); err == nil {
			t.Errorf("read %q", name)
		}
	}
	if _, err := h.Snapshots(t.Context(), nodeproto.SnapshotOp{ID: uuid.New(), Op: "make"}); err == nil {
		t.Error("a server that is not here")
	}
	// Nothing changes when a snapshot cannot be read.
	put(t, dir, map[string]string{"world/level.dat": "old"})
	l := snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "make"})
	put(t, h.snapshots(id), map[string]string{l.Items[0].Name + ".zip": "damaged"})
	put(t, dir, map[string]string{"world/level.dat": "now"})
	l = snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "restore", Name: l.Items[0].Name})
	if l.Failed == "" || get(t, dir, "world/level.dat") != "now" {
		t.Fatalf("a damaged snapshot: %+v", l)
	}
}

func TestSnapshotsByRule(t *testing.T) {
	h, id, dir := filesHost(t)
	put(t, dir, map[string]string{"world/level.dat": "1"})
	from := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	b, _ := json.Marshal(nodeproto.Server{ID: id, Snapshots: &nodeproto.SnapshotRule{EveryHours: 6, From: from, Keep: 2}})
	if err := os.WriteFile(h.spec(id), b, 0o600); err != nil {
		t.Fatal(err)
	}
	changed := func(at time.Time) {
		if err := os.Chtimes(filepath.Join(dir, "world/level.dat"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	look := func(at time.Time) []nodeproto.Snapshot {
		h.snapshotsDue(at)
		return snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "list"}).Items
	}
	hand := snapshotOf(t, h, nodeproto.SnapshotOp{ID: id, Op: "make"}).Items[0].Name
	changed(from)
	if got := look(from.Add(-time.Minute)); len(got) != 1 {
		t.Fatalf("too early: %+v", got)
	}
	if got := look(from.Add(time.Minute)); len(got) != 2 {
		t.Fatalf("not made: %+v", got)
	}
	if got := look(from.Add(5 * time.Hour)); len(got) != 2 {
		t.Fatalf("made twice: %+v", got)
	}
	if got := look(from.Add(7 * time.Hour)); len(got) != 2 {
		t.Fatalf("made although nothing changed: %+v", got)
	}
	for n := 2; n < 5; n++ {
		changed(from.Add(time.Duration(n)*6*time.Hour - time.Minute))
		look(from.Add(time.Duration(n)*6*time.Hour + time.Minute))
	}
	got := look(from.Add(25 * time.Hour))
	if len(got) != 3 || got[0].Name != hand { // made by hand today, in the years after these
		t.Fatalf("kept: %+v", got)
	}
	if !got[1].Auto || !got[1].At.After(from.Add(24*time.Hour)) {
		t.Fatalf("the newest was not kept: %+v", got)
	}
}
