package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	sessionDirName  = "gopherspass"
	sessionFileName = "session.json"
)

var ErrSessionNotFound = errors.New("session not found")

type Session struct {
	Token              string                    `json:"token"`
	ServerURL          string                    `json:"server_url"`
	EncryptionMetadata domain.EncryptionMetadata `json:"encryption_metadata"`
}

type SessionStore struct {
	configDir func() (string, error)
}

func NewSessionStore() *SessionStore {
	return &SessionStore{
		configDir: os.UserConfigDir,
	}
}

func (s *SessionStore) Path() (string, error) {
	if s == nil {
		return "", errors.New("nil session store")
	}
	if s.configDir == nil {
		return "", errors.New("config directory resolver is not set")
	}

	configDir, err := s.configDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	if strings.TrimSpace(configDir) == "" {
		return "", errors.New("config directory is empty")
	}

	return filepath.Join(configDir, sessionDirName, sessionFileName), nil
}

func (s *SessionStore) Read() (*Session, error) {
	path, err := s.Path()
	if err != nil {
		return nil, err
	}

	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("open session file: %w", err)
	}
	defer file.Close()

	var session Session
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&session); err != nil {
		return nil, fmt.Errorf("decode session file: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return nil, errors.New("session file must contain a single JSON object")
		}
		return nil, fmt.Errorf("decode session file: %w", err)
	}

	if err := validateSession(session); err != nil {
		return nil, err
	}

	return &session, nil
}

func (s *SessionStore) Write(session Session) error {
	if err := validateSession(session); err != nil {
		return err
	}

	sessionPath, err := s.Path()
	if err != nil {
		return err
	}

	sessionDir := filepath.Dir(sessionPath)
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		return fmt.Errorf("create session directory: %w", err)
	}
	if err := chmodIfSupported(sessionDir, 0o700); err != nil {
		return fmt.Errorf("set session directory permissions: %w", err)
	}

	file, err := os.CreateTemp(sessionDir, "session-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp session file: %w", err)
	}

	tempPath := file.Name()
	removeTemp := true
	defer func() {
		_ = file.Close()
		if removeTemp {
			_ = os.Remove(tempPath)
		}
	}()

	if err := chmodIfSupported(tempPath, 0o600); err != nil {
		return fmt.Errorf("set temp session file permissions: %w", err)
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(session); err != nil {
		return fmt.Errorf("encode session file: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close temp session file: %w", err)
	}
	if err := os.Rename(tempPath, sessionPath); err != nil {
		return fmt.Errorf("move session file: %w", err)
	}
	if err := chmodIfSupported(sessionPath, 0o600); err != nil {
		return fmt.Errorf("set session file permissions: %w", err)
	}

	removeTemp = false
	return nil
}

func (s *SessionStore) Delete() error {
	sessionPath, err := s.Path()
	if err != nil {
		return err
	}

	if err := os.Remove(sessionPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete session file: %w", err)
	}

	return nil
}

func validateSession(session Session) error {
	if strings.TrimSpace(session.Token) == "" {
		return errors.New("session token is required")
	}
	if strings.TrimSpace(session.ServerURL) == "" {
		return errors.New("session server URL is required")
	}

	return nil
}

func chmodIfSupported(path string, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil
	}

	return os.Chmod(path, mode)
}
