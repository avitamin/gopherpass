package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

var (
	ErrInvalidItem     = errors.New("invalid item")
	ErrItemNotFound    = errors.New("item not found")
	ErrVersionConflict = errors.New("item version conflict")
)

type Item struct {
	ID         string
	UserID     string
	Type       string
	Ciphertext string
	Nonce      string
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type itemMutationStatus string

const (
	itemMutationStatusUpdated         itemMutationStatus = "updated"
	itemMutationStatusDeleted         itemMutationStatus = "deleted"
	itemMutationStatusVersionConflict itemMutationStatus = "version_conflict"
	itemMutationStatusNotFound        itemMutationStatus = "not_found"
)

func (s *Store) CreateItem(ctx context.Context, userID string, req domain.CreateItemRequest) (*Item, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("create item: nil store")
	}

	userID = strings.TrimSpace(userID)
	itemType := strings.TrimSpace(req.Type)
	if err := validateItemEnvelope(userID, itemType, req.Ciphertext, req.Nonce); err != nil {
		return nil, err
	}

	itemID, err := newPrefixedID("itm")
	if err != nil {
		return nil, fmt.Errorf("create item: generate item id: %w", err)
	}

	now := s.timeNow()
	item := &Item{
		ID:         itemID,
		UserID:     userID,
		Type:       itemType,
		Ciphertext: req.Ciphertext,
		Nonce:      req.Nonce,
		Version:    1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	err = s.db.QueryRowContext(
		ctx,
		`INSERT INTO items (id, user_id, type, ciphertext, nonce, version, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id, user_id, type, ciphertext, nonce, version, created_at, updated_at`,
		item.ID,
		item.UserID,
		item.Type,
		item.Ciphertext,
		item.Nonce,
		item.Version,
		item.CreatedAt,
		item.UpdatedAt,
	).Scan(
		&item.ID,
		&item.UserID,
		&item.Type,
		&item.Ciphertext,
		&item.Nonce,
		&item.Version,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create item: insert item: %w", err)
	}

	return item, nil
}

func (s *Store) ListItems(ctx context.Context, userID string) ([]domain.ItemSummary, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("list items: nil store")
	}

	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, ErrInvalidItem
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, type, version, updated_at
		 FROM items
		 WHERE user_id = $1
		 ORDER BY updated_at DESC, id ASC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list items: query items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ItemSummary, 0)
	for rows.Next() {
		var item domain.ItemSummary
		if err := rows.Scan(&item.ID, &item.Type, &item.Version, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("list items: scan item: %w", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list items: iterate items: %w", err)
	}

	return items, nil
}

func (s *Store) GetItem(ctx context.Context, userID, itemID string) (*Item, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("get item: nil store")
	}

	userID = strings.TrimSpace(userID)
	itemID = strings.TrimSpace(itemID)
	if userID == "" || itemID == "" {
		return nil, ErrInvalidItem
	}

	item, err := s.selectItem(ctx, userID, itemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrItemNotFound
		}

		return nil, fmt.Errorf("get item: %w", err)
	}

	return item, nil
}

func (s *Store) UpdateItem(ctx context.Context, userID, itemID string, req domain.UpdateItemRequest) (*Item, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("update item: nil store")
	}

	userID = strings.TrimSpace(userID)
	itemID = strings.TrimSpace(itemID)
	itemType := strings.TrimSpace(req.Type)
	if userID == "" || itemID == "" || req.Version < 1 {
		return nil, ErrInvalidItem
	}
	if err := validateItemEnvelope(userID, itemType, req.Ciphertext, req.Nonce); err != nil {
		return nil, err
	}

	status, item, err := s.updateItemAtomically(ctx, userID, itemID, itemType, req.Ciphertext, req.Nonce, req.Version)
	if err != nil {
		return nil, err
	}

	switch status {
	case itemMutationStatusUpdated:
		return item, nil
	case itemMutationStatusVersionConflict:
		return nil, ErrVersionConflict
	case itemMutationStatusNotFound:
		return nil, ErrItemNotFound
	default:
		return nil, fmt.Errorf("update item: unexpected mutation status %q", status)
	}
}

func (s *Store) DeleteItem(ctx context.Context, userID, itemID string, version int64) error {
	if s == nil || s.db == nil {
		return errors.New("delete item: nil store")
	}

	userID = strings.TrimSpace(userID)
	itemID = strings.TrimSpace(itemID)
	if userID == "" || itemID == "" || version < 1 {
		return ErrInvalidItem
	}

	status, err := s.deleteItemAtomically(ctx, userID, itemID, version)
	if err != nil {
		return err
	}

	switch status {
	case itemMutationStatusDeleted:
		return nil
	case itemMutationStatusVersionConflict:
		return ErrVersionConflict
	case itemMutationStatusNotFound:
		return ErrItemNotFound
	default:
		return fmt.Errorf("delete item: unexpected mutation status %q", status)
	}
}

func (s *Store) selectItem(ctx context.Context, userID, itemID string) (*Item, error) {
	item := &Item{}
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, type, ciphertext, nonce, version, created_at, updated_at
		 FROM items
		 WHERE id = $1 AND user_id = $2`,
		itemID,
		userID,
	).Scan(
		&item.ID,
		&item.UserID,
		&item.Type,
		&item.Ciphertext,
		&item.Nonce,
		&item.Version,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return item, nil
}

func validateItemEnvelope(userID, itemType, ciphertext, nonce string) error {
	if userID == "" || itemType == "" || strings.TrimSpace(ciphertext) == "" || strings.TrimSpace(nonce) == "" {
		return ErrInvalidItem
	}

	switch itemType {
	case domain.ItemTypeLoginPassword, domain.ItemTypeText, domain.ItemTypeBinary, domain.ItemTypeCard:
		return nil
	default:
		return ErrInvalidItem
	}
}

func (s *Store) updateItemAtomically(ctx context.Context, userID, itemID, itemType, ciphertext, nonce string, version int64) (itemMutationStatus, *Item, error) {
	var (
		status          itemMutationStatus
		idValue         sql.NullString
		userIDValue     sql.NullString
		typeValue       sql.NullString
		ciphertextValue sql.NullString
		nonceValue      sql.NullString
		versionValue    sql.NullInt64
		createdAtValue  sql.NullTime
		updatedAtValue  sql.NullTime
	)

	err := s.db.QueryRowContext(
		ctx,
		`WITH existing AS (
			SELECT 1
			FROM items
			WHERE id = $5 AND user_id = $6
		),
		updated AS (
			UPDATE items
			SET type = $1,
			    ciphertext = $2,
			    nonce = $3,
			    version = version + 1,
			    updated_at = $4
			WHERE id = $5 AND user_id = $6 AND version = $7
			RETURNING id, user_id, type, ciphertext, nonce, version, created_at, updated_at
		)
		SELECT
			CASE
				WHEN EXISTS (SELECT 1 FROM updated) THEN 'updated'
				WHEN EXISTS (SELECT 1 FROM existing) THEN 'version_conflict'
				ELSE 'not_found'
			END AS status,
			(SELECT id FROM updated),
			(SELECT user_id FROM updated),
			(SELECT type FROM updated),
			(SELECT ciphertext FROM updated),
			(SELECT nonce FROM updated),
			(SELECT version FROM updated),
			(SELECT created_at FROM updated),
			(SELECT updated_at FROM updated)`,
		itemType,
		ciphertext,
		nonce,
		s.timeNow(),
		itemID,
		userID,
		version,
	).Scan(
		&status,
		&idValue,
		&userIDValue,
		&typeValue,
		&ciphertextValue,
		&nonceValue,
		&versionValue,
		&createdAtValue,
		&updatedAtValue,
	)
	if err != nil {
		return "", nil, fmt.Errorf("update item: update item atomically: %w", err)
	}

	if status != itemMutationStatusUpdated {
		return status, nil, nil
	}

	item, err := itemFromNullableFields(idValue, userIDValue, typeValue, ciphertextValue, nonceValue, versionValue, createdAtValue, updatedAtValue)
	if err != nil {
		return "", nil, fmt.Errorf("update item: %w", err)
	}

	return status, item, nil
}

func (s *Store) deleteItemAtomically(ctx context.Context, userID, itemID string, version int64) (itemMutationStatus, error) {
	var status itemMutationStatus
	err := s.db.QueryRowContext(
		ctx,
		`WITH existing AS (
			SELECT 1
			FROM items
			WHERE id = $1 AND user_id = $2
		),
		deleted AS (
			DELETE FROM items
			WHERE id = $1 AND user_id = $2 AND version = $3
			RETURNING 1
		)
		SELECT
			CASE
				WHEN EXISTS (SELECT 1 FROM deleted) THEN 'deleted'
				WHEN EXISTS (SELECT 1 FROM existing) THEN 'version_conflict'
				ELSE 'not_found'
			END AS status`,
		itemID,
		userID,
		version,
	).Scan(&status)
	if err != nil {
		return "", fmt.Errorf("delete item: delete item atomically: %w", err)
	}

	return status, nil
}

func itemFromNullableFields(
	idValue sql.NullString,
	userIDValue sql.NullString,
	typeValue sql.NullString,
	ciphertextValue sql.NullString,
	nonceValue sql.NullString,
	versionValue sql.NullInt64,
	createdAtValue sql.NullTime,
	updatedAtValue sql.NullTime,
) (*Item, error) {
	if !idValue.Valid || !userIDValue.Valid || !typeValue.Valid || !ciphertextValue.Valid || !nonceValue.Valid || !versionValue.Valid || !createdAtValue.Valid || !updatedAtValue.Valid {
		return nil, errors.New("updated item row is incomplete")
	}

	return &Item{
		ID:         idValue.String,
		UserID:     userIDValue.String,
		Type:       typeValue.String,
		Ciphertext: ciphertextValue.String,
		Nonce:      nonceValue.String,
		Version:    versionValue.Int64,
		CreatedAt:  createdAtValue.Time,
		UpdatedAt:  updatedAtValue.Time,
	}, nil
}
