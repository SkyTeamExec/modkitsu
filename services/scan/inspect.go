// The inspection of one uploaded file. Everything in it is hostile: entry names
// are only ever reported, never used as paths, every read is bounded, and
// nothing is executed.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	verdictClean      = "clean"
	verdictSuspicious = "suspicious"
	verdictMalicious  = "malicious"

	maxDetail   = 300
	maxFindings = 100
	maxPerRule  = 5
	maxClass    = 8 << 20
	// Obfuscation: this many classes, most with names of one or two characters.
	obfuscationClasses = 50
)

type finding struct {
	Engine   string `json:"engine"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"` // suspicious or malicious
	Detail   string `json:"detail"`
}

// report collects findings; the verdict is the worst of them.
type report struct {
	findings  []finding
	perRule   map[string]int
	malicious bool
	suspect   bool
}

// clean makes hostile text storable: PostgreSQL rejects NUL and invalid UTF-8.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, strings.ToValidUTF8(s, "?"))
	if len(s) > maxDetail {
		n := maxDetail
		for !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
	}
	return s
}

func (r *report) add(engine, rule, severity, detail string) {
	r.malicious = r.malicious || severity == verdictMalicious
	r.suspect = true
	if r.perRule == nil {
		r.perRule = map[string]int{}
	}
	if r.perRule[rule]++; r.perRule[rule] <= maxPerRule && len(r.findings) < maxFindings {
		r.findings = append(r.findings, finding{engine, clean(rule), severity, clean(detail)})
	}
}

func (r *report) verdict() string {
	switch {
	case r.malicious:
		return verdictMalicious
	case r.suspect:
		return verdictSuspicious
	}
	return verdictClean
}

type limits struct {
	entries    int   // per archive
	total      int64 // decompressed bytes of all levels together
	ratio      int64 // and at most this many times the upload,
	ratioFloor int64 // unless below this
	depth      int   // archives inside the upload
	allEntries int   // of all archives together
	directory  int64 // and their central directory bytes, which is what memory holds
}

var defaultLimits = limits{entries: 65535, total: 1 << 30, ratio: 100, ratioFloor: 100 << 20, depth: 3,
	allEntries: 200_000, directory: 32 << 20}

type scanner struct {
	clamd    string // host:port
	yara     string // the yara program
	rules    string // its rule file
	maxBytes int64  // larger files are rejected
	limits   limits
}

// scan judges the file at p, uploaded as filename. An error means there is no
// verdict: an engine could not answer.
func (s scanner) scan(ctx context.Context, p, filename string) (string, []finding, error) {
	r := &report{}
	info, err := os.Stat(p)
	if err != nil {
		return "", nil, err
	}
	if info.Size() > s.maxBytes {
		r.add("scan", "too_large", verdictMalicious, strconv.FormatInt(info.Size(), 10)+" bytes")
		return r.verdict(), r.findings, nil
	}
	if err := s.clam(ctx, p, r); err != nil {
		return "", nil, fmt.Errorf("clamav: %w", err)
	}
	dir, err := os.MkdirTemp("", "scan-")
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	w := &walker{ctx: ctx, limits: s.limits, report: r, dir: dir, names: map[string]string{p: filename},
		budget:  min(s.limits.total, max(s.limits.ratioFloor, s.limits.ratio*info.Size())),
		modpack: strings.EqualFold(path.Ext(filename), ".mrpack")}
	zipped, err := isZip(p)
	switch {
	case err != nil:
		return "", nil, err
	case !zipped:
		r.add("archive", "not_an_archive", verdictMalicious, filename)
	default:
		if err := w.walk(p, "", 0, true); err != nil && !errors.Is(err, errStop) {
			return "", nil, err
		}
	}
	if w.classes >= obfuscationClasses && w.shortNames*2 > w.classes {
		r.add("classfile", "obfuscation", verdictSuspicious, fmt.Sprintf("%d of %d classes have very short names", w.shortNames, w.classes))
	}
	for _, target := range []string{p, dir} {
		if err := s.runYara(ctx, target, w.names, r); err != nil {
			return "", nil, fmt.Errorf("yara: %w", err)
		}
	}
	return r.verdict(), r.findings, nil
}

var (
	zipMagic   = []byte("PK\x03\x04")
	classMagic = []byte{0xca, 0xfe, 0xba, 0xbe}
)

func head(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b := make([]byte, 4)
	n, err := io.ReadFull(f, b)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = nil
	}
	return b[:n], err
}

func isZip(p string) (bool, error) {
	b, err := head(p)
	return bytes.Equal(b, zipMagic), err
}

// directory counts central directory signatures and the bytes of their records,
// an upper bound of what zip.OpenReader would allocate, without trusting the
// declared numbers. It stops above the given number of entries.
func directory(p string, stopAbove int) (count int, size int64, err error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	signature := []byte("PK\x01\x02")
	const header = 46
	r := bufio.NewReaderSize(f, 64<<10)
	for count <= stopAbove {
		b, err := r.Peek(header)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, 0, err
		}
		if len(b) < len(signature) {
			break
		}
		b, _ = r.Peek(r.Buffered())
		switch i := bytes.Index(b, signature); {
		case i < 0:
			// Keep a tail too short to hold a whole signature.
			_, _ = r.Discard(len(b) - len(signature) + 1)
		case i > 0:
			_, _ = r.Discard(i)
		default:
			count++
			size += header
			if h, err := r.Peek(header); err == nil {
				for _, at := range []int{28, 30, 32} { // name, extra and comment lengths
					size += int64(binary.LittleEndian.Uint16(h[at:]))
				}
			}
			_, _ = r.Discard(len(signature))
		}
	}
	return count, size, nil
}

var openZip = zip.OpenReader // replaced by a test, to fail

// errStop ends the walk of an archive that has already failed for good.
var errStop = errors.New("stop")

// walker unpacks an archive and those inside it into numbered files of dir.
type walker struct {
	ctx                 context.Context
	limits              limits
	report              *report
	dir                 string
	names               map[string]string // extracted path to the name it is reported as
	budget, used        int64
	n                   int
	modpack             bool
	classes, shortNames int
	entries             int
	dirBytes            int64
}

func (w *walker) reject(rule, detail string) error {
	w.report.add("archive", rule, verdictMalicious, detail)
	return errStop
}

func unsafePath(name string) bool {
	return strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') ||
		slices.Contains(strings.Split(name, "/"), "..")
}

// walk opens p as a zip archive, which may have bytes in front of it, and
// inspects its entries. named means p looks like an archive, so failing to read
// it is worth reporting.
func (w *walker) walk(p, prefix string, depth int, named bool) error {
	n, size, err := directory(p, w.limits.entries)
	switch {
	case err != nil:
		return err
	case n > w.limits.entries || w.entries+n > w.limits.allEntries:
		return w.reject("too_many_entries", prefix)
	}
	// Every name is also kept with the path to it in front.
	if size += int64(n) * int64(len(prefix)); w.dirBytes+size > w.limits.directory {
		return w.reject("directory_too_large", prefix)
	}
	z, err := openZip(p)
	switch {
	case err == nil:
	case depth == 0 && (errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrInsecurePath) || errors.Is(err, io.ErrUnexpectedEOF)):
		return w.reject("corrupt_archive", err.Error())
	case depth == 0:
		return err
	default:
		// A failing disk must not pass for a file that is no archive.
		if _, local := errors.AsType[*fs.PathError](err); local {
			return err
		}
		// A resource may start like an archive without being one.
		if named {
			w.report.add("archive", "unreadable_nested_archive", verdictSuspicious, prefix)
		}
		return nil
	}
	defer func() { _ = z.Close() }()
	if depth > w.limits.depth {
		return w.reject("nesting_too_deep", strings.TrimSuffix(prefix, "!/"))
	}
	w.entries, w.dirBytes = w.entries+n, w.dirBytes+size
	// Modpacks are known by their manifest too: the name of the upload is free,
	// and the verdict is reused for the same file under any name.
	if depth == 0 && slices.ContainsFunc(z.File, func(f *zip.File) bool {
		return f.Name == "modkitsu.modpack.json" || f.Name == "modrinth.index.json"
	}) {
		w.modpack = true
	}
	for _, f := range z.File {
		if err := w.ctx.Err(); err != nil {
			return err
		}
		if err := w.entry(f, prefix+f.Name, depth); err != nil {
			return err
		}
	}
	return nil
}

// sink tells a failing disk apart from a broken archive.
type sink struct {
	w   io.Writer
	err error
}

func (s *sink) Write(p []byte) (int, error) {
	n, err := s.w.Write(p)
	s.err = err
	return n, err
}

// extract writes an entry to the next numbered file.
func (w *walker) extract(f *zip.File, name string) (string, error) {
	if f.Flags&1 != 0 {
		return "", w.reject("encrypted_entry", name) // nothing could scan it
	}
	in, err := f.Open()
	if err != nil {
		return "", w.reject("unreadable_entry", name)
	}
	defer func() { _ = in.Close() }()
	w.n++
	p := filepath.Join(w.dir, strconv.Itoa(w.n))
	out, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	s := &sink{w: out}
	// One byte more than allowed, to see that there is more. Headers can lie.
	n, err := io.Copy(s, io.LimitReader(in, w.budget-w.used+1))
	cerr := out.Close()
	w.used += n
	switch {
	case s.err != nil || cerr != nil:
		return "", errors.Join(s.err, cerr)
	case w.used > w.budget:
		return "", w.reject("zip_bomb", name)
	case err != nil:
		return "", w.reject("corrupt_archive", name+": "+err.Error())
	}
	w.names[p] = name
	return p, nil
}

func (w *walker) entry(f *zip.File, name string, depth int) error {
	switch {
	case unsafePath(f.Name):
		return w.reject("unsafe_path", name)
	case f.Mode()&fs.ModeSymlink != 0:
		return w.reject("symlink", name)
	case strings.HasSuffix(f.Name, "/") && f.UncompressedSize64 == 0:
		return nil
	}
	p, err := w.extract(f, name)
	if err != nil {
		return err
	}
	b, err := head(p)
	if err != nil {
		return err
	}
	isClass := bytes.Equal(b, classMagic)
	// A modpack names its JARs by hash; carrying them would skip their own scan.
	if w.modpack && (isClass || strings.EqualFold(path.Ext(f.Name), ".jar")) {
		return w.reject("embedded_jar", name)
	}
	// Anything that opens as a zip is unpacked, whatever its first bytes: loaders
	// accept data in front of an archive.
	ext := strings.ToLower(path.Ext(f.Name))
	if err := w.walk(p, name+"!/", depth+1, bytes.Equal(b, zipMagic) || ext == ".jar" || ext == ".zip"); err != nil {
		return err
	}
	if named := strings.HasSuffix(f.Name, ".class"); isClass || named {
		return w.class(p, name, named)
	}
	return nil
}

func (w *walker) class(p, name string, named bool) error {
	in, err := os.Open(p)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	b, err := io.ReadAll(io.LimitReader(in, maxClass+1))
	if err != nil {
		return err
	}
	if len(b) > maxClass {
		w.report.add("classfile", "oversized_class", verdictSuspicious, name)
		return nil
	}
	facts, err := analyzeClass(b)
	if err != nil {
		if named { // other files may share the magic number
			w.report.add("classfile", "malformed_class", verdictSuspicious, name)
		}
		return nil
	}
	w.classes++
	if len(strings.TrimSuffix(path.Base(name), ".class")) <= 2 {
		w.shortNames++
	}
	for _, rule := range classRules(facts) {
		w.report.add("classfile", rule, verdictSuspicious, name)
	}
	return nil
}
