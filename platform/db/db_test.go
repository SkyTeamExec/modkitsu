package db_test

import (
	"context"
	"net"
	"testing"
	"testing/fstest"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

func migration(sql string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- +goose Up\n" + sql)}
}

func TestMigrate(t *testing.T) {
	ctx := context.Background()
	url := testkit.Postgres(t)
	good := fstest.MapFS{"00001_init.sql": migration("CREATE TABLE things (id int);")}
	for range 2 {
		if err := db.Migrate(ctx, url, good); err != nil {
			t.Fatal(err)
		}
	}

	bad := fstest.MapFS{
		"00001_init.sql": good["00001_init.sql"],
		"00002_bad.sql":  migration("CREATE TABLE half (id int);\nSELECT * FROM missing;"),
	}
	if err := db.Migrate(ctx, url, bad); err == nil {
		t.Fatal("broken migration must fail")
	}

	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var things, half bool
	err = pool.QueryRow(ctx, "SELECT to_regclass('things') IS NOT NULL, to_regclass('half') IS NOT NULL").Scan(&things, &half)
	if err != nil {
		t.Fatal(err)
	}
	if !things || half {
		t.Fatalf("things=%v half=%v, want true false", things, half)
	}
	if got := pool.Config().MaxConns; got != 10 {
		t.Fatalf("MaxConns = %d, want 10", got)
	}
}

func TestOpenDeadAddress(t *testing.T) {
	// A listener that never answers, so Open has to give up on its own.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	start := time.Now()
	pool, err := db.Open(context.Background(), "postgres://u:p@"+ln.Addr().String()+"/db?sslmode=disable")
	if err == nil {
		pool.Close()
		t.Fatal("want error")
	}
	if d := time.Since(start); d > 6*time.Second {
		t.Fatalf("took %v", d)
	}
}
