// Package machine reads what the machine uses. Elsewhere than on Linux it is all zero.
package machine

import (
	"os"
	"strconv"
	"strings"
)

// CPU remembers the last reading.
type CPU struct{ busy, total uint64 }

// Percent is how busy the processor was since the last call.
func (c *CPU) Percent() (percent float64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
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
	if c.total != 0 && total > c.total && busy >= c.busy {
		percent = 100 * float64(busy-c.busy) / float64(total-c.total)
	}
	c.busy, c.total = busy, total
	return percent
}

// Memory reads one figure of /proc/meminfo, in MB.
func Memory(name string) int {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == name {
			kb, _ := strconv.Atoi(f[1])
			return kb / 1024
		}
	}
	return 0
}

// Traffic is what the network cards carried since the machine started, or since the container that a
// process runs in did: "self" is the one that asks.
func Traffic(pid string) (received, sent int64) {
	b, _ := os.ReadFile("/proc/" + pid + "/net/dev")
	return traffic(string(b))
}

// traffic adds up /proc/net/dev over the machine's own network cards. Bridges and
// the ends of container networks would count the same bytes again.
func traffic(dev string) (received, sent int64) {
	for line := range strings.Lines(dev) {
		name, figures, ok := strings.Cut(line, ":")
		f := strings.Fields(figures)
		if name = strings.TrimSpace(name); !ok || len(f) < 9 || name == "lo" || virtual(name) {
			continue
		}
		in, _ := strconv.ParseInt(f[0], 10, 64)
		out, _ := strconv.ParseInt(f[8], 10, 64)
		received, sent = received+in, sent+out
	}
	return received, sent
}

// virtual is a var for the test.
var virtual = func(name string) bool {
	for _, prefix := range []string{"veth", "docker", "br-", "podman", "virbr", "cni"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	_, err := os.Stat("/sys/class/net/" + name + "/bridge")
	return err == nil
}
