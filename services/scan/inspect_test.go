package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type entry struct {
	name string
	data []byte
	mode fs.FileMode
}

func zipOf(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(e.data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// classFile builds a class with the given constants. Each ref is
// {"owner/Class", "method"}.
func classFile(strs []string, refs ...[2]string) []byte {
	var pool bytes.Buffer
	count := 1
	add := func(tag byte, v ...any) uint16 {
		pool.WriteByte(tag)
		for _, x := range v {
			_ = binary.Write(&pool, binary.BigEndian, x)
		}
		count++
		return uint16(count - 1)
	}
	utf := func(s string) uint16 { return add(1, uint16(len(s)), []byte(s)) }
	add(5, int64(1)) // a long takes two slots
	count++
	for _, s := range strs {
		add(8, utf(s))
	}
	for _, r := range refs {
		class := add(7, utf(r[0]))
		add(10, class, add(12, utf(r[1]), utf("()V")))
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, uint32(0xcafebabe))
	_ = binary.Write(&out, binary.BigEndian, uint16(0))
	_ = binary.Write(&out, binary.BigEndian, uint16(65))
	_ = binary.Write(&out, binary.BigEndian, uint16(count))
	out.Write(pool.Bytes())
	out.Write(make([]byte, 14)) // flags, this, super, no interfaces, fields, methods, attributes
	return out.Bytes()
}

// fakeClamd answers one INSTREAM per connection according to the content.
func fakeClamd(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				cmd := make([]byte, len("zINSTREAM\x00"))
				if _, err := io.ReadFull(c, cmd); err != nil || string(cmd) != "zINSTREAM\x00" {
					return
				}
				var all bytes.Buffer
				for {
					var n uint32
					if binary.Read(c, binary.BigEndian, &n) != nil {
						return
					}
					if n == 0 {
						break
					}
					if _, err := io.CopyN(&all, c, int64(n)); err != nil {
						return
					}
				}
				reply := "stream: OK\x00"
				switch {
				case bytes.Contains(all.Bytes(), []byte("VIRUS")):
					reply = "stream: Test.Virus FOUND\x00"
				case bytes.Contains(all.Bytes(), []byte("TOOBIG")):
					reply = "INSTREAM size limit exceeded. ERROR\x00"
				case bytes.Contains(all.Bytes(), []byte("BROKEN")):
					reply = "stream: Can't allocate memory ERROR\x00"
				}
				_, _ = c.Write([]byte(reply))
			}()
		}
	}()
	return ln.Addr().String()
}

func testScanner(t *testing.T) scanner {
	return scanner{clamd: fakeClamd(t), yara: "yara", rules: "rules/modkitsu.yar", maxBytes: 1 << 20,
		limits: limits{entries: 50, total: 4 << 20, ratio: 100, ratioFloor: 1 << 20, depth: 3, allEntries: 120, directory: 16 << 10}}
}

func run(t *testing.T, s scanner, name string, data []byte) (string, []finding, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return s.scan(context.Background(), p, name)
}

func rulesOf(f []finding) (out []string) {
	for _, x := range f {
		out = append(out, x.Rule)
	}
	return out
}

func TestScanVerdicts(t *testing.T) {
	s := testScanner(t)
	jar := func(e ...entry) []byte { return zipOf(t, e...) }
	ok := entry{name: "fabric.mod.json", data: []byte(`{}`)}
	deep := jar(ok)
	for range 4 {
		deep = jar(entry{name: "META-INF/jars/inner.jar", data: deep})
	}
	many := make([]entry, 51)
	for i := range many {
		many[i] = entry{name: strings.Repeat("a", i+1)}
	}
	named := func(n, length int) []byte {
		e := make([]entry, n)
		for i := range e {
			e[i] = entry{name: strconv.Itoa(i) + strings.Repeat("a", length)}
		}
		return jar(e...)
	}
	class := func(strs []string, refs ...[2]string) []byte {
		return jar(entry{name: "a/Main.class", data: classFile(strs, refs...)})
	}
	for _, c := range []struct {
		name, file string
		data       []byte
		verdict    string
		rule       string
	}{
		{"clean", "a.jar", jar(ok, entry{name: "a/Main.class", data: classFile([]string{"hello"}, [2]string{"java/io/PrintStream", "println"})}), verdictClean, ""},
		{"clean modpack", "p.mrpack", jar(entry{name: "modkitsu.modpack.json", data: []byte(`{}`)}), verdictClean, ""},
		{"not an archive", "a.jar", []byte("MZ\x90\x00 program"), verdictMalicious, "not_an_archive"},
		{"clamav", "a.jar", []byte("VIRUS"), verdictMalicious, "Test.Virus"},
		{"clamav limit", "a.jar", jar(entry{name: "a", data: []byte("x")}, entry{name: "TOOBIG"}), verdictMalicious, "too_large"},
		{"over size limit", "a.jar", make([]byte, 1<<20+1), verdictMalicious, "too_large"},
		{"truncated", "a.jar", jar(ok)[:40], verdictMalicious, "corrupt_archive"},
		{"traversal", "a.jar", jar(entry{name: "../../etc/passwd"}), verdictMalicious, "unsafe_path"},
		{"traversal inside", "a.jar", jar(entry{name: "a/../../x"}), verdictMalicious, "unsafe_path"},
		{"absolute", "a.jar", jar(entry{name: "/etc/passwd"}), verdictMalicious, "unsafe_path"},
		{"backslash", "a.jar", jar(entry{name: `..\x`}), verdictMalicious, "unsafe_path"},
		{"drive", "a.jar", jar(entry{name: `C:/x`}), verdictMalicious, "unsafe_path"},
		{"symlink", "a.jar", jar(entry{name: "l", data: []byte("/etc"), mode: fs.ModeSymlink | 0o777}), verdictMalicious, "symlink"},
		{"bomb ratio", "a.jar", jar(entry{name: "z", data: make([]byte, 2<<20)}), verdictMalicious, "zip_bomb"},
		{"bomb total", "a.jar", jar(entry{name: "z", data: make([]byte, 5<<20)}), verdictMalicious, "zip_bomb"},
		{"bomb nested", "a.jar", jar(entry{name: "i.jar", data: jar(entry{name: "z", data: make([]byte, 5<<20)})}), verdictMalicious, "zip_bomb"},
		{"entries", "a.jar", jar(many...), verdictMalicious, "too_many_entries"},
		{"entries of all archives", "a.jar", jar(entry{name: "a.jar", data: named(45, 1)}, entry{name: "b.jar", data: named(45, 1)}, entry{name: "c.jar", data: named(45, 1)}), verdictMalicious, "too_many_entries"},
		{"directory", "a.jar", named(40, 500), verdictMalicious, "directory_too_large"},
		{"directory of all archives", "a.jar", jar(entry{name: "a.jar", data: named(20, 500)}, entry{name: "b.jar", data: named(20, 500)}), verdictMalicious, "directory_too_large"},
		{"depth", "a.jar", deep, verdictMalicious, "nesting_too_deep"},
		{"modpack with jar", "p.mrpack", jar(entry{name: "overrides/mods/x.JAR", data: jar(ok)}), verdictMalicious, "embedded_jar"},
		{"manifest with jar", "p.zip", jar(entry{name: "modkitsu.modpack.json", data: []byte(`{}`)}, entry{name: "mods/x.bin", data: classFile(nil)}), verdictMalicious, "embedded_jar"},
		{"process", "a.jar", class(nil, [2]string{"java/lang/Runtime", "exec"}), verdictSuspicious, "process_execution"},
		{"process builder", "a.jar", class(nil, [2]string{"java/lang/ProcessBuilder", "start"}), verdictSuspicious, "process_execution"},
		{"remote code", "a.jar", class([]string{"http://x.test/a.jar"}, [2]string{"java/net/URLClassLoader", "<init>"}), verdictSuspicious, "remote_code"},
		{"session theft", "a.jar", class([]string{"launcher_accounts.json"}), verdictSuspicious, "credential_access"},
		{"token and network", "a.jar", class(nil, [2]string{"net/minecraft/client/session/Session", "getAccessToken"}, [2]string{"java/net/URL", "openConnection"}), verdictSuspicious, "credential_access"},
		{"webhook", "a.jar", class([]string{"https://discord.com/api/webhooks/1/x"}), verdictSuspicious, "webhook"},
		{"malformed class", "a.jar", jar(entry{name: "a/B.class", data: classFile([]string{"x"})[:20]}), verdictSuspicious, "malformed_class"},
		{"class in nested jar", "a.jar", jar(entry{name: "i.jar", data: class(nil, [2]string{"java/lang/Runtime", "exec"})}), verdictSuspicious, "process_execution"},
		{"prefixed nested jar", "a.jar", jar(entry{name: "i.jar", data: append([]byte("x"), class(nil, [2]string{"java/lang/Runtime", "exec"})...)}), verdictSuspicious, "process_execution"},
		{"prefixed jar by another name", "a.jar", jar(entry{name: "i.bin", data: append([]byte("x"), class(nil, [2]string{"java/lang/Runtime", "exec"})...)}), verdictSuspicious, "process_execution"},
		{"broken nested jar", "a.jar", jar(entry{name: "i.jar", data: []byte("not a jar")}), verdictSuspicious, "unreadable_nested_archive"},
		{"modrinth pack as zip", "p.zip", jar(entry{name: "modrinth.index.json", data: []byte(`{}`)}, entry{name: "overrides/mods/x.jar", data: jar(ok)}), verdictMalicious, "embedded_jar"},
		{"yara", "a.jar", jar(entry{name: "i.jar", data: jar(entry{name: "x", data: []byte("MODKITSU-YARA-TEST-MALWARE")})}), verdictMalicious, "ModKitsu_Test_Signature"},
	} {
		t.Run(c.name, func(t *testing.T) {
			verdict, findings, err := run(t, s, c.file, c.data)
			if err != nil {
				t.Fatal(err)
			}
			if verdict != c.verdict || (c.rule != "" && !slices.Contains(rulesOf(findings), c.rule)) {
				t.Errorf("verdict = %s %+v, want %s with %q", verdict, findings, c.verdict, c.rule)
			}
		})
	}
}

// Many ordinary classes with very short names are a sign of obfuscation.
func TestObfuscation(t *testing.T) {
	s := testScanner(t)
	s.limits.entries = 1000
	var e []entry
	for a := 'a'; a <= 'z'; a++ {
		for _, b := range "abc" {
			e = append(e, entry{name: string(a) + "/" + string(b) + ".class", data: classFile(nil)})
		}
	}
	verdict, f, err := run(t, s, "a.jar", zipOf(t, e...))
	if err != nil || verdict != verdictSuspicious || !slices.Contains(rulesOf(f), "obfuscation") {
		t.Fatalf("%s %+v %v", verdict, f, err)
	}
}

// Without an answer from every engine there is no verdict.
func TestScannerFailureGivesNoVerdict(t *testing.T) {
	good := zipOf(t, entry{name: "a", data: []byte("x")})
	down := testScanner(t)
	down.clamd = "127.0.0.1:1"
	noYara := testScanner(t)
	noYara.yara = "/nonexistent"
	badRules := testScanner(t)
	badRules.rules = "/nonexistent"
	for name, c := range map[string]struct {
		s    scanner
		data []byte
	}{"clamd down": {down, good}, "clamd error": {testScanner(t), []byte("BROKEN")},
		"yara missing": {noYara, good}, "rules missing": {badRules, good}} {
		if verdict, f, err := run(t, c.s, "a.jar", c.data); err == nil {
			t.Errorf("%s: verdict %s %+v", name, verdict, f)
		}
	}
}

// A disk that fails while a nested archive is opened says nothing about the file.
func TestLocalFaultGivesNoVerdict(t *testing.T) {
	real := openZip
	t.Cleanup(func() { openZip = real })
	opened := 0
	openZip = func(p string) (*zip.ReadCloser, error) {
		if opened++; opened > 1 {
			return nil, &fs.PathError{Op: "read", Path: p, Err: errors.New("input/output error")}
		}
		return real(p)
	}
	inner := zipOf(t, entry{name: "x", data: []byte("x")})
	if verdict, f, err := run(t, testScanner(t), "a.jar", zipOf(t, entry{name: "in.jar", data: inner})); err == nil {
		t.Fatalf("verdict %s %+v", verdict, f)
	}
}

// Findings are stored in PostgreSQL, which rejects NUL and invalid UTF-8.
func TestHostileNamesAreCleaned(t *testing.T) {
	_, f, err := run(t, testScanner(t), "a.jar", zipOf(t, entry{name: "../\x00\xff" + strings.Repeat("a", 1000)}))
	if err != nil || len(f) == 0 {
		t.Fatal(f, err)
	}
	for _, x := range f {
		if strings.ContainsRune(x.Detail, 0) || len(x.Detail) > maxDetail || !strings.HasPrefix(x.Detail, "../") {
			t.Errorf("detail %q", x.Detail)
		}
	}
}

func FuzzAnalyzeClass(f *testing.F) {
	f.Add(classFile([]string{"a"}, [2]string{"java/lang/Runtime", "exec"}))
	f.Add([]byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 65, 0xff, 0xff, 1, 0xff, 0xff})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = analyzeClass(b) })
}
