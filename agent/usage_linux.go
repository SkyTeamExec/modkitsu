package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

var umask = syscall.Umask

var last struct {
	busy, total    uint64
	received, sent int64
	at             time.Time
}

// usage is what the machine uses since it was last asked.
func usage() (u nodeproto.Usage) {
	u.MemoryUsedMB = memory("MemTotal:") - memory("MemAvailable:")
	var fs syscall.Statfs_t
	if syscall.Statfs("/var/lib", &fs) == nil {
		u.DiskFreeMB = int(fs.Bavail * uint64(fs.Bsize) >> 20)
		u.DiskTotalMB = int(fs.Blocks * uint64(fs.Bsize) >> 20)
	}
	if b, err := os.ReadFile("/proc/net/dev"); err == nil {
		received, sent := traffic(string(b))
		if s := time.Since(last.at).Seconds(); !last.at.IsZero() && s > 0 && received >= last.received && sent >= last.sent {
			u.ReceivedBytes, u.SentBytes = int64(float64(received-last.received)/s), int64(float64(sent-last.sent)/s)
		}
		last.received, last.sent, last.at = received, sent, time.Now()
	}
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return u
	}
	first, _, _ := strings.Cut(string(b), "\n")
	var total, idle uint64
	for i, f := range strings.Fields(first)[1:] {
		n, _ := strconv.ParseUint(f, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle, iowait
			idle += n
		}
	}
	busy := total - idle
	if last.total != 0 && total > last.total {
		u.CPUPercent = 100 * float64(busy-last.busy) / float64(total-last.total)
	}
	last.busy, last.total = busy, total
	return u
}
