package host

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// containerGroup is the control group a server's container runs in, "" if unknown.
func containerGroup(ctx context.Context, s nodeproto.Server) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	pid, err := run(ctx, "/usr/bin/"+s.Runtime, "inspect", "--format", "{{.State.Pid}}", unit(s.ID))
	if err != nil {
		return ""
	}
	if n, err := strconv.Atoi(strings.TrimSpace(pid)); err != nil || n < 1 {
		return ""
	}
	b, err := os.ReadFile(filepath.Join("/proc", strings.TrimSpace(pid), "cgroup"))
	if err != nil {
		return ""
	}
	_, group, _ := strings.Cut(strings.TrimSpace(string(b)), "0::")
	return group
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
