package crypto

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"
)

var (
	ErrInvalidEncryptionKey = errors.New("invalid encryption key")
	ErrInvalidCiphertext    = errors.New("invalid ciphertext")
	ErrInvalidNonce         = errors.New("invalid nonce")
	ErrDecryptFailed        = errors.New("decrypt failed")
)

func EncryptEnvelope(plaintext, key []byte) (ciphertext string, nonce string, err error) {
	aead, err := newEnvelopeAEAD(key)
	if err != nil {
		return "", "", err
	}

	nonceBytes, err := generateEnvelopeNonce()
	if err != nil {
		return "", "", err
	}

	ciphertextBytes := aead.Seal(nil, nonceBytes, plaintext, nil)
	return encodeBase64(ciphertextBytes), encodeBase64(nonceBytes), nil
}

func DecryptEnvelope(encodedCiphertext, encodedNonce string, key []byte) ([]byte, error) {
	aead, err := newEnvelopeAEAD(key)
	if err != nil {
		return nil, err
	}

	ciphertextBytes, err := decodeEnvelopeCiphertext(encodedCiphertext)
	if err != nil {
		return nil, err
	}

	nonceBytes, err := decodeEnvelopeNonce(encodedNonce)
	if err != nil {
		return nil, err
	}

	plaintext, err := aead.Open(nil, nonceBytes, ciphertextBytes, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptFailed, err)
	}

	return plaintext, nil
}

func GenerateNonce() (string, error) {
	nonceBytes, err := generateEnvelopeNonce()
	if err != nil {
		return "", err
	}

	return encodeBase64(nonceBytes), nil
}

func newEnvelopeAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != chacha20poly1305.KeySize {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidEncryptionKey, len(key))
	}

	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("create xchacha20poly1305: %w", err)
	}

	return aead, nil
}

func generateEnvelopeNonce() ([]byte, error) {
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}

	return nonce, nil
}

func decodeEnvelopeCiphertext(encodedCiphertext string) ([]byte, error) {
	ciphertextBytes, err := decodeEnvelopeBase64(encodedCiphertext)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidCiphertext, err)
	}

	return ciphertextBytes, nil
}

func decodeEnvelopeNonce(encodedNonce string) ([]byte, error) {
	nonceBytes, err := decodeEnvelopeBase64(encodedNonce)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidNonce, err)
	}

	if len(nonceBytes) != chacha20poly1305.NonceSizeX {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidNonce, len(nonceBytes))
	}

	return nonceBytes, nil
}

func decodeEnvelopeBase64(src string) ([]byte, error) {
	decoded, err := base64.RawStdEncoding.DecodeString(src)
	if err == nil {
		return decoded, nil
	}

	return base64.StdEncoding.DecodeString(src)
}
