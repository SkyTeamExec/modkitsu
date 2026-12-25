package testkit_test

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

func TestNATSURLSurvivesRestart(t *testing.T) {
	url, stop, start := testkit.NATS(t)
	addr := strings.TrimPrefix(url, "nats://")
	check := func() {
		t.Helper()
		c, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		line, err := bufio.NewReader(c).ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "INFO ") {
			t.Fatalf("greeting %q: %v", line, err)
		}
	}
	check()
	stop()
	start()
	check()
}
