package svctest

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppendOnly fails unless exactly the tables in want are append only and the
// runtime role of pool can neither rewrite them nor lift their protection.
func AppendOnly(t *testing.T, pool *pgxpool.Pool, want ...string) {
	t.Helper()
	ctx := context.Background()
	rows, _ := pool.Query(ctx, `SELECT DISTINCT c.relname::text FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
		WHERE NOT t.tgisinternal AND t.tgtype & 32 <> 0 ORDER BY 1`)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Fatalf("append-only tables = %v, %v; want %v", got, err, want)
	}
	var trigger string
	for _, table := range got {
		if err := pool.QueryRow(ctx, "SELECT tgname FROM pg_trigger WHERE tgrelid = $1::regclass AND NOT tgisinternal LIMIT 1", table).Scan(&trigger); err != nil {
			t.Fatal(err)
		}
		for _, sql := range []string{
			"UPDATE " + table + " SET id = id", "DELETE FROM " + table, "TRUNCATE " + table + " CASCADE",
			"DROP TRIGGER " + trigger + " ON " + table, "ALTER TABLE " + table + " DISABLE TRIGGER ALL",
			"DROP TABLE " + table + " CASCADE", "SET session_replication_role = replica",
		} {
			var refused *pgconn.PgError
			if _, err := pool.Exec(ctx, sql); !errors.As(err, &refused) || refused.Code != "42501" {
				t.Errorf("%s as the runtime role: %v, want permission denied", sql, err)
			}
		}
		if _, err := pool.Exec(ctx, "SELECT * FROM "+table+" LIMIT 1"); err != nil {
			t.Errorf("the runtime role cannot read %s: %v", table, err)
		}
	}
}
