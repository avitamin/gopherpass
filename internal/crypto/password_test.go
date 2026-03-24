package crypto

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"testing"
)

func TestHashPasswordAndVerifyPassword(t *testing.T) {
	t.Parallel()

	hash, salt, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	ok, err := VerifyPassword("correct horse battery staple", hash, salt)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}

	if !ok {
		t.Fatal("VerifyPassword() = false, want true")
	}
}

func TestVerifyPasswordRejectsInvalidPassword(t *testing.T) {
	t.Parallel()

	hash, salt, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	ok, err := VerifyPassword("wrong password", hash, salt)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}

	if ok {
		t.Fatal("VerifyPassword() = true, want false")
	}
}

func TestDeriveKeyIsDeterministic(t *testing.T) {
	t.Parallel()

	salt := encodeBase64([]byte("0123456789abcdef"))

	key1, err := DeriveKey("correct horse battery staple", salt)
	if err != nil {
		t.Fatalf("DeriveKey() first call error = %v", err)
	}

	key2, err := DeriveKey("correct horse battery staple", salt)
	if err != nil {
		t.Fatalf("DeriveKey() second call error = %v", err)
	}

	if subtle.ConstantTimeCompare(key1, key2) != 1 {
		t.Fatal("DeriveKey() returned different keys for the same password and salt")
	}
}

func TestDeriveKeyIsSeparatedFromPasswordHash(t *testing.T) {
	t.Parallel()

	hash, salt, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	hashBytes, err := base64.RawStdEncoding.DecodeString(hash)
	if err != nil {
		t.Fatalf("decode hash: %v", err)
	}

	key, err := DeriveKey("correct horse battery staple", salt)
	if err != nil {
		t.Fatalf("DeriveKey() error = %v", err)
	}

	if subtle.ConstantTimeCompare(hashBytes, key) == 1 {
		t.Fatal("DeriveKey() must not return the stored password hash material")
	}
}

func TestVerifyPasswordRejectsMalformedStoredHash(t *testing.T) {
	t.Parallel()

	_, salt, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	malformedHash := encodeBase64([]byte("too-short"))

	ok, err := VerifyPassword("correct horse battery staple", malformedHash, salt)
	if !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("VerifyPassword() error = %v, want ErrInvalidHash", err)
	}

	if ok {
		t.Fatal("VerifyPassword() = true, want false for malformed hash")
	}
}
