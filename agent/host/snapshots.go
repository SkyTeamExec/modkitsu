package host

// Snapshots of a server: zip files on the same machine, in a folder that the server
// itself cannot reach, so a bad plugin cannot take the way back along with the world.

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	stamp     = "20060102-150405"
	spareDisk = 512 << 20 // left for the server to go on writing
)

var snapshotName = regexp.MustCompile(`^\d{8}-\d{6}-(auto|hand)$`)

// software is what the server program brings along. A snapshot leaves it out and a
// restore leaves it alone: it belongs to the version that is installed now.
var software = []string{"server.jar", "libraries", "versions", "cache", "bundler", ".fabric", ".quilt", "quilt-server-launch.jar"}

func isSoftware(name string) bool {
	return slices.Contains(software, name) || strings.HasPrefix(name, "forge-") && strings.HasSuffix(name, ".jar") ||
		strings.HasPrefix(name, "minecraft_server.") && strings.HasSuffix(name, ".jar")
}

func (h Host) snapshots(id uuid.UUID) string {
	base := h.Policy.SnapshotDir
	if base == "" {
		base = filepath.Join(h.Root, "snapshots")
	}
	return filepath.Join(base, id.String())
}

// job is a snapshot being made or put back.
type job struct {
	doing string
	stop  context.CancelFunc
	done  chan struct{}
}

var jobs = struct {
	sync.Mutex
	of     map[uuid.UUID]*job
	failed map[uuid.UUID]string    // why the last one did not work
	tried  map[uuid.UUID]time.Time // the turn of the rule that was last taken
}{of: map[uuid.UUID]*job{}, failed: map[uuid.UUID]string{}, tried: map[uuid.UUID]time.Time{}}

func doing(id uuid.UUID) string {
	jobs.Lock()
	defer jobs.Unlock()
	if j := jobs.of[id]; j != nil {
		return j.doing
	}
	return ""
}

// settled refuses what must not happen while the files are being exchanged.
func settled(id uuid.UUID) error {
	if doing(id) == "restore" {
		return errors.New("a snapshot is being put back; wait until that is done")
	}
	return nil
}

// settle waits until a restore is over: a change of settings must not be lost to it.
func settle(ctx context.Context, id uuid.UUID) error {
	jobs.Lock()
	j := jobs.of[id]
	jobs.Unlock()
	if j == nil || j.doing != "restore" {
		return nil
	}
	select {
	case <-j.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// begin does one job at a time for each server, after the caller was answered.
func begin(id uuid.UUID, what string, work func(ctx context.Context) error) error {
	jobs.Lock()
	defer jobs.Unlock()
	if jobs.of[id] != nil {
		return errors.New("a snapshot is being made or put back; wait until that is done")
	}
	ctx, stop := context.WithCancel(context.Background())
	j := &job{what, stop, make(chan struct{})}
	jobs.of[id] = j
	go func() {
		err := work(ctx)
		stop()
		jobs.Lock()
		defer jobs.Unlock()
		delete(jobs.of, id)
		delete(jobs.failed, id)
		if err != nil {
			slog.Warn("snapshot", "server", id, "doing", what, "error", err)
			jobs.failed[id] = err.Error()
		}
		close(j.done)
	}()
	return nil
}

// abandon ends the job of a server that is about to go.
func abandon(id uuid.UUID) {
	jobs.Lock()
	j := jobs.of[id]
	jobs.Unlock()
	if j != nil {
		j.stop()
		<-j.done
	}
}

// active says whether anything of the server runs.
func (h Host) active(ctx context.Context, id uuid.UUID) bool {
	out, _ := h.systemctl(ctx, "is-active", unit(id)+".service") // fails for a stopped one
	return slices.Contains([]string{"active", "activating", "deactivating", "reloading"}, strings.TrimSpace(out))
}

// Snapshots does one thing with the snapshots of a server.
func (h Host) Snapshots(ctx context.Context, op nodeproto.SnapshotOp) (any, error) {
	s, err := h.read(op.ID)
	if err != nil {
		return nil, errors.New("no such server on this node")
	}
	s.ID = op.ID
	switch op.Op {
	case "list":
		return h.listSnapshots(op.ID)
	case "make":
		return nil, begin(op.ID, "make", func(ctx context.Context) error {
			return h.makeSnapshot(ctx, s, time.Now(), false, op.WorldsOnly)
		})
	}
	of, err := h.snapshot(op.ID, op.Name)
	if err != nil {
		return nil, err
	}
	switch op.Op {
	case "restore":
		if h.active(ctx, op.ID) {
			return nil, errors.New("stop the server first")
		}
		return nil, begin(op.ID, "restore", func(ctx context.Context) error { return h.restore(ctx, s, of) })
	case "delete":
		if doing(op.ID) != "" {
			return nil, errors.New("a snapshot is being made or put back; wait until that is done")
		}
		return nil, h.removeSnapshot(op.ID, op.Name)
	}
	return nil, fmt.Errorf("unknown snapshot operation %q", op.Op)
}

func (h Host) removeSnapshot(id uuid.UUID, name string) error {
	at := filepath.Join(h.snapshots(id), name)
	return errors.Join(os.Remove(at+".zip"), os.Remove(at+".json"))
}

// snapshot finds one by its name, which is never a path.
func (h Host) snapshot(id uuid.UUID, name string) (s nodeproto.Snapshot, err error) {
	if !snapshotName.MatchString(name) {
		return s, errors.New("no such snapshot")
	}
	at := filepath.Join(h.snapshots(id), name)
	info, err := os.Lstat(at + ".zip")
	if err != nil {
		return s, errors.New("no such snapshot")
	}
	b, err := os.ReadFile(at + ".json")
	if err != nil {
		return s, errors.New("no such snapshot")
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	s.Name, s.Size = name, info.Size()
	return s, nil
}

func (h Host) listSnapshots(id uuid.UUID) (out nodeproto.SnapshotList, err error) {
	dir := h.snapshots(id)
	jobs.Lock()
	out.Failed = jobs.failed[id]
	jobs.Unlock()
	out.Items, out.Doing, out.Folder, out.Free = []nodeproto.Snapshot{}, doing(id), dir, freeOn(dir)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			if s, err := h.snapshot(id, name); err == nil {
				out.Items = append(out.Items, s)
			}
		}
	}
	slices.SortFunc(out.Items, func(a, b nodeproto.Snapshot) int { return b.At.Compare(a.At) })
	return out, nil
}

// freeOn is what is left on the disk that holds dir, or will once it is made.
func freeOn(dir string) int64 {
	for ; ; dir = filepath.Dir(dir) {
		if n, err := freeSpace(dir); err == nil {
			return n
		}
		if dir == filepath.Dir(dir) {
			return 0
		}
	}
}

func room(dir string, needed int64) error {
	if free := freeOn(dir); free < needed+spareDisk {
		return fmt.Errorf("not enough room: this may take %d MB and the disk has %d MB left", (needed+spareDisk)>>20, free>>20)
	}
	return nil
}

// parts are the names at the top of a server's folder that belong in a snapshot.
func parts(dir string, worldsOnly bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if isSoftware(e.Name()) || strings.HasPrefix(e.Name(), ".part-") {
			continue
		}
		if e.Type()&fs.ModeSymlink != 0 {
			// Nothing is read through a link. A world that would be missing has to be said.
			if _, err := os.Stat(filepath.Join(dir, e.Name(), "level.dat")); err == nil {
				return nil, fmt.Errorf("the world %s is a link to another folder, which snapshots do not follow", e.Name())
			}
			continue
		}
		if worldsOnly {
			// Every world has this file, whatever the world is called.
			if _, err := os.Lstat(filepath.Join(dir, e.Name(), "level.dat")); err != nil || !e.IsDir() {
				continue
			}
		}
		out = append(out, e.Name())
	}
	return out, nil
}

// stoppable ends a copy when ctx does.
type stoppable struct {
	ctx context.Context
	w   io.Writer
}

func (s stoppable) Write(b []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.w.Write(b)
}

func (h Host) makeSnapshot(ctx context.Context, s nodeproto.Server, at time.Time, auto, worldsOnly bool) (err error) {
	dir, to := h.dir(s.ID), h.snapshots(s.ID)
	names, err := parts(dir, worldsOnly)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errors.New("there is nothing to copy yet: start the server once, so that it makes its world")
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	var size int64
	for _, name := range names {
		size += folderSize(filepath.Join(dir, name))
	}
	if err := room(to, size); err != nil {
		return err
	}
	kind := "-hand"
	if auto {
		kind = "-auto"
	}
	name := at.UTC().Format(stamp) + kind
	if _, err := os.Lstat(filepath.Join(to, name+".zip")); err == nil {
		return errors.New("there is a snapshot of this second")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if h.active(ctx, s.ID) {
		defer h.hold(ctx, s.ID)()
	}
	part := filepath.Join(to, name+".part")
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(part) }() // gone already when all went well
	err = pack(root, stoppable{ctx, f}, names, "", math.MaxInt)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	about, err := json.Marshal(nodeproto.Snapshot{At: at.UTC(), Auto: auto, WorldsOnly: worldsOnly, Software: s.Software})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(to, name+".json"), about, 0o600); err != nil {
		return err
	}
	if err := os.Rename(part, filepath.Join(to, name+".zip")); err != nil {
		return err
	}
	if auto && s.Snapshots != nil {
		if err := h.keep(s.ID, max(s.Snapshots.Keep, 1)); err != nil {
			return err
		}
	}
	// The one here is made either way. How long the bucket keeps them is set there.
	if b := h.Policy.Bucket; b != nil {
		// Both files, so that what is downloaded from there is a snapshot again.
		for _, file := range []string{name + ".json", name + ".zip"} {
			if err := b.put(ctx, s.ID.String()+"/"+file, filepath.Join(to, file)); err != nil {
				return fmt.Errorf("the snapshot is made, but was not copied to your bucket: %w", err)
			}
		}
	}
	return nil
}

// keep removes the oldest that were made by the rule. Those made by hand stay.
func (h Host) keep(id uuid.UUID, n int) error {
	l, err := h.listSnapshots(id)
	if err != nil {
		return err
	}
	for _, s := range l.Items {
		if !s.Auto {
			continue
		}
		if n--; n < 0 {
			if err := h.removeSnapshot(id, s.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// hold makes a running server write its world down and then leave the files alone,
// until the returned function is called.
func (h Host) hold(ctx context.Context, id uuid.UUID) (release func()) {
	since := "@" + strconv.FormatInt(time.Now().Unix(), 10)
	_ = h.Send(id, "save-off")
	_ = h.Send(id, "save-all flush")
	args := []string{"--quiet", "--output=cat", "--since=" + since, "--grep=Saved the ", "--unit=" + unit(id) + ".service"}
	if h.User {
		args = append([]string{"--user"}, args...)
	}
	// ponytail: a server that never says so, as Folia, is copied after half a minute as it is.
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(500 * time.Millisecond) {
		if out, err := run(ctx, "journalctl", args...); err == nil && strings.Contains(out, "Saved the ") {
			break
		}
	}
	return func() { _ = h.Send(id, "save-on") }
}

// restore exchanges the files of a stopped server for those of a snapshot. Until
// everything is unpacked nothing is touched, and a failure puts back what was moved.
func (h Host) restore(ctx context.Context, s nodeproto.Server, of nodeproto.Snapshot) (err error) {
	dir := h.dir(s.ID)
	f, err := os.Open(filepath.Join(h.snapshots(s.ID), of.Name+".zip"))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	z, err := zip.NewReader(f, of.Size)
	if err != nil {
		return fmt.Errorf("this snapshot is damaged: %w", err)
	}
	var size uint64
	for _, e := range z.File {
		size += e.UncompressedSize64
	}
	if err := room(dir, int64(min(size, math.MaxInt64/2))); err != nil {
		return err
	}
	fresh, old := filepath.Join(h.Root, "servers", ".new-"+s.ID.String()), filepath.Join(h.Root, "servers", ".old-"+s.ID.String())
	if err := h.takeBack(s.ID); err != nil {
		return err
	}
	for _, d := range []string{fresh, old} {
		if err := errors.Join(os.RemoveAll(d), os.Mkdir(d, 0o700)); err != nil {
			return err
		}
	}
	defer func() { _ = os.RemoveAll(fresh) }()
	root, err := os.OpenRoot(fresh)
	if err != nil {
		return err
	}
	err = unzip(ctx, root, z, ".", math.MaxInt64-1)
	_ = root.Close()
	if err != nil {
		return err
	}
	coming, err := parts(fresh, false)
	if err != nil {
		return err
	}
	going := coming
	if !of.WorldsOnly {
		if going, err = parts(dir, false); err != nil {
			return err
		}
	}
	var moved [][2]string
	move := func(from, to string) error {
		if _, err := os.Lstat(from); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		moved = append(moved, [2]string{from, to})
		return nil
	}
	err = func() error {
		for _, name := range going {
			if err := move(filepath.Join(dir, name), filepath.Join(old, name)); err != nil {
				return err
			}
		}
		for _, name := range coming {
			if err := move(filepath.Join(fresh, name), filepath.Join(dir, name)); err != nil {
				return err
			}
		}
		return nil
	}()
	if err != nil {
		for _, m := range slices.Backward(moved) {
			err = errors.Join(err, os.Rename(m[1], m[0]))
		}
		return err // old stays if that failed too, for takeBack
	}
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	folders.Delete(s.ID)
	if root, err = os.OpenRoot(dir); err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	// The port may have changed since.
	return errors.Join(writeProperties(root, s), h.hand(ctx, s.ID))
}

// takeBack ends a restore that was cut off, such as by a power cut: what was moved
// away and not replaced goes back.
func (h Host) takeBack(id uuid.UUID) error {
	old := filepath.Join(h.Root, "servers", ".old-"+id.String())
	entries, err := os.ReadDir(old)
	if err != nil {
		return nil // the usual case: there is none
	}
	for _, e := range entries {
		at := filepath.Join(h.dir(id), e.Name())
		if _, err := os.Lstat(at); errors.Is(err, fs.ErrNotExist) {
			if err := os.Rename(filepath.Join(old, e.Name()), at); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(old)
}

// ReadSnapshot hands a snapshot to send.
func (h Host) ReadSnapshot(_ context.Context, id uuid.UUID, name string, send func(int64, io.Reader) error) error {
	s, err := h.snapshot(id, name)
	if err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(h.snapshots(id), name+".zip"))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return send(s.Size, io.LimitReader(f, s.Size))
}

// KeepSnapshots makes those that are due, until ctx ends. It needs no connection to
// ModKitsu.
func (h Host) KeepSnapshots(ctx context.Context) {
	// What an end in the middle left behind.
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(h.snapshots(uuid.Nil)), "*", "*.part"))
	for _, path := range left {
		_ = os.Remove(path)
	}
	for _, id := range h.known() {
		if err := h.takeBack(id); err != nil {
			slog.Error("a restore was cut off", "server", id, "error", err)
		}
	}
	for tick := time.NewTicker(time.Minute); ; {
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case now := <-tick.C:
			h.snapshotsDue(now)
		}
	}
}

// known are the servers on this node.
func (h Host) known() (out []uuid.UUID) {
	specs, _ := filepath.Glob(filepath.Join(h.Root, "specs", "*.json"))
	for _, path := range specs {
		if id, err := uuid.Parse(strings.TrimSuffix(filepath.Base(path), ".json")); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func (h Host) snapshotsDue(now time.Time) {
	for _, id := range h.known() {
		s, err := h.read(id)
		rule := s.Snapshots
		if err != nil || rule == nil || rule.EveryHours < 1 || now.Before(rule.From) {
			continue
		}
		s.ID = id
		every := time.Duration(rule.EveryHours) * time.Hour
		turn := rule.From.Add(now.Sub(rule.From) / every * every)
		jobs.Lock()
		again := !jobs.tried[id].Before(turn)
		jobs.Unlock()
		if again || !h.wanted(id, turn, rule.WorldsOnly) {
			continue
		}
		if begin(id, "make", func(ctx context.Context) error { return h.makeSnapshot(ctx, s, now, true, rule.WorldsOnly) }) == nil {
			jobs.Lock()
			jobs.tried[id] = turn
			jobs.Unlock()
		}
	}
}

// wanted says whether the rule has none since turn, and the server something new: else
// a server that stays off would lose its older snapshots to copies of the last one.
func (h Host) wanted(id uuid.UUID, turn time.Time, worldsOnly bool) bool {
	l, err := h.listSnapshots(id)
	if err != nil {
		return false
	}
	i := slices.IndexFunc(l.Items, func(s nodeproto.Snapshot) bool { return s.Auto })
	if i < 0 {
		return true
	}
	last := l.Items[i]
	if !last.At.Before(turn) {
		return false
	}
	if last.WorldsOnly != worldsOnly {
		return true
	}
	names, err := parts(h.dir(id), worldsOnly)
	if err != nil {
		return false
	}
	found := errors.New("newer")
	for _, name := range names {
		if filepath.WalkDir(filepath.Join(h.dir(id), name), func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if info, err := d.Info(); err == nil && !d.IsDir() && info.ModTime().After(last.At) {
				return found
			}
			return nil
		}) != nil {
			return true
		}
	}
	return false
}
