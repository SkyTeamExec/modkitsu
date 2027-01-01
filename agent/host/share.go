package host

// The scripts and settings of a server that the game of a player needs, in one zip. The node
// decides what goes in, so that nothing else can be asked of it this way.

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	sharedZip    = ".client-files.zip"
	maxShared    = 5 << 20 // one file
	maxSharedAll = 100 << 20
)

// Not kubejs/server_scripts nor kubejs/data: those run and stay on the server.
var sharedFolders = []string{"config", "defaultconfigs", "scripts", "kubejs/startup_scripts", "kubejs/client_scripts", "kubejs/assets", "kubejs/config"}

var sharedKinds = []string{".js", ".json", ".json5", ".toml", ".snbt", ".cfg", ".conf", ".properties", ".txt", ".zs", ".png", ".ogg", ".mcmeta", ".lang", ".nbt"}

// shortcut: secrets are recognised by how their lines look and by the names of mods that keep them;
// a mod that writes one some other way gets past this, which is why sharing is off until switched on.
var (
	secretNamed = regexp.MustCompile(`(?i)discord|luckperms|database|secret|credential|token`)
	secretHeld  = regexp.MustCompile(`(?i)(token|passw(or)?d|secret|webhook|api[_-]?key)["']?\s*[=:]\s*["']?[^\s"',}\]]{6,}|discord(app)?\.com/api/webhooks/|(jdbc:|mysql:|mariadb:|postgres(ql)?:|mongodb(\+srv)?:)[^\s"']*@`)
)

func share(ctx context.Context, root *os.Root, to string) (nodeproto.Shared, error) {
	out := nodeproto.Shared{KeptBack: []string{}}
	if to != sharedZip {
		return out, errors.New("shared files go to " + sharedZip)
	}
	if err := root.Remove(to); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := packShared(ctx, root, w, &out)
		_ = w.CloseWithError(err)
		done <- err
	}()
	err := create(root, to, r)
	_ = r.CloseWithError(errors.New("stopped"))
	return out, errors.Join(err, <-done)
}

func packShared(ctx context.Context, root *os.Root, w io.Writer, out *nodeproto.Shared) error {
	z := zip.NewWriter(w)
	var all int64
	for _, folder := range sharedFolders {
		if info, err := root.Lstat(folder); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
			continue
		} else if err != nil {
			return err
		}
		if err := walk(root, folder, maxFiles, func(file string, d fs.DirEntry) error {
			ext := strings.ToLower(path.Ext(file))
			// The game gets the settings named "-server" from the server itself.
			if d.IsDir() || !slices.Contains(sharedKinds, ext) || strings.HasSuffix(file, "-server.toml") {
				return ctx.Err()
			}
			f, info, err := open(root, file)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			if info.Size() > maxShared {
				out.KeptBack = append(out.KeptBack, file)
				return nil
			}
			data, err := io.ReadAll(io.LimitReader(f, maxShared))
			if err != nil {
				return err
			}
			if secretNamed.MatchString(file) || ext != ".png" && ext != ".ogg" && ext != ".nbt" && secretHeld.Match(data) {
				out.KeptBack = append(out.KeptBack, file)
				return nil
			}
			if all += int64(len(data)); all > maxSharedAll {
				return errors.New("the scripts and settings are more than 100 MB")
			}
			entry, err := z.Create(file)
			if err != nil {
				return err
			}
			out.Files++
			_, err = entry.Write(data)
			return err
		}); err != nil {
			return err
		}
	}
	return z.Close()
}
