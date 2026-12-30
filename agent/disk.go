package main

import (
	"os"
	"strconv"
	"strings"
)

// disks adds up /proc/diskstats over the disks that real says are ones. Partitions
// and what is built on top of a disk would count the same bytes again.
func disks(stats string, real func(name string) bool) (read, written int64) {
	for line := range strings.Lines(stats) {
		f := strings.Fields(line)
		if len(f) < 10 || !real(f[2]) {
			continue
		}
		in, _ := strconv.ParseInt(f[5], 10, 64)
		out, _ := strconv.ParseInt(f[9], 10, 64)
		read, written = read+in*512, written+out*512 // a sector here is always 512 bytes
	}
	return read, written
}

// hardware is a disk of the machine: only those have a device behind them.
func hardware(name string) bool {
	_, err := os.Stat("/sys/block/" + name + "/device")
	return err == nil
}
