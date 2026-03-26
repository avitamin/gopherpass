package server

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	appcrypto "github.com/avitamin/gopherspass/internal/crypto"
	"github.com/avitamin/gopherspass/internal/domain"
)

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
	assertColumnExists(t, ctx, db, "users", "encryption_salt")
	assertColumnNotNullable(t, ctx, db, "users", "encryption_salt")

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() second run error = %v", err)
	}
}

func TestIntegrationApplyMigrationsBackfillsLegacyUsersEncryptionSalt(t *testing.T) {
	t.Parallel()

	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetLegacyUsersSchema(t, ctx, db)

	legacyPassword := "legacy correct horse battery staple"
	legacyHash, legacySalt, err := appcrypto.HashPassword(legacyPassword)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	_, err = db.ExecContext(
		ctx,
		`INSERT INTO users (id, username, password_hash, password_salt, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		"usr_legacy",
		"legacy-alice",
		[]byte(legacyHash),
		[]byte(legacySalt),
		time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("insert legacy user error = %v", err)
	}

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() upgrade path error = %v", err)
	}

	assertColumnExists(t, ctx, db, "users", "encryption_salt")
	assertColumnNotNullable(t, ctx, db, "users", "encryption_salt")

	var backfilledSalt []byte
	if err := db.QueryRowContext(
		ctx,
		`SELECT encryption_salt FROM users WHERE username = $1`,
		"legacy-alice",
	).Scan(&backfilledSalt); err != nil {
		t.Fatalf("query backfilled encryption salt error = %v", err)
	}
	if len(backfilledSalt) == 0 || strings.TrimSpace(string(backfilledSalt)) == "" {
		t.Fatal("backfilled encryption_salt is empty, want random per-user metadata")
	}

	store := newStore(db)

	authenticatedUser, err := store.AuthenticateUser(ctx, "legacy-alice", legacyPassword)
	if err != nil {
		t.Fatalf("AuthenticateUser() legacy user error = %v", err)
	}
	if authenticatedUser.EncryptionMetadata.Salt != string(backfilledSalt) {
		t.Fatalf("AuthenticateUser() encryption metadata = %+v, want backfilled salt %q", authenticatedUser.EncryptionMetadata, string(backfilledSalt))
	}

	createdUser, err := store.CreateUser(ctx, "post-upgrade-user", "another secure password")
	if err != nil {
		t.Fatalf("CreateUser() post-upgrade user error = %v", err)
	}
	if strings.TrimSpace(createdUser.EncryptionMetadata.Salt) == "" {
		t.Fatal("CreateUser() encryption metadata salt is empty after upgrade")
	}
	if createdUser.EncryptionMetadata.Salt == string(backfilledSalt) {
		t.Fatal("CreateUser() encryption metadata salt unexpectedly matches backfilled legacy salt")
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
	if user.EncryptionMetadata.Version != domain.EncryptionMetadataVersionV1 || user.EncryptionMetadata.Salt == "" {
		t.Fatalf("CreateUser() encryption metadata = %+v, want supported metadata", user.EncryptionMetadata)
	}

	authenticatedUser, err := store.AuthenticateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("AuthenticateUser() error = %v", err)
	}

	if authenticatedUser.ID != user.ID {
		t.Fatalf("AuthenticateUser() user ID = %q, want %q", authenticatedUser.ID, user.ID)
	}
	if authenticatedUser.EncryptionMetadata != user.EncryptionMetadata {
		t.Fatalf("AuthenticateUser() encryption metadata = %+v, want %+v", authenticatedUser.EncryptionMetadata, user.EncryptionMetadata)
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

func TestIntegrationSessionTokensPersistAsDigests(t *testing.T) {
	t.Parallel()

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

	sessionDigest := sessionTokenDigest(session.Token)

	var rawExists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token = $1)`,
		session.Token,
	).Scan(&rawExists); err != nil {
		t.Fatalf("query raw session token existence error = %v", err)
	}
	if rawExists {
		t.Fatal("raw session token is stored in the database, want digest-only persistence")
	}

	var storedDigest string
	if err := db.QueryRowContext(
		ctx,
		`SELECT token FROM sessions WHERE token = $1`,
		sessionDigest,
	).Scan(&storedDigest); err != nil {
		t.Fatalf("query stored session digest error = %v", err)
	}
	if storedDigest != sessionDigest {
		t.Fatalf("stored session token = %q, want digest %q", storedDigest, sessionDigest)
	}

	fetchedSession, err := store.GetSession(ctx, session.Token)
	if err != nil {
		t.Fatalf("GetSession() error = %v", err)
	}
	if fetchedSession.Token != session.Token {
		t.Fatalf("GetSession() token = %q, want %q", fetchedSession.Token, session.Token)
	}
	if fetchedSession.UserID != user.ID {
		t.Fatalf("GetSession() user ID = %q, want %q", fetchedSession.UserID, user.ID)
	}

	if err := store.DeleteSession(ctx, session.Token); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}

	var digestExists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token = $1)`,
		sessionDigest,
	).Scan(&digestExists); err != nil {
		t.Fatalf("query digest session token existence error = %v", err)
	}
	if digestExists {
		t.Fatal("digest session token still exists after delete, want it removed")
	}
}

func TestIntegrationApplyMigrationsBackfillsLegacySessionTokens(t *testing.T) {
	t.Parallel()

	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetLegacyAuthSchema(t, ctx, db)

	legacyPassword := "legacy correct horse battery staple"
	legacyHash, legacySalt, err := appcrypto.HashPassword(legacyPassword)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	_, err = db.ExecContext(
		ctx,
		`INSERT INTO users (id, username, password_hash, password_salt, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		"usr_legacy",
		"legacy-alice",
		[]byte(legacyHash),
		[]byte(legacySalt),
		time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("insert legacy user error = %v", err)
	}

	legacyToken := "legacy-session-token-value"
	now := time.Now().UTC()
	_, err = db.ExecContext(
		ctx,
		`INSERT INTO sessions (token, user_id, created_at, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		legacyToken,
		"usr_legacy",
		now.Add(-1*time.Hour),
		now.Add(24*time.Hour),
	)
	if err != nil {
		t.Fatalf("insert legacy session error = %v", err)
	}

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() upgrade path error = %v", err)
	}

	legacyDigest := sessionTokenDigest(legacyToken)
	var storedToken string
	if err := db.QueryRowContext(
		ctx,
		`SELECT token FROM sessions WHERE user_id = $1`,
		"usr_legacy",
	).Scan(&storedToken); err != nil {
		t.Fatalf("query migrated session token error = %v", err)
	}
	if storedToken != legacyDigest {
		t.Fatalf("migrated session token = %q, want digest %q", storedToken, legacyDigest)
	}

	var rawExists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token = $1)`,
		legacyToken,
	).Scan(&rawExists); err != nil {
		t.Fatalf("query raw session token existence error = %v", err)
	}
	if rawExists {
		t.Fatal("raw session token is still stored in the database, want digest-only persistence")
	}

	store := newStore(db)
	fetchedSession, err := store.GetSession(ctx, legacyToken)
	if err != nil {
		t.Fatalf("GetSession() error = %v", err)
	}
	if fetchedSession.Token != legacyToken {
		t.Fatalf("GetSession() token = %q, want %q", fetchedSession.Token, legacyToken)
	}
	if err := store.DeleteSession(ctx, legacyToken); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}

	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token = $1)`,
		legacyDigest,
	).Scan(&rawExists); err != nil {
		t.Fatalf("query digest session token existence error = %v", err)
	}
	if rawExists {
		t.Fatal("migrated digest session token still exists after delete, want it removed")
	}
}

func TestIntegrationAuthGeneratesDistinctEncryptionKeys(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)

	firstUser, err := store.CreateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() first user error = %v", err)
	}

	secondUser, err := store.CreateUser(ctx, "bob", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() second user error = %v", err)
	}

	if firstUser.EncryptionMetadata.Salt == secondUser.EncryptionMetadata.Salt {
		t.Fatalf("encryption salts = (%q, %q), want distinct values", firstUser.EncryptionMetadata.Salt, secondUser.EncryptionMetadata.Salt)
	}

	firstKey, err := appcrypto.DeriveKey("correct horse battery staple", firstUser.EncryptionMetadata.Salt)
	if err != nil {
		t.Fatalf("DeriveKey() first user error = %v", err)
	}
	secondKey, err := appcrypto.DeriveKey("correct horse battery staple", secondUser.EncryptionMetadata.Salt)
	if err != nil {
		t.Fatalf("DeriveKey() second user error = %v", err)
	}

	if string(firstKey) == string(secondKey) {
		t.Fatal("derived keys are equal for distinct user salts, want different keys")
	}

	reloadedFirstUser, err := store.AuthenticateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("AuthenticateUser() first user error = %v", err)
	}
	if reloadedFirstUser.EncryptionMetadata != firstUser.EncryptionMetadata {
		t.Fatalf("AuthenticateUser() first user metadata = %+v, want %+v", reloadedFirstUser.EncryptionMetadata, firstUser.EncryptionMetadata)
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

func TestIntegrationItemCreateListGet(t *testing.T) {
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

	firstTime := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return firstTime }

	firstItem, err := store.CreateItem(ctx, user.ID, domain.CreateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-1",
		Nonce:      "nonce-1",
	})
	if err != nil {
		t.Fatalf("CreateItem() first item error = %v", err)
	}

	secondTime := firstTime.Add(time.Minute)
	store.now = func() time.Time { return secondTime }

	secondItem, err := store.CreateItem(ctx, user.ID, domain.CreateItemRequest{
		Type:       domain.ItemTypeLoginPassword,
		Ciphertext: "ciphertext-2",
		Nonce:      "nonce-2",
	})
	if err != nil {
		t.Fatalf("CreateItem() second item error = %v", err)
	}

	if firstItem.Version != 1 || secondItem.Version != 1 {
		t.Fatalf("CreateItem() versions = (%d, %d), want both 1", firstItem.Version, secondItem.Version)
	}

	if firstItem.UserID != user.ID || secondItem.UserID != user.ID {
		t.Fatalf("CreateItem() user IDs = (%q, %q), want both %q", firstItem.UserID, secondItem.UserID, user.ID)
	}

	items, err := store.ListItems(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListItems() error = %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("ListItems() len = %d, want 2", len(items))
	}

	if items[0].ID != secondItem.ID || items[1].ID != firstItem.ID {
		t.Fatalf("ListItems() order = (%q, %q), want (%q, %q)", items[0].ID, items[1].ID, secondItem.ID, firstItem.ID)
	}

	gotItem, err := store.GetItem(ctx, user.ID, firstItem.ID)
	if err != nil {
		t.Fatalf("GetItem() error = %v", err)
	}

	if gotItem.Type != firstItem.Type || gotItem.Ciphertext != firstItem.Ciphertext || gotItem.Nonce != firstItem.Nonce {
		t.Fatalf("GetItem() returned %+v, want stored envelope fields preserved", gotItem)
	}

	if !gotItem.CreatedAt.Equal(firstItem.CreatedAt) || !gotItem.UpdatedAt.Equal(firstItem.UpdatedAt) {
		t.Fatalf("GetItem() timestamps = (%v, %v), want (%v, %v)", gotItem.CreatedAt, gotItem.UpdatedAt, firstItem.CreatedAt, firstItem.UpdatedAt)
	}
}

func TestIntegrationItemStaleUpdateAndDelete(t *testing.T) {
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
	store.now = func() time.Time { return baseTime }

	item, err := store.CreateItem(ctx, user.ID, domain.CreateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-1",
		Nonce:      "nonce-1",
	})
	if err != nil {
		t.Fatalf("CreateItem() error = %v", err)
	}

	store.now = func() time.Time { return baseTime.Add(time.Minute) }

	updatedItem, err := store.UpdateItem(ctx, user.ID, item.ID, domain.UpdateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-2",
		Nonce:      "nonce-2",
		Version:    item.Version,
	})
	if err != nil {
		t.Fatalf("UpdateItem() error = %v", err)
	}

	if updatedItem.Version != item.Version+1 {
		t.Fatalf("UpdateItem() version = %d, want %d", updatedItem.Version, item.Version+1)
	}

	_, err = store.UpdateItem(ctx, user.ID, item.ID, domain.UpdateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-3",
		Nonce:      "nonce-3",
		Version:    item.Version,
	})
	if err != ErrVersionConflict {
		t.Fatalf("stale UpdateItem() error = %v, want %v", err, ErrVersionConflict)
	}

	err = store.DeleteItem(ctx, user.ID, item.ID, item.Version)
	if err != ErrVersionConflict {
		t.Fatalf("stale DeleteItem() error = %v, want %v", err, ErrVersionConflict)
	}

	gotItem, err := store.GetItem(ctx, user.ID, item.ID)
	if err != nil {
		t.Fatalf("GetItem() after stale delete error = %v", err)
	}

	if gotItem.Version != updatedItem.Version {
		t.Fatalf("GetItem() version after stale delete = %d, want %d", gotItem.Version, updatedItem.Version)
	}

	if err := store.DeleteItem(ctx, user.ID, item.ID, updatedItem.Version); err != nil {
		t.Fatalf("DeleteItem() with current version error = %v", err)
	}

	_, err = store.GetItem(ctx, user.ID, item.ID)
	if err != ErrItemNotFound {
		t.Fatalf("GetItem() after DeleteItem error = %v, want %v", err, ErrItemNotFound)
	}
}

func TestIntegrationItemConcurrentDeleteKeepsVersionConflict(t *testing.T) {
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

	t.Run("update", func(t *testing.T) {
		item := mustCreateItemForConflictTest(t, ctx, store, user.ID)
		err := runConcurrentDeleteConflictScenario(ctx, db, item.ID, user.ID, func(runCtx context.Context) error {
			_, err := store.UpdateItem(runCtx, user.ID, item.ID, domain.UpdateItemRequest{
				Type:       domain.ItemTypeText,
				Ciphertext: "ciphertext-updated",
				Nonce:      "nonce-updated",
				Version:    item.Version,
			})
			return err
		})
		if err != ErrVersionConflict {
			t.Fatalf("UpdateItem() error = %v, want %v", err, ErrVersionConflict)
		}
	})

	t.Run("delete", func(t *testing.T) {
		item := mustCreateItemForConflictTest(t, ctx, store, user.ID)
		err := runConcurrentDeleteConflictScenario(ctx, db, item.ID, user.ID, func(runCtx context.Context) error {
			return store.DeleteItem(runCtx, user.ID, item.ID, item.Version)
		})
		if err != ErrVersionConflict {
			t.Fatalf("DeleteItem() error = %v, want %v", err, ErrVersionConflict)
		}
	})
}

func TestIntegrationItemOwnerIsolation(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resetIntegrationSchema(t, ctx, db)

	store := newStore(db)
	owner, err := store.CreateUser(ctx, "alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() owner error = %v", err)
	}

	otherUser, err := store.CreateUser(ctx, "bob", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateUser() other user error = %v", err)
	}

	item, err := store.CreateItem(ctx, owner.ID, domain.CreateItemRequest{
		Type:       domain.ItemTypeCard,
		Ciphertext: "ciphertext-owner",
		Nonce:      "nonce-owner",
	})
	if err != nil {
		t.Fatalf("CreateItem() owner item error = %v", err)
	}

	otherItems, err := store.ListItems(ctx, otherUser.ID)
	if err != nil {
		t.Fatalf("ListItems() other user error = %v", err)
	}

	if len(otherItems) != 0 {
		t.Fatalf("ListItems() other user len = %d, want 0", len(otherItems))
	}

	_, err = store.GetItem(ctx, otherUser.ID, item.ID)
	if err != ErrItemNotFound {
		t.Fatalf("GetItem() other user error = %v, want %v", err, ErrItemNotFound)
	}

	_, err = store.UpdateItem(ctx, otherUser.ID, item.ID, domain.UpdateItemRequest{
		Type:       domain.ItemTypeCard,
		Ciphertext: "ciphertext-other",
		Nonce:      "nonce-other",
		Version:    item.Version,
	})
	if err != ErrItemNotFound {
		t.Fatalf("UpdateItem() other user error = %v, want %v", err, ErrItemNotFound)
	}

	err = store.DeleteItem(ctx, otherUser.ID, item.ID, item.Version)
	if err != ErrItemNotFound {
		t.Fatalf("DeleteItem() other user error = %v, want %v", err, ErrItemNotFound)
	}

	ownerItem, err := store.GetItem(ctx, owner.ID, item.ID)
	if err != nil {
		t.Fatalf("GetItem() owner after isolation checks error = %v", err)
	}

	if ownerItem.Ciphertext != item.Ciphertext {
		t.Fatalf("GetItem() owner ciphertext = %q, want %q", ownerItem.Ciphertext, item.Ciphertext)
	}
}

func mustCreateItemForConflictTest(t *testing.T, ctx context.Context, store *Store, userID string) *Item {
	t.Helper()

	item, err := store.CreateItem(ctx, userID, domain.CreateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-1",
		Nonce:      "nonce-1",
	})
	if err != nil {
		t.Fatalf("CreateItem() error = %v", err)
	}

	return item
}

func runConcurrentDeleteConflictScenario(ctx context.Context, db *sql.DB, itemID, userID string, mutate func(context.Context) error) error {
	lockTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer lockTx.Rollback()

	var lockedID string
	if err := lockTx.QueryRowContext(
		ctx,
		`SELECT id
		 FROM items
		 WHERE id = $1 AND user_id = $2
		 FOR UPDATE`,
		itemID,
		userID,
	).Scan(&lockedID); err != nil {
		return err
	}

	errCh := make(chan error, 1)
	go func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		errCh <- mutate(runCtx)
	}()

	time.Sleep(100 * time.Millisecond)

	if _, err := lockTx.ExecContext(ctx, `DELETE FROM items WHERE id = $1 AND user_id = $2`, itemID, userID); err != nil {
		return err
	}

	if err := lockTx.Commit(); err != nil {
		return err
	}

	return <-errCh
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

func resetIntegrationSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()

	if err := ApplyMigrations(ctx, db); err != nil {
		t.Fatalf("ApplyMigrations() error = %v", err)
	}
}

func resetLegacyUsersSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()

	if _, err := db.ExecContext(ctx, `DROP SCHEMA public CASCADE`); err != nil {
		t.Fatalf("drop schema error = %v", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA public`); err != nil {
		t.Fatalf("create schema error = %v", err)
	}
	if _, err := db.ExecContext(
		ctx,
		`CREATE TABLE users (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash BYTEA NOT NULL,
			password_salt BYTEA NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
	); err != nil {
		t.Fatalf("create legacy users table error = %v", err)
	}
}

func resetLegacyAuthSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()

	if _, err := db.ExecContext(ctx, `DROP SCHEMA public CASCADE`); err != nil {
		t.Fatalf("drop schema error = %v", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA public`); err != nil {
		t.Fatalf("create schema error = %v", err)
	}
	if _, err := db.ExecContext(
		ctx,
		`CREATE TABLE users (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash BYTEA NOT NULL,
			password_salt BYTEA NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
	); err != nil {
		t.Fatalf("create legacy users table error = %v", err)
	}
	if _, err := db.ExecContext(
		ctx,
		`CREATE TABLE sessions (
			token TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			expires_at TIMESTAMPTZ NOT NULL
		)`,
	); err != nil {
		t.Fatalf("create legacy sessions table error = %v", err)
	}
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

func assertColumnExists(t *testing.T, ctx context.Context, db *sql.DB, table, column string) {
	t.Helper()

	var exists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM information_schema.columns
			WHERE table_schema = 'public'
				AND table_name = $1
				AND column_name = $2
		)`,
		table,
		column,
	).Scan(&exists); err != nil {
		t.Fatalf("query column %q existence error = %v", column, err)
	}

	if !exists {
		t.Fatalf("column %q does not exist on table %q", column, table)
	}
}

func assertColumnNotNullable(t *testing.T, ctx context.Context, db *sql.DB, table, column string) {
	t.Helper()

	var isNullable string
	if err := db.QueryRowContext(
		ctx,
		`SELECT is_nullable
		 FROM information_schema.columns
		 WHERE table_schema = 'public'
		   AND table_name = $1
		   AND column_name = $2`,
		table,
		column,
	).Scan(&isNullable); err != nil {
		t.Fatalf("query column %q nullability error = %v", column, err)
	}

	if isNullable != "NO" {
		t.Fatalf("column %q on table %q is nullable, want NOT NULL", column, table)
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
