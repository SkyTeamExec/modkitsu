package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadMissing(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("NATS_URL", "")
	_, err := Load("ping", true)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "NATS_URL") {
		t.Fatalf("err = %v, want both DATABASE_URL and NATS_URL named", err)
	}
}

func TestLoadDefaultsAndOverrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("NATS_URL", "nats://x")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("GRPC_ADDR", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	got, err := Load("ping", true)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{ServiceName: "ping", HTTPAddr: ":8080", DatabaseURL: "postgres://x", NATSURL: "nats://x", GRPCAddr: ":9090", ShutdownTimeout: 15 * time.Second}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	t.Setenv("HTTP_ADDR", ":9")
	t.Setenv("SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://otel:4318")
	got, err = Load("ping", true)
	if err != nil || got.HTTPAddr != ":9" || got.ShutdownTimeout != 3*time.Second || got.OTLPEndpoint != "http://otel:4318" {
		t.Fatalf("got %+v, %v", got, err)
	}

	t.Setenv("SHUTDOWN_TIMEOUT", "soon")
	if _, err := Load("ping", true); err == nil {
		t.Fatal("want error for bad SHUTDOWN_TIMEOUT")
	}
}
