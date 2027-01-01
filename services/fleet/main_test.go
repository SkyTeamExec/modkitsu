package main

import "testing"

// The migrate command builds the service from no settings but the database's.
func TestMigrateNeedsNoIdentity(t *testing.T) {
	t.Setenv("GRPC_TLS_CERT", "")
	t.Setenv("GRPC_TLS_KEY", "")
	t.Setenv("GRPC_TLS_CA", "")
	if _, err := newService(settings{}); err != nil {
		t.Fatal(err)
	}
}
