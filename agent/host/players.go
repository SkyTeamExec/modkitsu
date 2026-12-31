package host

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/mcstatus"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// A server may write anything into its list, such as advertisements.
var playerName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

// players asks a server who is in it, as the multiplayer list does; nil if it does not say.
func players(ctx context.Context, port int) *nodeproto.Players {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	c, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil
	}
	defer func() { _ = c.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline)
	}
	raw, err := mcstatus.Ask(c, "127.0.0.1", uint16(port)) //nolint:gosec // a port
	if err != nil {
		return nil
	}
	var status struct {
		Players *struct {
			Online, Max int
			Sample      []struct{ Name string }
		}
	}
	if json.Unmarshal(raw, &status) != nil || status.Players == nil {
		return nil
	}
	out := &nodeproto.Players{Online: max(status.Players.Online, 0), Most: max(status.Players.Max, 0)}
	for _, p := range status.Players.Sample {
		if playerName.MatchString(p.Name) && len(out.Names) < nodeproto.MostNames {
			out.Names = append(out.Names, p.Name)
		}
	}
	return out
}

// crowd remembers who is in a server. With more players than twelve it names some of them only,
// others each time, so a few answers together tell all.
type crowd struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

var crowds sync.Map // server id -> *crowd

// unseen is how long somebody counts as there without being named again.
const unseen = time.Minute

func (c *crowd) add(p *nodeproto.Players, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen == nil || p.Online <= len(p.Names) { // these are all
		c.seen = map[string]time.Time{}
	}
	for _, name := range p.Names {
		c.seen[name] = now
	}
	maps.DeleteFunc(c.seen, func(_ string, at time.Time) bool { return now.Sub(at) > unseen })
	names := slices.Collect(maps.Keys(c.seen))
	// Whoever left is named no more, so those seen last are the ones who are there.
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(c.seen[b].Compare(c.seen[a]), strings.Compare(a, b)) })
	names = names[:min(len(names), max(p.Online, len(p.Names)), nodeproto.MostNames)]
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	p.Names = names
}

// onlineMode reads what the server was started with, near enough: it reads its file only then.
func (h Host) onlineMode(id uuid.UUID) bool {
	b, _ := os.ReadFile(filepath.Join(h.dir(id), "server.properties"))
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "online-mode="); ok {
			return strings.TrimSpace(v) != "false"
		}
	}
	return true // the default of the game
}

// startedAt turns microseconds since the machine started, as systemd has them, into a time.
func startedAt(monotonic string) *time.Time {
	usec, err := strconv.ParseInt(monotonic, 10, 64)
	b, err2 := os.ReadFile("/proc/uptime")
	first, _, _ := strings.Cut(string(b), " ")
	up, err3 := strconv.ParseFloat(first, 64)
	if err != nil || err2 != nil || err3 != nil || usec <= 0 {
		return nil
	}
	at := time.Now().Add(time.Duration(usec)*time.Microsecond - time.Duration(up*float64(time.Second))).UTC().Truncate(time.Second)
	return &at
}
