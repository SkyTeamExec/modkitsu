package main

import (
	"os"
	"strconv"
	"strings"
)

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
