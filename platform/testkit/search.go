package testkit

import (
	"context"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// The same versions as deploy/compose.yaml.
const (
	meilisearchImage = "getmeili/meilisearch:v1.60.2"
	qdrantImage      = "qdrant/qdrant:v1.21.0"
)

// MeilisearchKey is the master key of the test server.
const MeilisearchKey = "test-only-master-key-0123456789"

func endpoint(t *testing.T, c *testcontainers.DockerContainer, port string) string {
	t.Helper()
	url, err := c.PortEndpoint(context.Background(), port, "http")
	if err != nil {
		t.Fatal(err)
	}
	return url
}

// Meilisearch returns the URL of a fresh server and a function that stops it.
func Meilisearch(t *testing.T) (url string, stop func()) {
	t.Helper()
	c := run(t, meilisearchImage,
		testcontainers.WithExposedPorts("7700/tcp"),
		testcontainers.WithEnv(map[string]string{"MEILI_MASTER_KEY": MeilisearchKey, "MEILI_NO_ANALYTICS": "true"}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/health").WithPort("7700/tcp")),
	)
	return endpoint(t, c, "7700/tcp"), stopper(t, c)
}

// Qdrant returns the URL of a fresh server and a function that stops it.
func Qdrant(t *testing.T) (url string, stop func()) {
	t.Helper()
	c := run(t, qdrantImage,
		testcontainers.WithExposedPorts("6333/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/readyz").WithPort("6333/tcp")),
	)
	return endpoint(t, c, "6333/tcp"), stopper(t, c)
}

func stopper(t *testing.T, c *testcontainers.DockerContainer) func() {
	return func() {
		t.Helper()
		if err := c.Stop(context.Background(), nil); err != nil {
			t.Fatalf("stop container: %v", err)
		}
	}
}
