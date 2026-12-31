// Package testkit starts real dependencies in Docker for tests.
package testkit

import (
	"context"
	"math/rand/v2"
	"net"
	"net/netip"
	"strconv"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func run(t *testing.T, image string, opts ...testcontainers.ContainerCustomizer) *testcontainers.DockerContainer {
	t.Helper()
	c, err := testcontainers.Run(context.Background(), image, opts...)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start %s: %v", image, err)
	}
	return c
}

// Postgres returns the URL of a fresh database.
func Postgres(t *testing.T) string {
	t.Helper()
	c := run(t, "postgres:18-alpine",
		testcontainers.WithExposedPorts("5432/tcp"),
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": "test"}),
		// The first "ready" comes from the temporary init server.
		testcontainers.WithWaitStrategy(wait.ForAll(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		)),
	)
	addr, err := c.PortEndpoint(context.Background(), "5432/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	return "postgres://postgres:test@" + addr + "/postgres?sslmode=disable"
}

// NATS returns a JetStream server whose URL stays the same across stop and start.
func NATS(t *testing.T) (url string, stop, start func()) {
	t.Helper()
	// Docker picks a new random port on restart, so bind a fixed one. It is below those that the
	// system and Docker give out (from 32768): one of these may be taken before the container starts.
	port := 0
	for port == 0 {
		p := 20000 + rand.IntN(12000)
		if ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p)); err == nil {
			_ = ln.Close()
			port = p
		}
	}

	c := run(t, "nats:2.15-alpine",
		testcontainers.WithExposedPorts("4222/tcp"),
		testcontainers.WithCmd("-js", "-sd", "/data"),
		testcontainers.WithHostConfigModifier(func(h *container.HostConfig) {
			h.PortBindings = network.PortMap{network.MustParsePort("4222/tcp"): {{
				HostIP:   netip.MustParseAddr("127.0.0.1"),
				HostPort: strconv.Itoa(port),
			}}}
		}),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("4222/tcp")),
	)
	stop = func() {
		t.Helper()
		if err := c.Stop(context.Background(), nil); err != nil {
			t.Fatalf("stop nats: %v", err)
		}
	}
	start = func() {
		t.Helper()
		if err := c.Start(context.Background()); err != nil {
			t.Fatalf("start nats: %v", err)
		}
	}
	return "nats://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), stop, start
}

// Redis returns the URL of a fresh server and a function that stops it.
func Redis(t *testing.T) (url string, stop func()) {
	t.Helper()
	c := run(t, "redis:8-alpine",
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")),
	)
	addr, err := c.PortEndpoint(context.Background(), "6379/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	return "redis://" + addr, func() {
		t.Helper()
		if err := c.Stop(context.Background(), nil); err != nil {
			t.Fatalf("stop redis: %v", err)
		}
	}
}
