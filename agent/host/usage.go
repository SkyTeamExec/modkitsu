package host

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// containerPID is the first process of a server's container, "" if unknown.
func containerPID(ctx context.Context, s nodeproto.Server) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	pid, err := run(ctx, "/usr/bin/"+s.Runtime, "inspect", "--format", "{{.State.Pid}}", unit(s.ID))
	if err != nil {
		return ""
	}
	pid = strings.TrimSpace(pid)
	if n, err := strconv.Atoi(pid); err != nil || n < 1 {
		return ""
	}
	return pid
}

// groupOf is the control group a process runs in, "" if unknown.
func groupOf(pid string) string {
	b, err := os.ReadFile(filepath.Join("/proc", pid, "cgroup"))
	if err != nil {
		return ""
	}
	_, group, _ := strings.Cut(strings.TrimSpace(string(b)), "0::")
	return group
}

var counted sync.Map // start of a server -> true, once systemd was asked to count its traffic

// traffic is what systemd counted for a unit, nil if it does not. Then it is asked to, once for each start.
func (h Host) traffic(ctx context.Context, name string, property map[string]string) *nodeproto.Traffic {
	received, err := strconv.ParseInt(property["IPIngressBytes"], 10, 64) // "[not set]", or the most there is
	sent, err2 := strconv.ParseInt(property["IPEgressBytes"], 10, 64)
	if err == nil && err2 == nil {
		return &nodeproto.Traffic{Received: received, Sent: sent}
	}
	if _, asked := counted.LoadOrStore(property["InvocationID"], true); !asked {
		if _, err := h.systemctl(ctx, "set-property", "--runtime", name, "IPAccounting=yes"); err != nil {
			slog.WarnContext(ctx, "traffic of a server is not counted", "unit", name, "error", err)
		}
	}
	return nil
}

type spent struct {
	group string
	usec  int64
	at    time.Time
}

var lastSpent sync.Map // server id -> spent

// consumption reads what a control group uses: memory now, processor since the
// last time it was asked. Figures that cannot be read are 0.
func consumption(id uuid.UUID, group string) (memoryMB int, cpuPercent float64) {
	if group == "" {
		return 0, 0
	}
	dir := filepath.Join("/sys/fs/cgroup", group)
	if b, err := os.ReadFile(filepath.Join(dir, "memory.current")); err == nil {
		n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		memoryMB = int(n >> 20)
	}
	b, err := os.ReadFile(filepath.Join(dir, "cpu.stat"))
	if err != nil {
		return memoryMB, 0
	}
	first, _, _ := strings.Cut(string(b), "\n") // usage_usec 123
	usec, err := strconv.ParseInt(strings.TrimPrefix(first, "usage_usec "), 10, 64)
	if err != nil {
		return memoryMB, 0
	}
	now := spent{group, usec, time.Now()}
	old, seen := lastSpent.Swap(id, now)
	if before, ok := old.(spent); seen && ok && before.group == group && usec >= before.usec {
		if passed := now.at.Sub(before.at).Microseconds(); passed > 0 {
			cpuPercent = 100 * float64(usec-before.usec) / float64(passed)
		}
	}
	return memoryMB, cpuPercent
}

type measured struct {
	mb   int
	next time.Time
}

var (
	folders   sync.Map // server id -> measured
	measuring sync.Map // server id, while its folder is walked
)

// folderMB is the size of a server's folder. Walking a world takes a while, so it
// is done beside the heartbeat and at most a hundredth of the time.
func (h Host) folderMB(id uuid.UUID) int {
	v, _ := folders.Load(id)
	have, _ := v.(measured)
	if time.Now().Before(have.next) {
		return have.mb
	}
	if _, running := measuring.LoadOrStore(id, true); !running {
		go func() {
			defer measuring.Delete(id)
			start := time.Now()
			n := folderSize(h.dir(id))
			folders.Store(id, measured{int(n >> 20), time.Now().Add(max(time.Minute, 100*time.Since(start)))})
		}()
	}
	return have.mb
}

// space refuses to let a server that filled its storage write more. Its folder is
// measured anew: somebody may have just made room.
func (h Host) space(s nodeproto.Server) error {
	if s.DiskMB == 0 {
		return nil
	}
	now := measured{int(folderSize(h.dir(s.ID)) >> 20), time.Now().Add(time.Minute)}
	folders.Store(s.ID, now)
	if now.mb > s.DiskMB {
		return fmt.Errorf("the server has filled its %d MB of storage; delete files, or give it more", s.DiskMB)
	}
	return nil
}

// folderSize adds up the files below dir. Links are not followed, and what
// disappears meanwhile does not count.
func folderSize(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
		return nil
	})
	return n
}
