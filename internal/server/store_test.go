package server

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

const defaultTestPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable"

func TestApplyMigrationsRejectsNilDB(t *testing.T) {
	t.Parallel()

	err := ApplyMigrations(context.Background(), nil)
	if err == nil {
		t.Fatal("ApplyMigrations() error = nil, want error")
	}
}

func TestIntegrationApplyMigrations(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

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

func TestIntegrationAuthRegisterLogin(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)

	user, err := store.CreateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	if !strings.HasPrefix(user.ID, "usr_") {
		t.Fatalf("CreateUser() user ID = %q, want prefix usr_", user.ID)
	}

	authenticatedUser, err := store.AuthenticateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("AuthenticateUser() error = %v", err)
	}

	if authenticatedUser.ID != user.ID {
		t.Fatalf("AuthenticateUser() user ID = %q, want %q", authenticatedUser.ID, user.ID)
	}

	session, err := store.CreateSession(ctx, authenticatedUser.ID)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}

	if session.Token == "" {
		t.Fatal("CreateSession() token is empty")
	}

	if session.ExpiresAt.Sub(session.CreatedAt) != store.ttl() {
		t.Fatalf("CreateSession() TTL = %v, want %v", session.ExpiresAt.Sub(session.CreatedAt), store.ttl())
	}

	storedSession, err := store.GetSession(ctx, session.Token)
	if err != nil {
		t.Fatalf("GetSession() error = %v", err)
	}

	if storedSession.UserID != authenticatedUser.ID {
		t.Fatalf("GetSession() user ID = %q, want %q", storedSession.UserID, authenticatedUser.ID)
	}
}

func TestIntegrationAuthenticateUserRejectsInvalidCredentials(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)

	if _, err := store.CreateUser(ctx, "alice", "correct horse battery staple"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	_, err := store.AuthenticateUser(ctx, "alice", "wrong password")
	if err != ErrInvalidCredentials {
		t.Fatalf("AuthenticateUser() with wrong password error = %v, want %v", err, ErrInvalidCredentials)
	}

	_, err = store.AuthenticateUser(ctx, "unknown-user", "correct horse battery staple")
	if err != ErrInvalidCredentials {
		t.Fatalf("AuthenticateUser() with unknown username error = %v, want %v", err, ErrInvalidCredentials)
	}
}

func TestIntegrationDuplicateUsername(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)

	if _, err := store.CreateUser(ctx, "alice", "correct horse battery staple"); err != nil {
		t.Fatalf("first CreateUser() error = %v", err)
	}

	_, err := store.CreateUser(ctx, "alice", "another secure password")
	if err == nil {
		t.Fatal("second CreateUser() error = nil, want duplicate username error")
	}

	if err != ErrUsernameTaken {
		t.Fatalf("second CreateUser() error = %v, want %v", err, ErrUsernameTaken)
	}
}

func TestIntegrationLogoutAndExpiredSession(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)

	user, err := store.CreateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	session, err := store.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}

	if err := store.DeleteSession(ctx, session.Token); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}

	_, err = store.GetSession(ctx, session.Token)
	if err != ErrUnauthorized {
		t.Fatalf("GetSession() after DeleteSession error = %v, want %v", err, ErrUnauthorized)
	}

	baseTime := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	store.sessionTTL = 5 * time.Minute
	store.now = func() time.Time { return baseTime }

	expiringSession, err := store.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession() for expiration case error = %v", err)
	}

	store.now = func() time.Time { return baseTime.Add(store.sessionTTL) }

	_, err = store.GetSession(ctx, expiringSession.Token)
	if err != ErrUnauthorized {
		t.Fatalf("GetSession() for expired session error = %v, want %v", err, ErrUnauthorized)
	}

	assertSessionMissing(t, ctx, db, expiringSession.Token)
}

func TestGetSessionExpiredSessionReturnsUnauthorizedWhenCleanupFails(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)

	user, err := store.CreateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	baseTime := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	store.sessionTTL = 5 * time.Minute
	store.now = func() time.Time { return baseTime }

	session, err := store.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}

	store.now = func() time.Time { return baseTime.Add(store.sessionTTL) }
	store.deleteSessionFn = func(context.Context, string) error {
		return errors.New("forced cleanup failure")
	}

	_, err = store.GetSession(ctx, session.Token)
	if err != ErrUnauthorized {
		t.Fatalf("GetSession() with expired session and cleanup failure error = %v, want %v", err, ErrUnauthorized)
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

func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("GOPHERSPASS_TEST_POSTGRES_DSN")
	if dsn == "" {
		dsn = defaultTestPostgresDSN
	}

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

func resetIntegrationSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()

	if err := dropProjectTables(ctx, db); err != nil {
		t.Fatalf("dropProjectTables() error = %v", err)
	}

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() error = %v", err)
	}
}

func dropProjectTables(ctx context.Context, db *sql.DB) error {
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

func assertSessionMissing(t *testing.T, ctx context.Context, db *sql.DB, token string) {
	t.Helper()

	var exists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token = $1)`,
		token,
	).Scan(&exists); err != nil {
		t.Fatalf("query session %q existence error = %v", token, err)
	}

	if exists {
		t.Fatalf("session %q still exists, want it deleted", token)
	}
}
