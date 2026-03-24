package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/avitamin/gopherspass/migrations"
	_ "github.com/lib/pq"
)

const defaultPingTimeout = 5 * time.Second

type Store struct {
	db *sql.DB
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

	return &Store{db: db}, nil
}

func ApplyMigrations(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("apply migrations: nil db")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("apply migrations: begin tx: %w", err)
	}

	if _, err := tx.ExecContext(ctx, migrations.Init001SQL); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("apply migrations: exec init migration: %w", err)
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
