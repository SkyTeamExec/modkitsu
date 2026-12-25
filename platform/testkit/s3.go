package testkit

import (
	"context"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Credentials of the throwaway S3 server.
const (
	S3AccessKey = "test-only-key"
	S3SecretKey = "test-only-secret"
)

// S3 returns the URL of a fresh S3-compatible server (RustFS) without buckets.
func S3(t *testing.T) string {
	t.Helper()
	c := run(t, "rustfs/rustfs:1.1.0",
		testcontainers.WithExposedPorts("9000/tcp"),
		testcontainers.WithEnv(map[string]string{"RUSTFS_ACCESS_KEY": S3AccessKey, "RUSTFS_SECRET_KEY": S3SecretKey}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/health").WithPort("9000/tcp")),
	)
	addr, err := c.PortEndpoint(context.Background(), "9000/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	return addr
}
