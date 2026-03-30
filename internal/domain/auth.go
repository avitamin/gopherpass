package domain

import "time"

const EncryptionMetadataVersionV1 = 1

type HealthResponse struct {
	Status string `json:"status"`
}

type EncryptionMetadata struct {
	Version int    `json:"version"`
	Salt    string `json:"salt"`
}

type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RegisterResponse struct {
	UserID             string             `json:"user_id"`
	EncryptionMetadata EncryptionMetadata `json:"encryption_metadata"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token              string             `json:"token"`
	ExpiresAt          time.Time          `json:"expires_at"`
	EncryptionMetadata EncryptionMetadata `json:"encryption_metadata"`
}
