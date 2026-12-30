package host

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	maxDownload = 1 << 30
	maxJava     = 2 << 30
)

// allowed holds downloads to the sources of the policy, over TLS except to this
// machine itself.
func (h Host) allowed(u *url.URL) error {
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if !slices.Contains(h.Policy.DownloadHosts, u.Hostname()) || u.Scheme != "https" && (!local || u.Scheme != "http") {
		return fmt.Errorf("this node does not download from %s://%s (see its policy)", u.Scheme, u.Hostname())
	}
	return nil
}

// fetch writes a download to w and checks it against the hash it came with.
func (h Host) fetch(ctx context.Context, w io.Writer, d nodeproto.Download) error {
	u, err := url.Parse(d.URL)
	if err != nil {
		return err
	}
	if err := h.allowed(u); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	client := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return h.allowed(r.URL)
	}}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", u.Hostname(), res.Status)
	}
	var sum hash.Hash
	want := ""
	switch {
	case d.SHA512 != "":
		sum, want = sha512.New(), d.SHA512
	case d.SHA256 != "":
		sum, want = sha256.New(), d.SHA256
	case d.SHA1 != "":
		sum, want = sha1.New(), d.SHA1 // all that Mojang publishes
	default:
		sum = sha256.New()
	}
	n, err := io.Copy(io.MultiWriter(w, sum), io.LimitReader(res.Body, maxDownload+1))
	if err != nil {
		return err
	}
	if n > maxDownload {
		return errors.New("the download is larger than any server")
	}
	if want != "" && !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), want) {
		return errors.New("the download does not match its hash")
	}
	return nil
}

// fetchInto puts a download at name, replacing it only when it is whole.
func (h Host) fetchInto(ctx context.Context, root *os.Root, name string, d nodeproto.Download) error {
	part := name + ".part"
	_ = root.Remove(part) // never write through something left there
	f, err := root.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(part) }()
	err = h.fetch(ctx, f, d)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return root.Rename(part, name)
}

func (h Host) javaDir(major int) string {
	return filepath.Join(h.Root, "java", strconv.Itoa(major))
}

// installing holds back whoever needs the same Java: servers are made side by side.
var installing sync.Mutex

// java unpacks the runtime of a major version once.
func (h Host) java(ctx context.Context, s nodeproto.Server) error {
	installing.Lock()
	defer installing.Unlock()
	dir := h.javaDir(s.JavaMajor)
	if _, err := os.Stat(filepath.Join(dir, "bin", "java")); err == nil {
		return nil
	}
	if s.Java.SHA256 == "" {
		return errors.New("no hash to check Java against")
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	archive, err := os.CreateTemp(filepath.Dir(dir), "jre-*.tar.gz")
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close(); _ = os.Remove(archive.Name()) }()
	if err := h.fetch(ctx, archive, s.Java); err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	part := dir + ".part"
	if err := os.RemoveAll(part); err != nil {
		return err
	}
	if err := os.Mkdir(part, 0o755); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(part) }()
	if err := unpack(archive, part); err != nil {
		return err
	}
	_ = os.RemoveAll(dir)
	return os.Rename(part, dir)
}

// unpack extracts a tar.gz without its top directory. A Root keeps every entry,
// and every link, inside dir.
func unpack(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	left := int64(maxJava)
	for t := tar.NewReader(gz); ; {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		_, name, ok := strings.Cut(path.Clean(e.Name), "/")
		if !ok || name == "" {
			continue
		}
		if !fs.ValidPath(name) {
			return fmt.Errorf("unsafe entry %q", e.Name)
		}
		if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
			return err
		}
		switch e.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(name, 0o755); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if path.IsAbs(e.Linkname) || !fs.ValidPath(path.Join(path.Dir(name), e.Linkname)) {
				return fmt.Errorf("unsafe link %q", e.Name)
			}
			if err := root.Symlink(e.Linkname, name); err != nil {
				return err
			}
		case tar.TypeReg:
			if left -= e.Size; left < 0 {
				return errors.New("the archive unpacks to more than any Java")
			}
			f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644|fs.FileMode(e.Mode)&0o111)
			if err != nil {
				return err
			}
			_, err = io.CopyN(f, t, e.Size)
			if closed := f.Close(); err == nil {
				err = closed
			}
			if err != nil {
				return err
			}
		}
	}
}
