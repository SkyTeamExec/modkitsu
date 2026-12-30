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
	read, written  int64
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
	passed := time.Since(last.at).Seconds()
	rate := func(now, before int64) int64 {
		if last.at.IsZero() || passed <= 0 || now < before {
			return 0
		}
		return int64(float64(now-before) / passed)
	}
	if b, err := os.ReadFile("/proc/net/dev"); err == nil {
		received, sent := traffic(string(b))
		u.ReceivedTotal, u.SentTotal = received, sent
		u.ReceivedBytes, u.SentBytes = rate(received, last.received), rate(sent, last.sent)
		last.received, last.sent = received, sent
	}
	if b, err := os.ReadFile("/proc/diskstats"); err == nil {
		read, written := disks(string(b), hardware)
		u.ReadBytes, u.WrittenBytes = rate(read, last.read), rate(written, last.written)
		last.read, last.written = read, written
	}
	last.at = time.Now()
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
