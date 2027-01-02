// Command release signs a version of the agent, on a machine that serves nothing:
//
//	go run ./agent/release keygen <key file>   once; the file never leaves that machine
//	go run ./agent/release sign <key file>     writes agent/release.json, to be committed
//	go run ./agent/release check               tells whether agent/release.json is of this source
//
// See docs/runbooks/agent-release.md.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/UnknowUser0/modkitsu/agent/update"
)

// toolchain is the Go that builds the agent, here and in the Dockerfile: another one makes other bytes,
// and those are not the ones that were signed.
const toolchain = "go1.27.5"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "check" {
		return check()
	}
	if len(args) != 2 {
		return errors.New("usage: release keygen <key file> | sign <key file> | check")
	}
	switch args[0] {
	case "keygen":
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		// Never over one that is there: nodes could not be updated any more.
		f, err := os.OpenFile(args[1], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(base64.StdEncoding.EncodeToString(private.Seed()) + "\n")
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		fmt.Printf("Keep a copy of %s somewhere safe. In agent/update/update.go:\n\nvar PublicKey = %q\n",
			args[1], base64.StdEncoding.EncodeToString(public))
		return nil
	case "sign":
		b, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(seed) != ed25519.SeedSize {
			return fmt.Errorf("%s holds no key", args[1])
		}
		return sign(ed25519.NewKeyFromSeed(seed))
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func check() error {
	b, err := os.ReadFile("agent/release.json")
	if err != nil {
		return err
	}
	var r update.Release
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	signed, err := r.Open(update.PublicKey)
	if err != nil {
		return err
	}
	built, err := build()
	if err != nil {
		return err
	}
	if signed.Version != built.Version || !maps.Equal(signed.SHA256, built.SHA256) {
		return fmt.Errorf("the agent changed since version %s was signed: run go run ./tools/versions and sign it, or nodes get no update", signed.Version)
	}
	return nil
}

func build() (m update.Manifest, err error) {
	dir, err := os.MkdirTemp("", "modkitsu-agent")
	if err != nil {
		return m, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	m = update.Manifest{Version: update.Version, SHA256: map[string]string{}}
	for _, arch := range []string{"amd64", "arm64"} {
		// As in the Dockerfile, word for word: the same source and Go make the same bytes.
		c := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", filepath.Join(dir, update.File(arch)), "./agent") //nolint:gosec // our own words
		c.Env = append(os.Environ(), "GOTOOLCHAIN="+toolchain, "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch, "GOFLAGS=", "GOAMD64=v1", "GOARM64=v8.0")
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return m, err
		}
		if m.SHA256[update.File(arch)], err = update.Sum(filepath.Join(dir, update.File(arch))); err != nil {
			return m, err
		}
	}
	return m, nil
}

func sign(key ed25519.PrivateKey) error {
	m, err := build()
	if err != nil {
		return err
	}
	r, err := update.Sign(key, m)
	if err != nil {
		return err
	}
	if _, err := r.Open(update.PublicKey); err != nil {
		return fmt.Errorf("PublicKey in agent/update/update.go does not belong to this key: %w", err)
	}
	b, err := json.MarshalIndent(r, "", "\t")
	if err != nil {
		return err
	}
	fmt.Printf("version %s\n", m.Version)
	return os.WriteFile("agent/release.json", append(b, '\n'), 0o644) //nolint:gosec // public
}
