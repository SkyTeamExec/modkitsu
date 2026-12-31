package main

import (
	"os"
	"syscall"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/machine"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

var umask = syscall.Umask

var last struct {
	cpu            machine.CPU
	received, sent int64
	read, written  int64
	at             time.Time
}

// usage is what the machine uses since it was last asked.
func usage() (u nodeproto.Usage) {
	u.MemoryUsedMB = machine.Memory("MemTotal:") - machine.Memory("MemAvailable:")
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
	received, sent := machine.Traffic("self")
	u.ReceivedTotal, u.SentTotal = received, sent
	u.ReceivedBytes, u.SentBytes = rate(received, last.received), rate(sent, last.sent)
	last.received, last.sent = received, sent
	if b, err := os.ReadFile("/proc/diskstats"); err == nil {
		read, written := disks(string(b), hardware)
		u.ReadBytes, u.WrittenBytes = rate(read, last.read), rate(written, last.written)
		last.read, last.written = read, written
	}
	last.at = time.Now()
	u.CPUPercent = last.cpu.Percent()
	return u
}
