package server

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

const defaultTestPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable"

func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := createIsolatedTestDSN(t)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		t.Fatalf("db.PingContext() error = %v", err)
	}

	return db
}

func createIsolatedTestDSN(t *testing.T) string {
	t.Helper()

	adminDSN := testPostgresDSN()
	adminDB, err := sql.Open("postgres", adminDSN)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := adminDB.PingContext(ctx); err != nil {
		_ = adminDB.Close()
		t.Fatalf("db.PingContext() error = %v", err)
	}

	databaseName := fmt.Sprintf("gopherspass_server_%d", time.Now().UnixNano())
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE "+databaseName); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create database: %v", err)
	}

	t.Cleanup(func() {
		defer adminDB.Close()

		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()

		if _, err := adminDB.ExecContext(cleanupCtx, `
SELECT pg_terminate_backend(pid)
FROM pg_stat_activity
WHERE datname = $1 AND pid <> pg_backend_pid()
`, databaseName); err != nil {
			t.Fatalf("terminate test database connections: %v", err)
		}

		if _, err := adminDB.ExecContext(cleanupCtx, "DROP DATABASE "+databaseName); err != nil {
			t.Fatalf("drop test database: %v", err)
		}
	})

	parsedDSN, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	parsedDSN.Path = "/" + databaseName
	return parsedDSN.String()
}

func testPostgresDSN() string {
	if dsn := os.Getenv("GOPHERSPASS_TEST_POSTGRES_DSN"); dsn != "" {
		return dsn
	}

	return defaultTestPostgresDSN
}
