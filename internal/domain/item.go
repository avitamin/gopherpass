package domain

import (
	"slices"
	"time"
)

const (
	ItemTypeLoginPassword = "login_password"
	ItemTypeText          = "text"
	ItemTypeBinary        = "binary"
	ItemTypeCard          = "card"
)

var supportedItemTypes = []string{
	ItemTypeLoginPassword,
	ItemTypeText,
	ItemTypeBinary,
	ItemTypeCard,
}

func ItemTypes() []string {
	return slices.Clone(supportedItemTypes)
}

func IsSupportedItemType(itemType string) bool {
	return slices.Contains(supportedItemTypes, itemType)
}

type CreateItemRequest struct {
	Type       string `json:"type"`
	Ciphertext string `json:"ciphertext"`
	Nonce      string `json:"nonce"`
}

type CreateItemResponse struct {
	ID        string    `json:"id"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ItemSummary struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ListItemsResponse struct {
	Items []ItemSummary `json:"items"`
}

type ItemEnvelope struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Ciphertext string    `json:"ciphertext"`
	Nonce      string    `json:"nonce"`
	Version    int64     `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type UpdateItemRequest struct {
	Type       string `json:"type"`
	Ciphertext string `json:"ciphertext"`
	Nonce      string `json:"nonce"`
	Version    int64  `json:"version"`
}

type UpdateItemResponse struct {
	ID        string    `json:"id"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DeleteItemRequest struct {
	Version int64 `json:"version" form:"version"`
}
