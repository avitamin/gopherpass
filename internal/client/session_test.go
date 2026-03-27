package client

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/avitamin/gopherspass/internal/domain"
)

func TestSessionStoreWriteReadDelete(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	store := &SessionStore{
		configDir: func() (string, error) {
			return configDir, nil
		},
	}

	want := Session{
		Token:              "opaque-session-token",
		ServerURL:          "https://vault.example.test",
		EncryptionMetadata: supportedTestEncryptionMetadata(),
	}

	if err := store.Write(want); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	sessionPath, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}

	if _, err := os.Stat(sessionPath); err != nil {
		t.Fatalf("session file stat error = %v", err)
	}

	var raw map[string]json.RawMessage
	data, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if len(raw) != 3 {
		t.Fatalf("session file keys = %d, want 3", len(raw))
	}
	var token string
	if err := json.Unmarshal(raw["token"], &token); err != nil {
		t.Fatalf("json.Unmarshal(token) error = %v", err)
	}
	if token != want.Token {
		t.Fatalf("token = %q, want %q", token, want.Token)
	}
	var serverURL string
	if err := json.Unmarshal(raw["server_url"], &serverURL); err != nil {
		t.Fatalf("json.Unmarshal(server_url) error = %v", err)
	}
	if serverURL != want.ServerURL {
		t.Fatalf("server_url = %q, want %q", serverURL, want.ServerURL)
	}
	var encryptionMetadata domain.EncryptionMetadata
	if err := json.Unmarshal(raw["encryption_metadata"], &encryptionMetadata); err != nil {
		t.Fatalf("json.Unmarshal(encryption_metadata) error = %v", err)
	}
	if encryptionMetadata != want.EncryptionMetadata {
		t.Fatalf("encryption_metadata = %+v, want %+v", encryptionMetadata, want.EncryptionMetadata)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(sessionPath)
		if err != nil {
			t.Fatalf("os.Stat() error = %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("file mode = %o, want %o", got, 0o600)
		}
	}

	got, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	if *got != want {
		t.Fatalf("session = %+v, want %+v", *got, want)
	}

	if err := store.Delete(); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if _, err := os.Stat(sessionPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("os.Stat() after Delete() error = %v, want not exists", err)
	}
}

func TestSessionStoreReadReturnsNotFoundWhenSessionIsMissing(t *testing.T) {
	t.Parallel()

	store := &SessionStore{
		configDir: func() (string, error) {
			return t.TempDir(), nil
		},
	}

	_, err := store.Read()
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Read() error = %v, want %v", err, ErrSessionNotFound)
	}
}

func TestSessionStoreWriteRejectsIncompleteSession(t *testing.T) {
	t.Parallel()

	store := &SessionStore{
		configDir: func() (string, error) {
			return t.TempDir(), nil
		},
	}

	err := store.Write(Session{ServerURL: "https://vault.example.test"})
	if err == nil {
		t.Fatal("Write() error = nil, want validation error")
	}
}

func TestSessionStorePathUsesUserConfigDir(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	store := &SessionStore{
		configDir: func() (string, error) {
			return configDir, nil
		},
	}

	got, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}

	want := filepath.Join(configDir, sessionDirName, sessionFileName)
	if got != want {
		t.Fatalf("Path() = %q, want %q", got, want)
	}
}

func TestSessionStoreReadRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	store := &SessionStore{
		configDir: func() (string, error) {
			return configDir, nil
		},
	}

	sessionPath, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(sessionPath, []byte(`{"token":"token","server_url":"https://vault.example.test","encryption_metadata":{"version":1,"salt":"c2FsdA=="},"extra":true}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err = store.Read()
	if err == nil {
		t.Fatal("Read() error = nil, want decode error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("Read() error = %q, want unknown field", err)
	}
}

func TestSessionStoreReadRejectsMultipleJSONObjects(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	store := &SessionStore{
		configDir: func() (string, error) {
			return configDir, nil
		},
	}

	sessionPath, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(sessionPath, []byte(`{"token":"token","server_url":"https://vault.example.test","encryption_metadata":{"version":1,"salt":"c2FsdA=="}}{"token":"other"}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err = store.Read()
	if err == nil {
		t.Fatal("Read() error = nil, want decode error")
	}
	if err.Error() != "session file must contain a single JSON object" {
		t.Fatalf("Read() error = %q, want single JSON object message", err)
	}
}
