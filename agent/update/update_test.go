package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type bench struct {
	Updater
	key      ed25519.PrivateKey
	restarts []string // what the units were started with
}

func newBench(t *testing.T) *bench {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	b := &bench{key: private}
	b.Updater = Updater{Dir: filepath.Join(dir, "update"), Binary: filepath.Join(dir, "agent"), Version: "1.9", Arch: "amd64",
		Key: base64.StdEncoding.EncodeToString(public), Patience: time.Second,
		Run: func(context.Context, string) error { return nil },
		Restart: func(context.Context) error {
			b.restarts = append(b.restarts, b.now(t))
			return nil
		}}
	if err := os.WriteFile(b.Binary, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *bench) now(t *testing.T) string {
	t.Helper()
	got, err := os.ReadFile(b.Binary)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func (b *bench) release(t *testing.T, version, program string) Release {
	t.Helper()
	sum := sha256.Sum256([]byte(program))
	r, err := Sign(b.key, Manifest{Version: version, SHA256: map[string]string{File("amd64"): hex.EncodeToString(sum[:])}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOnlyASignedNewerReleaseIsInstalled(t *testing.T) {
	b, other := newBench(t), newBench(t)
	b.Run = func(context.Context, string) error { t.Fatal("an exchange began"); return nil }
	changed := b.release(t, "2", "new")
	changed.Manifest = []byte(strings.Replace(string(changed.Manifest), `"2"`, `"3"`, 1))
	for name, r := range map[string]Release{
		"signed by another key":   other.release(t, "2", "new"),
		"changed after signing":   changed,
		"not signed":              {Manifest: b.release(t, "2", "new").Manifest},
		"older":                   b.release(t, "1.8.9", "new"),
		"the same":                b.release(t, "1.9", "new"),
		"no version":              b.release(t, "latest", "new"),
		"signed for another file": b.release(t, "2", "something else"),
	} {
		if err := b.Install(t.Context(), r, strings.NewReader("new")); err == nil {
			t.Errorf("%s: installed", name)
		}
	}
	b.Key = "" // a build without a key
	if err := b.Install(t.Context(), b.release(t, "2", "new"), strings.NewReader("new")); err == nil {
		t.Error("installed without a key")
	}
	if b.now(t) != "old" {
		t.Fatal("the program was replaced")
	}
}

func TestExchange(t *testing.T) {
	b := newBench(t)
	if err := b.Install(t.Context(), b.release(t, "1.10", "new"), strings.NewReader("new")); err != nil {
		t.Fatal(err)
	}
	if b.now(t) != "old" {
		t.Fatal("the helper replaced the program itself")
	}
	if err := b.Install(t.Context(), b.release(t, "1.11", "newer"), strings.NewReader("newer")); err == nil {
		t.Fatal("two updates at once")
	}
	// The old agent, still there for a moment, does not speak for the new one.
	if err := b.Confirm("1.9"); err != nil {
		t.Fatal(err)
	}
	b.Restart = func(context.Context) error {
		after := b.Updater
		after.Version = "1.10"
		return after.Confirm("1.10")
	}
	if err := b.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if b.now(t) != "new" || b.read(filePending) != "" {
		t.Fatalf("%q runs, pending %q", b.now(t), b.read(filePending))
	}
	if err := b.Settle(t.Context()); err == nil {
		t.Fatal("exchanged twice")
	}
}

func TestAnAgentThatDoesNotConnectIsUndone(t *testing.T) {
	b := newBench(t)
	r := b.release(t, "2", "broken")
	if err := b.Install(t.Context(), r, strings.NewReader("broken")); err != nil {
		t.Fatal(err)
	}
	if err := b.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(b.restarts, " "); b.now(t) != "old" || got != "broken old" {
		t.Fatalf("%q runs after %q", b.now(t), got)
	}
	// Not again at once, but a later one may work.
	if err := b.Install(t.Context(), r, strings.NewReader("broken")); err == nil {
		t.Fatal("tried again at once")
	}
	if err := b.Install(t.Context(), b.release(t, "3", "good"), strings.NewReader("good")); err != nil {
		t.Fatal(err)
	}
	// If nothing can be started, nothing is changed.
	b = newBench(t)
	b.Run = func(context.Context, string) error { return errors.New("no systemd") }
	if err := b.Install(t.Context(), b.release(t, "2", "x"), strings.NewReader("x")); err == nil || b.read(filePending) != "" || b.now(t) != "old" {
		t.Fatalf("%v, pending %q", err, b.read(filePending))
	}
}

func TestOnlyFittingBuildsAreOffered(t *testing.T) {
	b, dir := newBench(t), t.TempDir()
	if got, err := Available(dir); got != nil || err != nil {
		t.Fatalf("%q, %v", got, err)
	}
	r := b.release(t, "2", "new")
	body := `{"manifest":"` + base64.StdEncoding.EncodeToString(r.Manifest) + `","signature":"` + base64.StdEncoding.EncodeToString(r.Signature) + `"}`
	put := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("release.json", body)
	put(File("amd64"), "something else")
	if got, err := Available(dir); got != nil || err == nil {
		t.Fatalf("%q, %v", got, err)
	}
	put(File("amd64"), "new")
	if got, err := Available(dir); string(got) != body || err != nil {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestAbleOnlyWithAKeyAndTheOwnersLeave(t *testing.T) {
	b := newBench(t)
	allowed, refused := httptest.NewServer(b.Handler()), httptest.NewServer(http.NotFoundHandler())
	defer allowed.Close()
	defer refused.Close()
	to := func(s *httptest.Server) Client {
		return Client{Helper: &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(must(url.Parse(s.URL)))}}}
	}
	was := PublicKey
	defer func() { PublicKey = was }()
	PublicKey = ""
	if to(allowed).Able(t.Context()) {
		t.Error("without a key")
	}
	PublicKey = b.Key
	if !to(allowed).Able(t.Context()) || to(refused).Able(t.Context()) {
		t.Error("the owner of the machine was not heard")
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
