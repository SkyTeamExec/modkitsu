package testkit

import (
	"context"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Role is the runtime role AsRole makes.
const Role = "app"

// AsRole creates the role of a running service next to the owner and returns the
// database URL with it. Grant it with DATABASE_RUNTIME_ROLE on migration.
func AsRole(t *testing.T, owner string) string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "CREATE ROLE "+Role+" LOGIN PASSWORD 'app'"); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(owner)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(Role, "app")
	return u.String()
}
