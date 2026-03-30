package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	appcrypto "github.com/avitamin/gopherspass/internal/crypto"
	"github.com/avitamin/gopherspass/internal/domain"
	"github.com/avitamin/gopherspass/migrations"
	"github.com/lib/pq"
	_ "github.com/lib/pq"
)

const (
	defaultPingTimeout     = 5 * time.Second
	defaultSessionTTL      = 24 * time.Hour
	sessionTokenByteSize   = 32
	encryptionSaltByteSize = 16
)

type Store struct {
	db              *sql.DB
	sessionTTL      time.Duration
	now             func() time.Time
	deleteSessionFn func(context.Context, string) error
}

func OpenStore(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, errors.New("open store: empty dsn")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultPingTimeout)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open store: ping database: %w", err)
	}

	if err := ApplyMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return newStore(db), nil
}

func ApplyMigrations(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("apply migrations: nil db")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("apply migrations: begin tx: %w", err)
	}

	if err := applyMigrationStatements(ctx, tx, migrations.Init001SQL, "init migration"); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := applyMigrationStatements(ctx, tx, migrations.UsersEncryptionSalt002SQL, "users encryption salt migration"); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := backfillUsersEncryptionSalt(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := backfillSessionTokenDigests(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("apply migrations: commit tx: %w", err)
	}

	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}

	return s.db.Close()
}

func (s *Store) DB() *sql.DB {
	if s == nil {
		return nil
	}

	return s.db
}

func (s *Store) CreateUser(ctx context.Context, username, password string) (*User, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("create user: nil store")
	}

	username = strings.TrimSpace(username)
	if username == "" {
		return nil, ErrEmptyUsername
	}

	passwordHash, passwordSalt, err := appcrypto.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("create user: hash password: %w", err)
	}
	encryptionSalt, err := generateEncryptionSalt()
	if err != nil {
		return nil, fmt.Errorf("create user: generate encryption salt: %w", err)
	}

	userID, err := newPrefixedID("usr")
	if err != nil {
		return nil, fmt.Errorf("create user: generate user id: %w", err)
	}

	user := &User{
		ID:           userID,
		Username:     username,
		PasswordHash: passwordHash,
		PasswordSalt: passwordSalt,
		EncryptionMetadata: domain.EncryptionMetadata{
			Version: domain.EncryptionMetadataVersionV1,
			Salt:    encryptionSalt,
		},
		CreatedAt: s.timeNow(),
	}

	_, err = s.db.ExecContext(
		ctx,
		`INSERT INTO users (id, username, password_hash, password_salt, encryption_salt, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		user.ID,
		user.Username,
		[]byte(user.PasswordHash),
		[]byte(user.PasswordSalt),
		[]byte(user.EncryptionMetadata.Salt),
		user.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrUsernameTaken
		}

		return nil, fmt.Errorf("create user: insert user: %w", err)
	}

	return user, nil
}

func (s *Store) AuthenticateUser(ctx context.Context, username, password string) (*User, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("authenticate user: nil store")
	}

	username = strings.TrimSpace(username)
	if username == "" {
		return nil, ErrInvalidCredentials
	}

	var user User
	var passwordHash []byte
	var passwordSalt []byte
	var encryptionSalt []byte
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, username, password_hash, password_salt, encryption_salt, created_at
		 FROM users
		 WHERE username = $1`,
		username,
	).Scan(&user.ID, &user.Username, &passwordHash, &passwordSalt, &encryptionSalt, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}

		return nil, fmt.Errorf("authenticate user: select user: %w", err)
	}

	user.PasswordHash = string(passwordHash)
	user.PasswordSalt = string(passwordSalt)
	user.EncryptionMetadata = domain.EncryptionMetadata{
		Version: domain.EncryptionMetadataVersionV1,
		Salt:    string(encryptionSalt),
	}

	ok, err := appcrypto.VerifyPassword(password, user.PasswordHash, user.PasswordSalt)
	if err != nil {
		return nil, fmt.Errorf("authenticate user: verify password: %w", err)
	}
	if !ok {
		return nil, ErrInvalidCredentials
	}

	return &user, nil
}

func (s *Store) CreateSession(ctx context.Context, userID string) (*Session, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("create session: nil store")
	}

	createdAt := s.timeNow()
	expiresAt := createdAt.Add(s.ttl())

	for attempts := 0; attempts < 3; attempts++ {
		token, err := generateOpaqueToken()
		if err != nil {
			return nil, fmt.Errorf("create session: generate token: %w", err)
		}

		session := &Session{
			Token:     token,
			UserID:    userID,
			CreatedAt: createdAt,
			ExpiresAt: expiresAt,
		}

		_, err = s.db.ExecContext(
			ctx,
			`INSERT INTO sessions (token, user_id, created_at, expires_at)
			 VALUES ($1, $2, $3, $4)`,
			sessionTokenDigest(session.Token),
			session.UserID,
			session.CreatedAt,
			session.ExpiresAt,
		)
		if err == nil {
			return session, nil
		}
		if isUniqueViolation(err) {
			continue
		}

		return nil, fmt.Errorf("create session: insert session: %w", err)
	}

	return nil, errors.New("create session: could not generate unique token")
}

func (s *Store) GetSession(ctx context.Context, token string) (*Session, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("get session: nil store")
	}

	if strings.TrimSpace(token) == "" {
		return nil, ErrUnauthorized
	}

	var session Session
	var storedToken string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT token, user_id, created_at, expires_at
		 FROM sessions
		 WHERE token = $1`,
		sessionTokenDigest(token),
	).Scan(&storedToken, &session.UserID, &session.CreatedAt, &session.ExpiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUnauthorized
		}

		return nil, fmt.Errorf("get session: select session: %w", err)
	}

	if !session.ExpiresAt.After(s.timeNow()) {
		_ = s.deleteSession(ctx, token)
		return nil, ErrUnauthorized
	}

	session.Token = token
	return &session, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	if s == nil || s.db == nil {
		return errors.New("delete session: nil store")
	}

	if strings.TrimSpace(token) == "" {
		return nil
	}

	if err := s.deleteSession(ctx, token); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}

func newStore(db *sql.DB) *Store {
	return &Store{
		db:         db,
		sessionTTL: defaultSessionTTL,
		now: func() time.Time {
			return time.Now().UTC()
		},
		deleteSessionFn: func(ctx context.Context, token string) error {
			_, err := db.ExecContext(ctx, `DELETE FROM sessions WHERE token = $1`, sessionTokenDigest(token))
			return err
		},
	}
}

func (s *Store) ttl() time.Duration {
	if s == nil || s.sessionTTL <= 0 {
		return defaultSessionTTL
	}

	return s.sessionTTL
}

func (s *Store) timeNow() time.Time {
	if s == nil || s.now == nil {
		return time.Now().UTC()
	}

	return s.now().UTC()
}

func (s *Store) deleteSession(ctx context.Context, token string) error {
	if s == nil {
		return errors.New("delete session: nil store")
	}
	if s.deleteSessionFn == nil {
		return errors.New("delete session: nil delete function")
	}

	return s.deleteSessionFn(ctx, token)
}

func generateOpaqueToken() (string, error) {
	buf := make([]byte, sessionTokenByteSize)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func newPrefixedID(prefix string) (string, error) {
	buf := make([]byte, 9)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return prefix + "_" + base64.RawURLEncoding.EncodeToString(buf), nil
}

func generateEncryptionSalt() (string, error) {
	buf := make([]byte, encryptionSaltByteSize)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawStdEncoding.EncodeToString(buf), nil
}

func sessionTokenDigest(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func applyMigrationStatements(ctx context.Context, tx *sql.Tx, sqlText, migrationName string) error {
	for _, statement := range splitSQLStatements(sqlText) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply migrations: exec %s statement %q: %w", migrationName, statement, err)
		}
	}

	return nil
}

func backfillUsersEncryptionSalt(ctx context.Context, tx *sql.Tx) error {
	if tx == nil {
		return errors.New("backfill users encryption salt: nil tx")
	}

	rows, err := tx.QueryContext(ctx, `SELECT id FROM users WHERE encryption_salt IS NULL ORDER BY id`)
	if err != nil {
		return fmt.Errorf("apply migrations: query users without encryption salt: %w", err)
	}
	defer rows.Close()

	var userIDs []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return fmt.Errorf("apply migrations: scan user without encryption salt: %w", err)
		}

		userIDs = append(userIDs, userID)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("apply migrations: iterate users without encryption salt: %w", err)
	}

	for _, userID := range userIDs {
		encryptionSalt, err := generateEncryptionSalt()
		if err != nil {
			return fmt.Errorf("apply migrations: generate encryption salt for user %q: %w", userID, err)
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE users SET encryption_salt = $1 WHERE id = $2`,
			[]byte(encryptionSalt),
			userID,
		); err != nil {
			return fmt.Errorf("apply migrations: backfill encryption salt for user %q: %w", userID, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `ALTER TABLE users ALTER COLUMN encryption_salt SET NOT NULL`); err != nil {
		return fmt.Errorf("apply migrations: enforce encryption_salt not null: %w", err)
	}

	return nil
}

func backfillSessionTokenDigests(ctx context.Context, tx *sql.Tx) error {
	if tx == nil {
		return errors.New("backfill session token digests: nil tx")
	}

	rows, err := tx.QueryContext(ctx, `SELECT token FROM sessions WHERE token !~ '^[0-9a-f]{64}$' ORDER BY created_at, token`)
	if err != nil {
		return fmt.Errorf("apply migrations: query sessions with raw tokens: %w", err)
	}
	defer rows.Close()

	var rawTokens []string
	for rows.Next() {
		var rawToken string
		if err := rows.Scan(&rawToken); err != nil {
			return fmt.Errorf("apply migrations: scan raw session token: %w", err)
		}

		rawTokens = append(rawTokens, rawToken)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("apply migrations: iterate raw session tokens: %w", err)
	}

	for _, rawToken := range rawTokens {
		digest := sessionTokenDigest(rawToken)
		result, err := tx.ExecContext(
			ctx,
			`UPDATE sessions SET token = $1 WHERE token = $2`,
			digest,
			rawToken,
		)
		if err != nil {
			return fmt.Errorf("apply migrations: backfill session token digest for token %q: %w", rawToken, err)
		}

		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("apply migrations: check backfilled session token rows for token %q: %w", rawToken, err)
		}
		if rowsAffected != 1 {
			return fmt.Errorf("apply migrations: backfill session token digest for token %q: expected 1 row, got %d", rawToken, rowsAffected)
		}
	}

	return nil
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

func splitSQLStatements(sqlText string) []string {
	parts := strings.Split(sqlText, ";")
	statements := make([]string, 0, len(parts))

	for _, part := range parts {
		statement := strings.TrimSpace(part)
		if statement == "" {
			continue
		}

		statements = append(statements, statement)
	}

	return statements
}
