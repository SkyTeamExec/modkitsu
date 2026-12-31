// Package config reads service configuration from environment variables.
package config

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"time"
)

// Config is the configuration shared by all services.
type Config struct {
	ServiceName, HTTPAddr, DatabaseURL, NATSURL, OTLPEndpoint string
	GRPCAddr                                                  string // only for services that serve gRPC
	// DatabaseRole is the role serve runs as; migrate, run as the owner, grants to it.
	DatabaseRole    string
	ShutdownTimeout time.Duration
}

// Load reads the environment. The error names every missing required variable.
func Load(service string, database bool) (Config, error) {
	c := Config{
		ServiceName:     service,
		HTTPAddr:        cmp.Or(os.Getenv("HTTP_ADDR"), ":8080"),
		GRPCAddr:        cmp.Or(os.Getenv("GRPC_ADDR"), ":9090"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		NATSURL:         os.Getenv("NATS_URL"),
		DatabaseRole:    os.Getenv("DATABASE_RUNTIME_ROLE"),
		OTLPEndpoint:    os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		ShutdownTimeout: 15 * time.Second,
	}
	var missing []string
	if database && c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if c.NATSURL == "" {
		missing = append(missing, "NATS_URL")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	if s := os.Getenv("SHUTDOWN_TIMEOUT"); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT: invalid duration %q", s)
		}
		c.ShutdownTimeout = d
	}
	return c, nil
}
