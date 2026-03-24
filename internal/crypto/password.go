package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	passwordSaltSize = 16
	passwordKeySize  = 32
	argonTime        = 3
	argonMemory      = 64 * 1024
	argonThreads     = 4
)

var (
	ErrEmptyPassword = errors.New("password is empty")
	ErrInvalidHash   = errors.New("invalid hash")
	ErrInvalidSalt   = errors.New("invalid salt")
)

func HashPassword(password string) (hash string, salt string, err error) {
	if password == "" {
		return "", "", ErrEmptyPassword
	}

	saltBytes := make([]byte, passwordSaltSize)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", "", fmt.Errorf("generate salt: %w", err)
	}

	hashBytes := deriveArgon2IDKey(passwordPurposeAuthentication, password, saltBytes)

	return encodeBase64(hashBytes), encodeBase64(saltBytes), nil
}

func VerifyPassword(password, expectedHash, encodedSalt string) (bool, error) {
	if password == "" {
		return false, ErrEmptyPassword
	}

	saltBytes, err := decodeSalt(encodedSalt)
	if err != nil {
		return false, err
	}

	expectedHashBytes, err := decodeHash(expectedHash)
	if err != nil {
		return false, err
	}

	actualHashBytes := deriveArgon2IDKey(passwordPurposeAuthentication, password, saltBytes)

	return subtle.ConstantTimeCompare(actualHashBytes, expectedHashBytes) == 1, nil
}

func DeriveKey(password string, encodedSalt string) ([]byte, error) {
	if password == "" {
		return nil, ErrEmptyPassword
	}

	saltBytes, err := decodeSalt(encodedSalt)
	if err != nil {
		return nil, err
	}

	key := deriveArgon2IDKey(passwordPurposeEncryption, password, saltBytes)
	return key, nil
}

const (
	passwordPurposeAuthentication = "gopherspass/auth"
	passwordPurposeEncryption     = "gopherspass/encryption"
)

func deriveArgon2IDKey(purpose, password string, salt []byte) []byte {
	scopedSalt := make([]byte, 0, len(purpose)+1+len(salt))
	scopedSalt = append(scopedSalt, purpose...)
	scopedSalt = append(scopedSalt, ':')
	scopedSalt = append(scopedSalt, salt...)

	return argon2.IDKey([]byte(password), scopedSalt, argonTime, argonMemory, argonThreads, passwordKeySize)
}

func decodeHash(encodedHash string) ([]byte, error) {
	hashBytes, err := base64.RawStdEncoding.DecodeString(encodedHash)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidHash, err)
	}

	if len(hashBytes) != passwordKeySize {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidHash, len(hashBytes))
	}

	return hashBytes, nil
}

func decodeSalt(encodedSalt string) ([]byte, error) {
	saltBytes, err := base64.RawStdEncoding.DecodeString(encodedSalt)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSalt, err)
	}

	if len(saltBytes) != passwordSaltSize {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidSalt, len(saltBytes))
	}

	return saltBytes, nil
}

func encodeBase64(src []byte) string {
	return base64.RawStdEncoding.EncodeToString(src)
}
