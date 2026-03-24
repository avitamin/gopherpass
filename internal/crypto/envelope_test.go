package crypto

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"
)

func TestEncryptEnvelopeDecryptEnvelopeRoundTrip(t *testing.T) {
	t.Parallel()

	key := []byte("0123456789abcdef0123456789abcdef")
	plaintext := []byte(`{"title":"github","login":"alice@example.com","password":"secret"}`)

	ciphertext, nonce, err := EncryptEnvelope(plaintext, key)
	if err != nil {
		t.Fatalf("EncryptEnvelope() error = %v", err)
	}

	decrypted, err := DecryptEnvelope(ciphertext, nonce, key)
	if err != nil {
		t.Fatalf("DecryptEnvelope() error = %v", err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("DecryptEnvelope() = %q, want %q", decrypted, plaintext)
	}
}

func TestDecryptEnvelopeRejectsWrongKeyAndTamperedCiphertext(t *testing.T) {
	t.Parallel()

	key := []byte("0123456789abcdef0123456789abcdef")
	wrongKey := []byte("fedcba9876543210fedcba9876543210")
	plaintext := []byte(`{"content":"some private text"}`)

	ciphertext, nonce, err := EncryptEnvelope(plaintext, key)
	if err != nil {
		t.Fatalf("EncryptEnvelope() error = %v", err)
	}

	if _, err := DecryptEnvelope(ciphertext, nonce, wrongKey); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("DecryptEnvelope() wrong key error = %v, want ErrDecryptFailed", err)
	}

	ciphertextBytes, err := base64.RawStdEncoding.DecodeString(ciphertext)
	if err != nil {
		t.Fatalf("decode ciphertext: %v", err)
	}

	ciphertextBytes[len(ciphertextBytes)-1] ^= 0x01

	tamperedCiphertext := encodeBase64(ciphertextBytes)
	if _, err := DecryptEnvelope(tamperedCiphertext, nonce, key); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("DecryptEnvelope() tampered ciphertext error = %v, want ErrDecryptFailed", err)
	}
}

func TestDecryptEnvelopeAcceptsPaddedBase64(t *testing.T) {
	t.Parallel()

	key := []byte("0123456789abcdef0123456789abcdef")
	plaintext := []byte(`{"title":"ssh key","filename":"id_ed25519"}`)

	ciphertext, nonce, err := EncryptEnvelope(plaintext, key)
	if err != nil {
		t.Fatalf("EncryptEnvelope() error = %v", err)
	}

	ciphertextBytes, err := base64.RawStdEncoding.DecodeString(ciphertext)
	if err != nil {
		t.Fatalf("decode ciphertext: %v", err)
	}

	nonceBytes, err := base64.RawStdEncoding.DecodeString(nonce)
	if err != nil {
		t.Fatalf("decode nonce: %v", err)
	}

	paddedCiphertext := base64.StdEncoding.EncodeToString(ciphertextBytes)
	paddedNonce := base64.StdEncoding.EncodeToString(nonceBytes)

	decrypted, err := DecryptEnvelope(paddedCiphertext, paddedNonce, key)
	if err != nil {
		t.Fatalf("DecryptEnvelope() error = %v", err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("DecryptEnvelope() = %q, want %q", decrypted, plaintext)
	}
}

func TestDecryptEnvelopeRejectsMalformedCiphertext(t *testing.T) {
	t.Parallel()

	key := []byte("0123456789abcdef0123456789abcdef")
	nonce, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce() error = %v", err)
	}

	if _, err := DecryptEnvelope("%%%not-base64%%%", nonce, key); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("DecryptEnvelope() malformed ciphertext error = %v, want ErrInvalidCiphertext", err)
	}
}

func TestDecryptEnvelopeRejectsInvalidNonceLength(t *testing.T) {
	t.Parallel()

	key := []byte("0123456789abcdef0123456789abcdef")
	ciphertext := encodeBase64([]byte("ciphertext"))
	shortNonce := encodeBase64([]byte("short"))

	if _, err := DecryptEnvelope(ciphertext, shortNonce, key); !errors.Is(err, ErrInvalidNonce) {
		t.Fatalf("DecryptEnvelope() invalid nonce error = %v, want ErrInvalidNonce", err)
	}
}

func TestEncryptEnvelopeRejectsInvalidKeyLength(t *testing.T) {
	t.Parallel()

	if _, _, err := EncryptEnvelope([]byte("plaintext"), []byte("short-key")); !errors.Is(err, ErrInvalidEncryptionKey) {
		t.Fatalf("EncryptEnvelope() error = %v, want ErrInvalidEncryptionKey", err)
	}
}

func TestGenerateNonceProducesXChaCha20Poly1305Nonce(t *testing.T) {
	t.Parallel()

	nonce1, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce() first call error = %v", err)
	}

	nonce2, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce() second call error = %v", err)
	}

	nonceBytes1, err := base64.RawStdEncoding.DecodeString(nonce1)
	if err != nil {
		t.Fatalf("decode nonce1: %v", err)
	}

	nonceBytes2, err := base64.RawStdEncoding.DecodeString(nonce2)
	if err != nil {
		t.Fatalf("decode nonce2: %v", err)
	}

	if len(nonceBytes1) != chacha20poly1305.NonceSizeX {
		t.Fatalf("nonce1 length = %d, want %d", len(nonceBytes1), chacha20poly1305.NonceSizeX)
	}

	if len(nonceBytes2) != chacha20poly1305.NonceSizeX {
		t.Fatalf("nonce2 length = %d, want %d", len(nonceBytes2), chacha20poly1305.NonceSizeX)
	}

	if bytes.Equal(nonceBytes1, nonceBytes2) {
		t.Fatal("GenerateNonce() returned identical nonces on consecutive calls")
	}
}
