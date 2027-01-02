// Package update replaces the agent by a newer one. ModKitsu only hands out what
// somebody signed on a machine of their own (agent/release): whoever takes over
// ModKitsu cannot make nodes run a program of theirs.
//
// The helper, which is root, checks the signature and keeps a copy of itself. That copy
// then does the exchange as a unit of its own, and undoes it if the new agent does not
// connect. The Minecraft servers are units too and do not notice.
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// PublicKey is what releases are checked with, in base64. Without one the agent never
// updates itself. Its private half must not be on a server.
var PublicKey = "HpQxiHQ+B+9ABrBtWAb1jibmRz+cqIexERfgClyUeYg="

const (
	purpose  = "modkitsu agent release 1\n" // the key signs nothing else by accident
	largest  = 200 << 20
	patience = 2 * time.Minute // for a new agent to connect
	pause    = 24 * time.Hour  // before one that failed is tried again
	unit     = "modkitsu-agent-update"
)

// Release is what ModKitsu serves at /agent/release.json.
type Release struct {
	Manifest  []byte `json:"manifest"` // the exact bytes that were signed
	Signature []byte `json:"signature"`
}

// Manifest says what belongs to a release.
type Manifest struct {
	Version string            `json:"version"`
	SHA256  map[string]string `json:"sha256"` // by file name
}

// File is the name of the build for a processor.
func File(arch string) string { return "modkitsu-agent-linux-" + arch }

// Sign makes a release.
func Sign(key ed25519.PrivateKey, m Manifest) (Release, error) {
	b, err := json.Marshal(m)
	return Release{Manifest: b, Signature: ed25519.Sign(key, append([]byte(purpose), b...))}, err
}

// Open checks the signature and returns what was signed.
func (r Release) Open(key string) (m Manifest, err error) {
	public, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return m, errors.New("this agent has no key to check releases with")
	}
	if !ed25519.Verify(public, append([]byte(purpose), r.Manifest...), r.Signature) {
		return m, errors.New("the release is not signed by the key this agent knows")
	}
	return m, json.Unmarshal(r.Manifest, &m)
}

// Newer compares versions such as 2 and 1.4.1.
func Newer(a, b string) bool {
	x, errX := numbers(a)
	y, errY := numbers(b)
	return errX == nil && errY == nil && slices.Compare(x, y) > 0
}

func numbers(v string) (out []int, err error) {
	for part := range strings.SplitSeq(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%q is no version", v)
		}
		out = append(out, n)
	}
	return out, nil
}

// Updater is the half with root.
type Updater struct {
	Dir     string // only root may write here
	Binary  string // what the units run
	Key     string
	Version string // the one that runs
	Arch    string
	// Run starts the copy at path outside of the helper, to do Settle.
	Run func(ctx context.Context, path string) error
	// Restart starts the units again, with whatever Binary is then.
	Restart  func(ctx context.Context) error
	Patience time.Duration
}

// System is the Updater of an installed agent.
func System(dir string) Updater {
	command := func(ctx context.Context, name string, args ...string) error {
		out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w: %s", name, err, bytes.TrimSpace(out))
		}
		return nil
	}
	return Updater{Dir: dir, Binary: "/usr/local/bin/modkitsu-agent", Key: PublicKey, Version: Version, Arch: runtime.GOARCH, Patience: patience,
		Run: func(ctx context.Context, path string) error {
			return command(ctx, "systemd-run", "--collect", "--unit="+unit, "--description=ModKitsu: exchanging the agent", path, "settle")
		},
		Restart: func(ctx context.Context) error {
			// After a program that kept crashing, systemd starts neither until it is told to forget that.
			_ = command(ctx, "systemctl", "reset-failed", "modkitsu-helper.service", "modkitsu-agent.service")
			return command(ctx, "systemctl", "restart", "modkitsu-helper.service", "modkitsu-agent.service")
		}}
}

func (u Updater) path(name string) string { return filepath.Join(u.Dir, name) }

// Files in Dir: new and old are programs, the others hold a version.
const (
	fileNew       = "new"
	fileOld       = "old"
	filePending   = "pending"
	fileConfirmed = "confirmed"
	fileFailed    = "failed"
)

func (u Updater) read(name string) string {
	b, _ := os.ReadFile(u.path(name))
	return string(b)
}

// Wanted tells whether a release is one to install now.
func (u Updater) Wanted(r Release) (Manifest, error) {
	m, err := r.Open(u.Key)
	if err != nil {
		return m, err
	}
	if !Newer(m.Version, u.Version) {
		return m, fmt.Errorf("version %s is not newer than %s", m.Version, u.Version)
	}
	if i, err := os.Stat(u.path(fileFailed)); err == nil && u.read(fileFailed) == m.Version && time.Since(i.ModTime()) < pause {
		return m, fmt.Errorf("version %s did not work here; it is tried again a day later", m.Version)
	}
	return m, nil
}

// Install checks a release and the program that came with it, and has them exchanged.
func (u Updater) Install(ctx context.Context, r Release, program io.Reader) error {
	m, err := u.Wanted(r)
	if err != nil {
		return err
	}
	if u.read(filePending) != "" {
		return errors.New("an update is under way")
	}
	if err := os.MkdirAll(u.Dir, 0o700); err != nil {
		return err
	}
	sum := sha256.New()
	if err := write(u.path(fileNew), io.TeeReader(io.LimitReader(program, largest), sum)); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != m.SHA256[File(u.Arch)] {
		_ = os.Remove(u.path(fileNew))
		return errors.New("the program is not the one that was signed")
	}
	if err := u.copy(u.Binary, u.path(fileOld)); err != nil {
		return err
	}
	_ = os.Remove(u.path(fileConfirmed))
	if err := write(u.path(filePending), strings.NewReader(m.Version)); err != nil {
		return err
	}
	if err := u.Run(ctx, u.path(fileOld)); err != nil {
		_ = os.Remove(u.path(filePending))
		return err
	}
	return nil
}

// Resume goes on with an exchange that a power cut interrupted.
func (u Updater) Resume(ctx context.Context) {
	if u.read(filePending) == "" {
		return
	}
	// Refused while it is still running, which is the usual case.
	if err := u.Run(ctx, u.path(fileOld)); err != nil {
		slog.InfoContext(ctx, "exchanging the agent", "status", err)
	}
}

// Confirm is told by the agent that version reached ModKitsu.
func (u Updater) Confirm(version string) error {
	if u.read(filePending) != version || version != u.Version {
		return nil
	}
	return write(u.path(fileConfirmed), strings.NewReader(version))
}

// Settle runs as the copy of the old agent: it puts the new one in place, and puts
// itself back if that one does not connect.
func (u Updater) Settle(ctx context.Context) error {
	version := u.read(filePending)
	if version == "" {
		return errors.New("there is nothing to exchange")
	}
	why := u.exchange(ctx, version)
	if why == nil {
		_ = os.Remove(u.path(fileFailed))
		slog.InfoContext(ctx, "the agent is updated", "version", version)
		return os.Remove(u.path(filePending))
	}
	slog.ErrorContext(ctx, "the new agent did not work; going back", "version", version, "error", why)
	if err := u.copy(u.path(fileOld), u.Binary); err != nil {
		return err
	}
	if err := write(u.path(fileFailed), strings.NewReader(version)); err != nil {
		return err
	}
	if err := os.Remove(u.path(filePending)); err != nil {
		return err
	}
	return u.Restart(ctx)
}

func (u Updater) exchange(ctx context.Context, version string) error {
	if err := u.copy(u.path(fileNew), u.Binary); err != nil {
		return err
	}
	if err := u.Restart(ctx); err != nil {
		return err
	}
	for end := time.Now().Add(u.Patience); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if u.read(fileConfirmed) == version {
			return nil
		}
	}
	return errors.New("it did not reach ModKitsu")
}

func (u Updater) copy(from, to string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return write(to, f)
}

// write replaces a file whole; the program that runs from it goes on with the old one.
func write(path string, content io.Reader) error {
	f, err := os.OpenFile(path+".part", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755) //nolint:gosec // programs are run by others
	if err != nil {
		return err
	}
	_, err = io.Copy(f, content)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		_ = os.Remove(path + ".part")
		return err
	}
	return os.Rename(path+".part", path)
}

// Handler is the updater as the helper offers it to the agent.
func (u Updater) Handler() http.Handler {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		}
	}
	mux.HandleFunc("PUT /update", func(w http.ResponseWriter, r *http.Request) {
		var release Release
		if err := json.Unmarshal([]byte(r.Header.Get("Release")), &release); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		answer(w, u.Install(context.WithoutCancel(r.Context()), release, r.Body))
	})
	mux.HandleFunc("POST /update/wanted", func(w http.ResponseWriter, r *http.Request) {
		var release Release
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&release); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, err := u.Wanted(release)
		answer(w, err)
	})
	mux.HandleFunc("POST /update/confirm", func(w http.ResponseWriter, r *http.Request) {
		answer(w, u.Confirm(r.URL.Query().Get("version")))
	})
	return mux
}

// Client is the half without root: it asks ModKitsu and carries the program over.
type Client struct {
	URL    string       // of ModKitsu
	Web    *http.Client // to ModKitsu
	Helper *http.Client // to the helper
}

func (c Client) do(ctx context.Context, by *http.Client, method, url string, header http.Header, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header = header
	res, err := by.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		return nil, answered{res.StatusCode, strings.TrimSpace(string(b))}
	}
	return res, nil
}

type answered struct {
	status int
	words  string
}

func (a answered) Error() string { return fmt.Sprintf("%d: %s", a.status, a.words) }

// Confirm tells the helper that this version reached ModKitsu.
func (c Client) Confirm(ctx context.Context) error {
	res, err := c.do(ctx, c.Helper, http.MethodPost, "http://helper/update/confirm?version="+Version, nil, nil)
	if a, ok := errors.AsType[answered](err); ok && a.status == http.StatusNotFound {
		return nil // the owner of this machine does not want updates
	}
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Able tells whether this agent replaces itself: it has a key, and the owner of the machine lets it.
func (c Client) Able(ctx context.Context) bool {
	if PublicKey == "" {
		return false
	}
	res, err := c.do(ctx, c.Helper, http.MethodPost, "http://helper/update/wanted", nil, strings.NewReader("{}"))
	if err == nil {
		_ = res.Body.Close()
	}
	a, ok := errors.AsType[answered](err)
	return ok && a.status == http.StatusUnprocessableEntity // without the updater there is no such path
}

// ErrNothing means that ModKitsu has no newer agent.
var ErrNothing = errors.New("there is no newer signed agent")

// Start checks that there is a newer signed agent that this machine takes, and installs
// it in the background: the installation restarts the agent, which could then not answer.
func (c Client) Start(ctx context.Context) error {
	look, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, b, err := c.offer(look)
	if err != nil {
		return err
	}
	if !busy.CompareAndSwap(false, true) {
		return nil // already on its way
	}
	go func() {
		defer busy.Store(false)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
		defer cancel()
		if err := c.install(ctx, r, b); err != nil {
			slog.WarnContext(ctx, "the agent was not updated", "error", err)
		}
	}()
	return nil
}

var busy atomic.Bool

// offer is the release of ModKitsu, if it is signed, newer and wanted here.
func (c Client) offer(ctx context.Context) (m Manifest, b []byte, err error) {
	res, err := c.do(ctx, c.Web, http.MethodGet, c.URL+"/agent/release.json", nil, nil)
	if a, ok := errors.AsType[answered](err); ok && a.status == http.StatusNotFound {
		return m, nil, ErrNothing
	}
	if err != nil {
		return m, nil, err
	}
	b, err = io.ReadAll(io.LimitReader(res.Body, 1<<20))
	_ = res.Body.Close()
	if err != nil {
		return m, nil, err
	}
	var r Release
	if err := json.Unmarshal(b, &r); err != nil {
		return m, nil, err
	}
	if m, err = r.Open(PublicKey); err != nil {
		return m, nil, err
	}
	if !Newer(m.Version, Version) {
		return m, nil, ErrNothing
	}
	wanted, err := c.do(ctx, c.Helper, http.MethodPost, "http://helper/update/wanted", nil, bytes.NewReader(b))
	if err != nil {
		return m, nil, err
	}
	return m, b, wanted.Body.Close()
}

// install carries the program over to the helper.
func (c Client) install(ctx context.Context, m Manifest, release []byte) error {
	program, err := c.do(ctx, c.Web, http.MethodGet, c.URL+"/agent/"+File(runtime.GOARCH), nil, nil)
	if err != nil {
		return err
	}
	defer func() { _ = program.Body.Close() }()
	var flat bytes.Buffer
	if err := json.Compact(&flat, release); err != nil {
		return err
	}
	slog.InfoContext(ctx, "updating the agent", "from", Version, "to", m.Version)
	done, err := c.do(ctx, c.Helper, http.MethodPut, "http://helper/update", http.Header{"Release": {flat.String()}}, program.Body)
	if err != nil {
		return err
	}
	return done.Body.Close()
}

// Available reads the release in dir, and checks that the builds beside it are the ones
// it names: a release that does not fit would only make every node refuse it.
func Available(dir string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(dir, "release.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r Release
	var m Manifest
	if err := errors.Join(json.Unmarshal(b, &r), json.Unmarshal(r.Manifest, &m)); err != nil {
		return nil, err
	}
	for name, want := range m.SHA256 {
		got, err := Sum(filepath.Join(dir, filepath.Base(name)))
		if err != nil {
			return nil, err
		}
		if got != want {
			return nil, fmt.Errorf("%s is not the build that was signed as version %s", name, m.Version)
		}
	}
	return b, nil
}

// Sum is the SHA-256 of a file, in hex.
func Sum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	_, err = io.Copy(sum, f)
	return hex.EncodeToString(sum.Sum(nil)), err
}
