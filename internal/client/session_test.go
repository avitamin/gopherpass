package client

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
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
		Token:     "opaque-session-token",
		ServerURL: "https://vault.example.test",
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

	var raw map[string]string
	data, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if len(raw) != 2 {
		t.Fatalf("session file keys = %d, want 2", len(raw))
	}
	if raw["token"] != want.Token {
		t.Fatalf("token = %q, want %q", raw["token"], want.Token)
	}
	if raw["server_url"] != want.ServerURL {
		t.Fatalf("server_url = %q, want %q", raw["server_url"], want.ServerURL)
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
