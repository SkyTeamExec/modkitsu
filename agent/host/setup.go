package host

// Forge, NeoForge and Quilt come as an installer that puts the server together. It
// runs the way the server does: as the server's user, in its folder and nowhere else.

import (
	"context"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const installer = "installer.jar"

var versionText = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,60}$`)

func known(s *nodeproto.Setup) bool {
	return slices.Contains([]string{"forge", "neoforge", "quilt"}, s.Kind) && versionText.MatchString(s.Game) && versionText.MatchString(s.Loader)
}

// launcher is what Java starts of an installed server, "" if it is not there. One
// that begins with @ is a file of arguments.
func launcher(root *os.Root, s *nodeproto.Setup) string {
	var names []string
	switch {
	case s == nil:
		names = []string{"server.jar"}
	case s.Kind == "quilt":
		names = []string{"quilt-server-launch.jar"}
	case s.Kind == "neoforge":
		names = []string{"@libraries/net/neoforged/neoforge/" + s.Loader + "/unix_args.txt"}
	case s.Kind == "forge":
		full := s.Game + "-" + s.Loader
		names = []string{"@libraries/net/minecraftforge/forge/" + full + "/unix_args.txt",
			"forge-" + full + ".jar", "forge-" + full + "-universal.jar"} // before 1.17
	}
	for _, name := range names {
		if info, err := root.Stat(strings.TrimPrefix(name, "@")); err == nil && info.Mode().IsRegular() {
			return name
		}
	}
	return ""
}

func (h Host) setup(ctx context.Context, root *os.Root, s nodeproto.Server) error {
	what := []string{"--installServer"}
	if s.Setup.Kind == "quilt" {
		what = []string{"install", "server", s.Setup.Game, s.Setup.Loader, "--install-dir=.", "--download-server"}
	}
	// Putting a server together may take more than running a small one.
	s.MemoryMB, s.CPUPercent = max(s.MemoryMB, 2048), 0
	java := append([]string{"-jar", installer}, what...)
	name := "modkitsu-setup-" + s.ID.String()
	// Oneshot, so that starting it lasts until it ends. --wait would do the same, but
	// needs D-Bus, which a small machine has not.
	args := []string{"--quiet", "--collect", "--unit=" + name, "--service-type=oneshot", "--property=TimeoutStartSec=1200",
		"--property=WorkingDirectory=" + h.dir(s.ID)}
	said := "_SYSTEMD_UNIT=" // by the installer itself, without what systemd adds
	if h.User {
		args, said = append(args, "--user"), "_SYSTEMD_USER_UNIT="
	}
	if s.Runtime == "native" {
		for line := range strings.Lines(h.sandbox(s)) {
			args = append(args, "--property="+strings.TrimSpace(line))
		}
		args = append(args, path.Join(h.javaDir(s.JavaMajor), "bin", "java"))
		args = append(args, java...)
	} else {
		args = append(args, "/bin/sh", "-c", h.contained(s, name, nil, java))
	}
	out, err := run(ctx, "systemd-run", args...)
	if err != nil || launcher(root, s.Setup) == "" {
		if log, err := run(ctx, "journalctl", said+name+".service", "--lines=20", "--output=cat", "--no-pager"); err == nil {
			out += log
		}
		out = strings.TrimSpace(out)
		return fmt.Errorf("the installer of %s did not finish: %s", s.Setup.Kind, out[max(0, len(out)-300):])
	}
	for _, name := range []string{installer, installer + ".log"} {
		_ = root.Remove(name)
	}
	return nil
}
