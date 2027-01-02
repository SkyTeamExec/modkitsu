// Command versions gives every service a version of its own, and raises it when
// something that goes into its build changed.
//
//	go run ./tools/versions                 raises the patch of what changed, writes versions.json
//	go run ./tools/versions -minor fleet    raises the minor instead
//	go run ./tools/versions check           fails if versions.json is not of this source
//	go run ./tools/versions files fleet     lists what goes into a build
//
// Where the key of agent releases is (MODKITSU_AGENT_KEY, or ~/.modkitsu/agent.key), the agent
// is signed right away.
//
// A version that is in the registry already is not built again (.github/workflows/ci.yml).
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	file = "versions.json"
	// The agent and its relay link carry their versions in the program; this file is written from versions.json.
	stamp = "agent/update/version.go"
)

type entry struct {
	Version string `json:"version"`
	Source  string `json:"source"` // a hash of what went into it
}

func main() {
	minor := flag.String("minor", "", "components whose minor is raised, separated by commas")
	flag.Parse()
	if err := run(flag.Args(), *minor); err != nil {
		fmt.Fprintln(os.Stderr, "versions:", err)
		os.Exit(1)
	}
}

func run(args []string, minor string) error {
	names, err := components()
	if err != nil {
		return err
	}
	if len(args) == 2 && args[0] == "files" {
		files, modules, err := inputs(args[1])
		fmt.Println(strings.Join(append(files, modules...), "\n"))
		return err
	}
	now, err := hashes(names)
	if err != nil {
		return err
	}
	was := map[string]entry{}
	b, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &was); err != nil {
			return err
		}
	}
	raise := map[string]bool{}
	for name := range strings.SplitSeq(minor, ",") {
		raise[name] = true
	}
	out := bump(was, now, raise)
	if len(args) == 1 && args[0] == "check" {
		var stale []string
		for _, name := range names {
			if out[name] != was[name] {
				stale = append(stale, name)
			}
		}
		if len(stale) > 0 {
			return fmt.Errorf("changed without a new version: %s. Run: go run ./tools/versions", strings.Join(stale, " "))
		}
		got, err := os.ReadFile(stamp)
		if err != nil || !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), stamped(out)) {
			return fmt.Errorf("%s does not match %s. Run: go run ./tools/versions", stamp, file)
		}
		return nil
	}
	if len(args) != 0 {
		return fmt.Errorf("unknown command %q", args[0])
	}
	if err := write(out); err != nil {
		return err
	}
	// After the version is stamped, as it is part of the program. The image of fleet carries
	// the signature, so its hash is taken again.
	if signed, err := sign(); err != nil {
		return err
	} else if signed {
		if now, err = hashes(names); err != nil {
			return err
		}
		out = bump(was, now, raise)
		if err := write(out); err != nil {
			return err
		}
	}
	for _, name := range names {
		if out[name] != was[name] {
			fmt.Printf("%s %s -> v%s\n", name, was[name].Version, out[name].Version)
		}
	}
	return nil
}

func hashes(names []string) (map[string]string, error) {
	now := map[string]string{}
	for _, name := range names {
		h, err := hash(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		now[name] = h
	}
	return now, nil
}

func write(out map[string]entry) error {
	b, err := json.MarshalIndent(out, "", "\t")
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, append(b, '\n'), 0o644); err != nil { //nolint:gosec // public
		return err
	}
	return os.WriteFile(stamp, stamped(out), 0o644) //nolint:gosec // source
}

// sign signs the agent if what is signed is not what is here, and this computer has the key.
func sign() (bool, error) {
	key := os.Getenv("MODKITSU_AGENT_KEY")
	if key == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false, err
		}
		key = filepath.Join(home, ".modkitsu", "agent.key")
	}
	if _, err := os.Stat(key); errors.Is(err, os.ErrNotExist) {
		return false, nil // whoever has it signs; CI says so
	}
	if exec.Command("go", "run", "./agent/release", "check").Run() == nil {
		return false, nil
	}
	out, err := command(nil, "go", "run", "./agent/release", "sign", key)
	if err != nil {
		return false, fmt.Errorf("sign the agent: %w", err)
	}
	fmt.Printf("agent signed: %s", out)
	return true, nil
}

// bump gives what changed the next version.
func bump(was map[string]entry, now map[string]string, minor map[string]bool) map[string]entry {
	out := map[string]entry{}
	for name, source := range now {
		e := was[name]
		switch {
		case e.Version == "":
			e.Version = "0.1.0"
		case e.Source == source:
		default:
			var part [3]int
			for i, p := range strings.SplitN(e.Version, ".", 3) {
				part[i], _ = strconv.Atoi(p)
			}
			if minor[name] {
				part[1], part[2] = part[1]+1, 0
			} else {
				part[2]++
			}
			e.Version = fmt.Sprintf("%d.%d.%d", part[0], part[1], part[2])
		}
		out[name] = entry{e.Version, source}
	}
	return out
}

func stamped(out map[string]entry) []byte {
	return fmt.Appendf(nil, `// Code generated by go run ./tools/versions. DO NOT EDIT.

package update

// Version of the agent; see docs/runbooks/agent-release.md. Variables, for the tests to set.
var Version = %q

// LinkVersion is that of the part that carries players from the relays. It restarts only for a new one.
var LinkVersion = %q
`, out["agent"].Version, out["link"].Version)
}

// components are the services, the relay, the web frontend, the agent and its relay link.
func components() ([]string, error) {
	dirs, err := os.ReadDir("services")
	if err != nil {
		return nil, err
	}
	out := []string{"agent", "link", "relay", "web"}
	for _, d := range dirs {
		if _, err := os.Stat("services/" + d.Name() + "/main.go"); err == nil {
			out = append(out, d.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

// inputs are the files of the repository and the modules that go into a build.
func inputs(name string) (files, modules []string, err error) {
	var packages, trees []string
	switch name {
	case "web":
		trees = []string{"web", ":!web/e2e", ":!web/**/*.test.ts"}
	case "agent":
		packages, files = []string{"./agent"}, []string{"Dockerfile"}
	case "link":
		packages = []string{"./agent/players"}
	case "relay":
		packages, files = []string{"./relay"}, []string{"Dockerfile"}
	case "fleet": // its image hands out the agent too
		packages, trees, files = []string{"./services/fleet", "./agent"}, []string{"services/fleet"}, []string{"Dockerfile", "agent/release.json"}
	default:
		packages, trees, files = []string{"./services/" + name}, []string{"services/" + name}, []string{"Dockerfile"}
		if _, err := os.Stat("services/" + name + "/Dockerfile"); err == nil {
			files = nil // its own is in the tree
		}
	}
	if len(trees) > 0 {
		out, err := command(nil, "git", append([]string{"ls-files", "--cached", "--others", "--exclude-standard", "--"}, trees...)...)
		if err != nil {
			return nil, nil, err
		}
		for f := range strings.Lines(string(out)) {
			if f = strings.TrimSpace(f); !strings.HasSuffix(f, "_test.go") {
				files = append(files, f)
			}
		}
	}
	if len(packages) > 0 {
		// As they are built, wherever this runs.
		out, err := command([]string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS="}, "go",
			append([]string{"list", "-deps", "-json=ImportPath,Dir,Standard,Module,GoFiles,EmbedFiles"}, packages...)...)
		if err != nil {
			return nil, nil, err
		}
		root, err := os.Getwd()
		if err != nil {
			return nil, nil, err
		}
		for d := json.NewDecoder(bytes.NewReader(out)); ; {
			var p struct {
				Dir        string
				Standard   bool
				Module     *struct{ Path, Version string }
				GoFiles    []string
				EmbedFiles []string
			}
			if err := d.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, nil, err
			}
			switch {
			case p.Standard:
			case p.Module != nil && p.Module.Version != "":
				modules = append(modules, p.Module.Path+"@"+p.Module.Version)
			default:
				rel := strings.TrimPrefix(strings.ReplaceAll(p.Dir[len(root):], `\`, "/"), "/")
				for _, f := range slices.Concat(p.GoFiles, p.EmbedFiles) {
					files = append(files, rel+"/"+f)
				}
			}
		}
	}
	slices.Sort(files)
	slices.Sort(modules)
	files = slices.DeleteFunc(slices.Compact(files), func(f string) bool { return f == stamp })
	return files, slices.Compact(modules), nil
}

func hash(name string) (string, error) {
	files, modules, err := inputs(name)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	for _, f := range files {
		b, err := os.ReadFile(f)
		if errors.Is(err, os.ErrNotExist) {
			continue // deleted, not yet in git
		}
		if err != nil {
			return "", err
		}
		b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
		_, _ = fmt.Fprintf(sum, "%s %d\n%s", f, len(b), b) // a hash takes everything
	}
	for _, m := range modules {
		_, _ = fmt.Fprintln(sum, m)
	}
	return hex.EncodeToString(sum.Sum(nil))[:16], nil
}

func command(env []string, name string, args ...string) ([]byte, error) {
	c := exec.Command(name, args...) //nolint:gosec // our own words
	c.Env = append(os.Environ(), env...)
	c.Stderr = os.Stderr
	return c.Output()
}
