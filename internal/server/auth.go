package server

import (
	"errors"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

var (
	ErrUsernameTaken      = errors.New("username already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrEmptyUsername      = errors.New("username is empty")
)

type User struct {
	ID                 string
	Username           string
	PasswordHash       string
	PasswordSalt       string
	EncryptionMetadata domain.EncryptionMetadata
	CreatedAt          time.Time
}

type Session struct {
	Token     string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}
