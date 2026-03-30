package crypto

import "testing"

func BenchmarkHashPassword(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		if _, _, err := HashPassword("correct horse battery staple"); err != nil {
			b.Fatalf("HashPassword() error = %v", err)
		}
	}
}

func BenchmarkVerifyPassword(b *testing.B) {
	b.ReportAllocs()

	hash, salt, err := HashPassword("correct horse battery staple")
	if err != nil {
		b.Fatalf("HashPassword() setup error = %v", err)
	}

	for b.Loop() {
		ok, err := VerifyPassword("correct horse battery staple", hash, salt)
		if err != nil {
			b.Fatalf("VerifyPassword() error = %v", err)
		}
		if !ok {
			b.Fatal("VerifyPassword() = false, want true")
		}
	}
}

func BenchmarkDeriveKey(b *testing.B) {
	b.ReportAllocs()

	salt := encodeBase64([]byte("0123456789abcdef"))

	for b.Loop() {
		key, err := DeriveKey("correct horse battery staple", salt)
		if err != nil {
			b.Fatalf("DeriveKey() error = %v", err)
		}
		if len(key) != passwordKeySize {
			b.Fatalf("DeriveKey() length = %d, want %d", len(key), passwordKeySize)
		}
	}
}

func BenchmarkEncryptEnvelope(b *testing.B) {
	b.ReportAllocs()

	key := []byte("0123456789abcdef0123456789abcdef")
	plaintext := []byte(`{"title":"github","login":"alice@example.com","password":"secret","notes":"rotated every 30 days"}`)
	b.SetBytes(int64(len(plaintext)))

	for b.Loop() {
		ciphertext, nonce, err := EncryptEnvelope(plaintext, key)
		if err != nil {
			b.Fatalf("EncryptEnvelope() error = %v", err)
		}
		if ciphertext == "" || nonce == "" {
			b.Fatal("EncryptEnvelope() returned empty ciphertext or nonce")
		}
	}
}

func BenchmarkDecryptEnvelope(b *testing.B) {
	b.ReportAllocs()

	key := []byte("0123456789abcdef0123456789abcdef")
	plaintext := []byte(`{"title":"github","login":"alice@example.com","password":"secret","notes":"rotated every 30 days"}`)
	ciphertext, nonce, err := EncryptEnvelope(plaintext, key)
	if err != nil {
		b.Fatalf("EncryptEnvelope() setup error = %v", err)
	}
	b.SetBytes(int64(len(plaintext)))

	for b.Loop() {
		decrypted, err := DecryptEnvelope(ciphertext, nonce, key)
		if err != nil {
			b.Fatalf("DecryptEnvelope() error = %v", err)
		}
		if len(decrypted) != len(plaintext) {
			b.Fatalf("DecryptEnvelope() length = %d, want %d", len(decrypted), len(plaintext))
		}
	}
}
