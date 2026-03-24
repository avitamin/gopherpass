package server

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"
)

const defaultTestPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable"
const integrationEnvFlag = "GOPHERSPASS_RUN_INTEGRATION"

func TestApplyMigrationsRejectsNilDB(t *testing.T) {
	t.Parallel()

	err := ApplyMigrations(context.Background(), nil)
	if err == nil {
		t.Fatal("ApplyMigrations() error = nil, want error")
	}
}

func TestIntegrationApplyMigrations(t *testing.T) {
	if os.Getenv(integrationEnvFlag) != "1" {
		t.Skipf("set %s=1 to run integration tests", integrationEnvFlag)
	}

	dsn := os.Getenv("GOPHERSPASS_TEST_POSTGRES_DSN")
	if dsn == "" {
		dsn = defaultTestPostgresDSN
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("db.PingContext() error = %v", err)
	}

	if err := dropBootstrapTables(ctx, db); err != nil {
		t.Fatalf("dropBootstrapTables() error = %v", err)
	}

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() error = %v", err)
	}

	assertTableExists(t, ctx, db, "users")
	assertTableExists(t, ctx, db, "sessions")
	assertTableExists(t, ctx, db, "items")
	assertIndexedColumns(t, ctx, db, "users", "(username)")
	assertIndexedColumns(t, ctx, db, "sessions", "(token)")
	assertIndexedColumns(t, ctx, db, "items", "(user_id, id)")

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() second run error = %v", err)
	}
}

func dropBootstrapTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
DROP TABLE IF EXISTS items;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
`)
	return err
}

func assertTableExists(t *testing.T, ctx context.Context, db *sql.DB, table string) {
	t.Helper()

	var exists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1)`,
		table,
	).Scan(&exists); err != nil {
		t.Fatalf("query table %q existence error = %v", table, err)
	}

	if !exists {
		t.Fatalf("table %q does not exist", table)
	}
}

func assertIndexedColumns(t *testing.T, ctx context.Context, db *sql.DB, table, columns string) {
	t.Helper()

	var exists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM pg_indexes
			WHERE schemaname = 'public'
				AND tablename = $1
				AND indexdef ILIKE '%' || $2 || '%'
		)`,
		table,
		columns,
	).Scan(&exists); err != nil {
		t.Fatalf("query index for table %q columns %q error = %v", table, columns, err)
	}

	if !exists {
		t.Fatalf("index for table %q columns %q does not exist", table, columns)
	}
}

func TestOpenStoreRejectsEmptyDSN(t *testing.T) {
	t.Parallel()

	store, err := OpenStore(context.Background(), "")
	if err == nil {
		t.Fatal("OpenStore() error = nil, want error")
	}

	if store != nil {
		t.Fatalf("OpenStore() store = %#v, want nil", store)
	}

	if !strings.Contains(err.Error(), "empty dsn") {
		t.Fatalf("OpenStore() error = %q, want mention of empty dsn", err)
	}
}
