package testkit

import (
	"context"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// ClickHouse returns the URL of the HTTP interface of a fresh server, with the
// database "modkitsu" for the user "test" with the password "test". Keep the
// version equal to deploy/compose.yaml.
func ClickHouse(t *testing.T) string {
	t.Helper()
	c := run(t, "clickhouse/clickhouse-server:26.8.76.5",
		testcontainers.WithExposedPorts("8123/tcp"),
		testcontainers.WithEnv(map[string]string{"CLICKHOUSE_DB": "modkitsu", "CLICKHOUSE_USER": "test", "CLICKHOUSE_PASSWORD": "test"}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/ping").WithPort("8123/tcp")),
	)
	addr, err := c.PortEndpoint(context.Background(), "8123/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	return addr
}
