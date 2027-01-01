package main

import (
	"strings"
	"testing"
)

// Anybody may ask whether the relays are up, and learns nothing of the machines.
func TestStatus(t *testing.T) {
	a := start(t)
	a.open(t)
	a.want(t, newAdmin(), "POST", "/v1/admin/fleet/relays", `{"name":"secret-box","address":"relay.example.net:25560"}`, 201, "")
	r := a.want(t, nil, "GET", "/v1/status", "", 200, "")
	if !strings.Contains(r.Raw, `{"country":"","online":false}`) || strings.Contains(r.Raw, "secret") || strings.Contains(r.Raw, "example") {
		t.Fatalf("status: %s", r.Raw)
	}
}
