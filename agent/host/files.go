package host

// The file manager. Everything goes through an os.Root of the server's own
// directory, so no name and no link left there reaches the machine around it.

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	maxEntries = 10_000  // in one folder listing
	maxFiles   = 100_000 // in one archive or copy
)

// clean makes a name of the file manager into a path inside the server. The
// server's own folder is "".
func clean(p string) (string, error) {
	p = path.Clean(strings.ReplaceAll(p, `\`, "/"))
	if p == "." {
		return ".", nil
	}
	if !fs.ValidPath(p) {
		return "", errors.New("that is outside the server")
	}
	return p, nil
}

// below is clean, for what must be something in the server and not all of it.
func below(p string) (string, error) {
	p, err := clean(p)
	if err == nil && p == "." {
		err = errors.New("name a file or folder")
	}
	return p, err
}

func (h Host) root(id uuid.UUID) (*os.Root, error) {
	if _, err := h.read(id); err != nil {
		return nil, errors.New("no such server on this node")
	}
	if err := settled(id); err != nil {
		return nil, err
	}
	return os.OpenRoot(h.dir(id))
}

// hand gives what was just made to the server's user.
func (h Host) hand(ctx context.Context, id uuid.UUID) error {
	if h.User {
		return nil
	}
	return h.own(ctx, id, h.dir(id))
}

// open returns a regular file: not a pipe or device that would block or lie.
func open(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	info, err := root.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("that is not a file")
	}
	f, err := root.Open(name)
	return f, info, err
}

// ReadFile hands the content of a file to send.
func (h Host) ReadFile(_ context.Context, id uuid.UUID, name string, send func(int64, io.Reader) error) error {
	name, err := below(name)
	if err != nil {
		return err
	}
	root, err := h.root(id)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, info, err := open(root, name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return send(info.Size(), io.LimitReader(f, info.Size()))
}

// create writes a file whole or not at all.
func create(root *os.Root, name string, r io.Reader) error {
	if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
		return err
	}
	part := path.Join(path.Dir(name), ".part-"+uuid.NewString())
	f, err := root.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(part) }()
	_, err = io.Copy(f, r)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return root.Rename(part, name)
}

// WriteFile puts r at name, making the folders on the way.
func (h Host) WriteFile(ctx context.Context, id uuid.UUID, name string, r io.Reader) error {
	name, err := below(name)
	if err != nil {
		return err
	}
	root, err := h.root(id)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := h.mayWrite(id); err != nil {
		return err
	}
	if err := create(root, name, r); err != nil {
		return err
	}
	return h.hand(ctx, id)
}

// mayWrite refuses new files for a server that is over its storage. What is
// written is not counted meanwhile, so one file can still go past the limit.
func (h Host) mayWrite(id uuid.UUID) error {
	s, err := h.read(id)
	if err != nil || s.DiskMB == 0 || h.folderMB(id) <= s.DiskMB {
		return err
	}
	return h.space(s)
}

// Files does one operation of the file manager.
func (h Host) Files(ctx context.Context, op nodeproto.FileOp) (any, error) {
	root, err := h.root(op.ID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	if slices.Contains([]string{"copy", "zip", "unzip", "fetch", "share"}, op.Op) {
		if err := h.mayWrite(op.ID); err != nil {
			return nil, err
		}
	}
	switch op.Op {
	case "list":
		return list(root, op.Path)
	case "sums":
		return h.sums(root, op.Path)
	case "share":
		return share(ctx, root, op.To)
	case "mkdir":
		p, err := below(op.Path)
		if err != nil {
			return nil, err
		}
		if err := root.MkdirAll(p, 0o750); err != nil {
			return nil, err
		}
	case "rename", "copy":
		from, err := below(op.Path)
		if err != nil {
			return nil, err
		}
		to, err := below(op.To)
		if err != nil {
			return nil, err
		}
		if _, err := root.Lstat(to); err == nil {
			return nil, errors.New(to + " exists already")
		}
		if op.Op == "rename" {
			if err := root.MkdirAll(path.Dir(to), 0o750); err != nil {
				return nil, err
			}
			err = root.Rename(from, to)
		} else {
			err = copyTree(root, from, to)
		}
		if err != nil {
			return nil, err
		}
	case "delete":
		if len(op.Paths) == 0 {
			return nil, errors.New("nothing to delete")
		}
		for _, p := range op.Paths {
			p, err := below(p)
			if err != nil {
				return nil, err
			}
			// A link is removed itself, never what it points at.
			if err := root.RemoveAll(p); err != nil {
				return nil, err
			}
		}
	case "zip":
		to, err := below(op.To)
		if err != nil {
			return nil, err
		}
		if err := compress(root, op.Paths, to); err != nil {
			return nil, err
		}
	case "unzip":
		from, err := below(op.Path)
		if err != nil {
			return nil, err
		}
		to, err := clean(op.To)
		if err != nil {
			return nil, err
		}
		if err := extract(ctx, root, from, to); err != nil {
			_ = h.hand(ctx, op.ID)
			return nil, err
		}
	case "fetch":
		p, err := below(op.Path)
		if err != nil {
			return nil, err
		}
		// Nothing from elsewhere is run here without a sum to compare it with.
		if op.From == nil || op.From.SHA512 == "" && op.From.SHA1 == "" {
			return nil, errors.New("no hash to check the download against")
		}
		if err := root.MkdirAll(path.Dir(p), 0o750); err != nil {
			return nil, err
		}
		if err := h.fetchInto(ctx, root, p, *op.From); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown file operation %q", op.Op)
	}
	return nil, h.hand(ctx, op.ID)
}

func list(root *os.Root, name string) ([]nodeproto.FileEntry, error) {
	name, err := clean(name)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(maxEntries)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	out := []nodeproto.FileEntry{}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue // gone meanwhile
		}
		out = append(out, nodeproto.FileEntry{Name: e.Name(), Dir: e.IsDir(), Link: e.Type()&fs.ModeSymlink != 0,
			Size: info.Size(), Modified: info.ModTime().UTC()})
	}
	// Folders first, then by name.
	slices.SortFunc(out, func(a, b nodeproto.FileEntry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// walk visits the regular files and folders below name; links are left out.
func walk(root *os.Root, name string, most int, visit func(p string, d fs.DirEntry) error) error {
	n := 0
	return fs.WalkDir(root.FS(), name, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p != name {
			return nil // a running server removed it meanwhile
		}
		if err != nil {
			return err
		}
		if n++; n > most {
			return errors.New("too many files at once")
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return nil
		}
		return visit(p, d)
	})
}

func copyTree(root *os.Root, from, to string) error {
	if to == from || strings.HasPrefix(to, from+"/") {
		return errors.New("a folder cannot be copied into itself")
	}
	info, err := root.Lstat(from)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return errors.New("links are not copied")
	}
	return walk(root, from, maxFiles, func(p string, d fs.DirEntry) error {
		target := to + strings.TrimPrefix(p, from)
		if d.IsDir() {
			return root.MkdirAll(target, 0o750)
		}
		f, _, err := open(root, p)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		return create(root, target, f)
	})
}

func compress(root *os.Root, paths []string, to string) error {
	if len(paths) == 0 {
		return errors.New("nothing to compress")
	}
	if _, err := root.Lstat(to); err == nil {
		return errors.New(to + " exists already")
	}
	r, w := io.Pipe()
	go func() { _ = w.CloseWithError(pack(root, w, paths, to, maxFiles)) }()
	err := create(root, to, r)
	_ = r.CloseWithError(errors.New("stopped"))
	return err
}

// packed files would only cost time to compress again. Regions of a world are.
var packed = []string{".mca", ".jar", ".zip", ".gz", ".png", ".ogg"}

// pack writes the paths as a zip to w, but for the file self that it goes to.
func pack(root *os.Root, w io.Writer, paths []string, self string, most int) error {
	z := zip.NewWriter(w)
	for _, p := range paths {
		p, err := below(p)
		if err != nil {
			return err
		}
		base := path.Dir(p)
		if err := walk(root, p, most, func(file string, d fs.DirEntry) error {
			if d.IsDir() || file == self || strings.HasPrefix(path.Base(file), ".part-") {
				return nil
			}
			f, info, err := open(root, file)
			if errors.Is(err, fs.ErrNotExist) && file != p {
				return nil
			}
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			about := &zip.FileHeader{Name: strings.TrimPrefix(file, base+"/"), Modified: info.ModTime(), Method: zip.Deflate}
			if slices.Contains(packed, path.Ext(file)) {
				about.Method = zip.Store
			}
			entry, err := z.CreateHeader(about)
			if err != nil {
				return err
			}
			_, err = io.Copy(entry, f)
			return err
		}); err != nil {
			return err
		}
	}
	return z.Close()
}

// maxExtract holds back archives that unpack to more than a world; tests lower it.
var maxExtract int64 = 8 << 30

func extract(ctx context.Context, root *os.Root, from, to string) error {
	f, info, err := open(root, from)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return fmt.Errorf("not a zip file: %w", err)
	}
	if len(z.File) > maxFiles {
		return errors.New("too many files in the archive")
	}
	return unzip(ctx, root, z, to, maxExtract)
}

// unzip writes at most so many bytes below to.
func unzip(ctx context.Context, root *os.Root, z *zip.Reader, to string, most int64) error {
	// Checked before anything is written. The sizes of a zip can lie, so what is
	// read is counted again below.
	var total uint64
	for _, e := range z.File {
		if !fs.ValidPath(strings.TrimSuffix(e.Name, "/")) {
			return fmt.Errorf("unsafe name in the archive: %q", e.Name)
		}
		if total += e.UncompressedSize64; total > uint64(most) {
			return errors.New("the archive unpacks to more than allowed")
		}
	}
	left := most
	for _, e := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := path.Join(to, strings.TrimSuffix(e.Name, "/"))
		if e.FileInfo().IsDir() {
			if err := root.MkdirAll(target, 0o750); err != nil {
				return err
			}
			continue
		}
		if !e.Mode().IsRegular() {
			continue // links in archives are left out
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		counted := &io.LimitedReader{R: r, N: left + 1}
		err = create(root, target, counted)
		_ = r.Close()
		if err != nil {
			return err
		}
		if left = counted.N - 1; left < 0 {
			return errors.New("the archive unpacks to more than allowed")
		}
	}
	return nil
}
