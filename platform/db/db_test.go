package db_test

import (
	"context"
	"net"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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

// serve must not start with a role that could rewrite history.
func TestCheckRuntime(t *testing.T) {
	ctx := context.Background()
	owner := testkit.Postgres(t)
	runtime := testkit.AsRole(t, owner)
	pool := func(url string) *pgxpool.Pool {
		p, err := db.Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p
	}
	o := pool(owner)
	// Also without any append-only table: the owner can still change the schema.
	if _, err := o.Exec(ctx, "CREATE TABLE plain (id int)"); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckRuntime(ctx, o); err == nil {
		t.Error("the owner of a plain table passed")
	}
	for _, sql := range []string{
		"CREATE TABLE log (id int)", "CREATE TABLE goose_db_version (id int)",
		"CREATE FUNCTION no() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''no''; END'",
		"CREATE TRIGGER t BEFORE TRUNCATE ON log FOR EACH STATEMENT EXECUTE FUNCTION no()",
	} {
		if _, err := o.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.CheckRuntime(ctx, o); err == nil {
		t.Error("the owner passed")
	}
	// Twice, as a second deploy does.
	for range 2 {
		if err := db.Grant(ctx, owner, testkit.Role); err != nil {
			t.Fatal(err)
		}
	}
	app := pool(runtime)
	if err := db.CheckRuntime(ctx, app); err != nil {
		t.Errorf("the runtime role: %v", err)
	}
	if _, err := app.Exec(ctx, "INSERT INTO log VALUES (1)"); err != nil {
		t.Error(err)
	}
	if _, err := app.Exec(ctx, "SELECT * FROM goose_db_version"); err == nil {
		t.Error("the runtime role reads the migration history")
	}
	if _, err := o.Exec(ctx, "GRANT UPDATE ON log TO "+testkit.Role); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckRuntime(ctx, app); err == nil {
		t.Error("a role that may update the log passed")
	}
}
