package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// appendOnly is true for a table c (pg_class) that refuses TRUNCATE by trigger:
// the audit logs, the ledger and the moderation decisions.
const appendOnly = `EXISTS (SELECT 1 FROM pg_trigger t WHERE t.tgrelid = c.oid AND NOT t.tgisinternal AND t.tgtype & 32 <> 0)`

// Grant gives role what a running service needs in this database: reading and
// writing rows, only reading and inserting in append-only tables, and nothing
// about the schema. It is one statement, so role never holds more in between.
func Grant(ctx context.Context, url, role string) error {
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = conn.Close() }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("grant: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('modkitsu.role', $1, true)", role); err != nil {
		return fmt.Errorf("grant: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DO $$
DECLARE
  r text := current_setting('modkitsu.role');
  tab record;
BEGIN
  EXECUTE format('GRANT USAGE ON SCHEMA public TO %I', r);
  EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', r);
  EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', r);
  FOR tab IN SELECT c.oid::regclass AS name FROM pg_class c WHERE c.relnamespace = 'public'::regnamespace AND `+appendOnly+` LOOP
    EXECUTE format('REVOKE UPDATE, DELETE ON %s FROM %I', tab.name, r);
  END LOOP;
  IF to_regclass('public.goose_db_version') IS NOT NULL THEN
    EXECUTE format('REVOKE ALL ON public.goose_db_version FROM %I', r);
  END IF;
END $$`); err != nil {
		return fmt.Errorf("grant to %s: %w", role, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("grant: %w", err)
	}
	return nil
}

// CheckRuntime fails if the role of pool owns a table, and so can change the schema
// and drop triggers, or may change rows in an append-only one. A service given the
// migration role must not start.
func CheckRuntime(ctx context.Context, pool *pgxpool.Pool) error {
	var tables *string
	if err := pool.QueryRow(ctx, `SELECT string_agg(c.relname, ', ' ORDER BY c.relname) FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p') AND (pg_has_role(c.relowner, 'MEMBER')
			OR (`+appendOnly+` AND has_table_privilege(c.oid, 'UPDATE, DELETE, TRUNCATE')))`).Scan(&tables); err != nil {
		return fmt.Errorf("check database role: %w", err)
	}
	if tables != nil {
		return fmt.Errorf("DATABASE_URL has a role that owns or can rewrite %s: serve needs the runtime role, not the owner", *tables)
	}
	return nil
}
