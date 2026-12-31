package host

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// voiceDefault is where Simple Voice Chat listens unless it is told otherwise. Nothing leads
// there: a container has only the server's own port, a relay goes to that one as well, and a
// second server on the machine would find it taken, which ends the server.
const voiceDefault = "24454"

// voice moves Simple Voice Chat to the port of its server, which the game uses for TCP and
// voice chat for UDP. Plasmo Voice is there by itself. Whoever chose a port or an address of
// their own keeps it.
func (h Host) voice(ctx context.Context, s nodeproto.Server) error {
	root, err := os.OpenRoot(h.dir(s.ID))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	changed, err := voicePort(root)
	if err != nil || !changed || h.User {
		return err
	}
	return h.own(ctx, s.ID, h.dir(s.ID))
}

func voicePort(root *os.Root) (changed bool, err error) {
	for jars, config := range map[string]string{"mods": "config/voicechat", "plugins": "plugins/voicechat"} {
		name := path.Join(config, "voicechat-server.properties")
		old, err := root.ReadFile(name)
		if err != nil {
			files, _ := fs.ReadDir(root.FS(), jars)
			there := false
			for _, f := range files {
				there = there || strings.HasPrefix(f.Name(), "voicechat-") && strings.HasSuffix(f.Name(), ".jar")
			}
			if !there {
				continue
			}
		}
		set := map[string]string{}
		for lines := bufio.NewScanner(bytes.NewReader(old)); lines.Scan(); {
			k, v, _ := strings.Cut(lines.Text(), "=")
			set[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		if port := set["port"]; port != "" && port != voiceDefault || set["voice_host"] != "" {
			continue
		}
		if err := root.MkdirAll(config, 0o750); err != nil {
			return changed, err
		}
		if _, err := rewrite(root, name, map[string]string{"port": "-1"}); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}
