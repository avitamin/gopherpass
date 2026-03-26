package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

func TestCommandRunnerLoginStoresSession(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/auth/login" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/auth/login")
		}

		var request domain.LoginRequest
		decodeClientRequestJSON(t, r, &request)
		if request.Username != "alice" || request.Password != "secret-password" {
			t.Fatalf("request = %+v", request)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.LoginResponse{
			Token:              "opaque-session-token",
			ExpiresAt:          time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
			EncryptionMetadata: supportedTestEncryptionMetadata(),
		})
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		Version:      "1.0.0",
		BuildDate:    "2026-03-24T10:00:00Z",
		SessionStore: store,
		PasswordReader: func(string) (string, error) {
			return "secret-password", nil
		},
	})

	code := runner.Run([]string{"login", "--server", server.URL, "--username", "alice", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}

	if stdout.String() != "login successful\n" {
		t.Fatalf("stdout = %q, want %q", stdout.String(), "login successful\n")
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}

	session, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if session.Token != "opaque-session-token" {
		t.Fatalf("token = %q, want %q", session.Token, "opaque-session-token")
	}
	if session.ServerURL != server.URL {
		t.Fatalf("server_url = %q, want %q", session.ServerURL, server.URL)
	}
	if session.EncryptionMetadata != supportedTestEncryptionMetadata() {
		t.Fatalf("encryption metadata = %+v, want %+v", session.EncryptionMetadata, supportedTestEncryptionMetadata())
	}
}

func TestCommandRunnerLoginRejectsInsecureTLSWithoutOptIn(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("login request should not be sent when insecure TLS opt-in is missing")
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
		PasswordReader: func(string) (string, error) {
			return "secret-password", nil
		},
	})

	code := runner.Run([]string{"login", "--server", server.URL, "--username", "alice", "--insecure"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != "insecure TLS mode requires explicit opt-in\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), "insecure TLS mode requires explicit opt-in\n")
	}
}

func TestCommandRunnerLogoutRevokesAndDeletesSession(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	var requestCount atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/auth/logout" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/auth/logout")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer opaque-session-token" {
			t.Fatalf("Authorization header = %q, want %q", got, "Bearer opaque-session-token")
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	if err := store.Write(Session{
		Token:     "opaque-session-token",
		ServerURL: server.URL,
	}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"logout", "--server", server.URL + "/", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}

	if stdout.String() != "logout successful\n" {
		t.Fatalf("stdout = %q, want %q", stdout.String(), "logout successful\n")
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
	if got := requestCount.Load(); got != 1 {
		t.Fatalf("logout request count = %d, want 1", got)
	}

	_, err := store.Read()
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Read() error = %v, want %v", err, ErrSessionNotFound)
	}
}

func TestCommandRunnerLogoutRejectsCrossHostOverride(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	var requestCount atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		t.Fatal("logout should not send a request when server override mismatches the active session")
	}))
	t.Cleanup(server.Close)

	if err := store.Write(Session{
		Token:     "opaque-session-token",
		ServerURL: server.URL,
	}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"logout", "--server", "https://evil.example", "--insecure"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if requestCount.Load() != 0 {
		t.Fatalf("logout request count = %d, want 0", requestCount.Load())
	}

	session, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v, want session to remain", err)
	}
	if session.Token != "opaque-session-token" || session.ServerURL != server.URL {
		t.Fatalf("session = %+v, want active session to remain", session)
	}
}

func TestCommandRunnerVersionJSON(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout:    &stdout,
		Stderr:    &stderr,
		Version:   "1.2.3",
		BuildDate: "2026-03-24T10:00:00Z",
	})

	code := runner.Run([]string{"version", "--output", "json"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}

	var payload versionOutput
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload.Version != "1.2.3" || payload.BuildDate != "2026-03-24T10:00:00Z" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestCommandRunnerRegisterJSON(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/auth/register" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/auth/register")
		}

		var request domain.RegisterRequest
		decodeClientRequestJSON(t, r, &request)
		if request.Username != "alice" || request.Password != "secret-password" {
			t.Fatalf("request = %+v", request)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(domain.RegisterResponse{
			UserID:             "usr_123",
			EncryptionMetadata: supportedTestEncryptionMetadata(),
		})
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
		PasswordReader: func(string) (string, error) {
			return "secret-password", nil
		},
	})

	code := runner.Run([]string{"register", "--server", server.URL, "--username", "alice", "--output", "json", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}

	var payload commandStatus
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload.Status != "user registered" || payload.UserID != "usr_123" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestCommandRunnerLoginRejectsUnsupportedEncryptionMetadataVersion(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.LoginResponse{
			Token:              "opaque-session-token",
			ExpiresAt:          time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
			EncryptionMetadata: unsupportedTestEncryptionMetadata(),
		})
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(string) (string, error) {
			return "secret-password", nil
		},
	})

	code := runner.Run([]string{"login", "--server", server.URL, "--username", "alice", "--insecure"})
	if code != exitCodeError {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeError)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\nunsupported encryption metadata version\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\nunsupported encryption metadata version\n")
	}

	_, err := store.Read()
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Read() error = %v, want %v", err, ErrSessionNotFound)
	}
}

func TestCommandRunnerLogoutKeepsSessionWhenServerDoesNotReturn204(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	var requestCount atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer opaque-session-token" {
			t.Fatalf("Authorization header = %q, want %q", got, "Bearer opaque-session-token")
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	t.Cleanup(server.Close)

	if err := store.Write(Session{
		Token:     "opaque-session-token",
		ServerURL: server.URL,
	}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"logout", "--insecure"})
	if code == exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want non-success, stderr = %q", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\n200 OK\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n200 OK\n")
	}
	if requestCount.Load() != 1 {
		t.Fatalf("logout request count = %d, want 1", requestCount.Load())
	}

	session, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v, want session to remain", err)
	}
	if session.Token != "opaque-session-token" || session.ServerURL != server.URL {
		t.Fatalf("session = %+v, want active session to remain", session)
	}
}

func TestCommandRunnerUnknownCommandJSON(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"--output", "json", "unknown"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(stderr.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload["error"] != domain.ErrorCodeInvalidRequest {
		t.Fatalf("error = %q, want %q", payload["error"], domain.ErrorCodeInvalidRequest)
	}
	if payload["message"] != "unknown command: unknown" {
		t.Fatalf("message = %q, want %q", payload["message"], "unknown command: unknown")
	}
}

func TestCommandRunnerRequiresCommandInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"--output", "json"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}

	var payload map[string]string
	if err := json.Unmarshal(stderr.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload["message"] != "command is required" {
		t.Fatalf("message = %q, want %q", payload["message"], "command is required")
	}
}

func TestNewPasswordReaderFallsBackToBufferedInput(t *testing.T) {
	t.Parallel()

	var prompt bytes.Buffer
	reader := newPasswordReader(bytes.NewBufferString("secret-password\n"), &prompt)

	password, err := reader("master password: ")
	if err != nil {
		t.Fatalf("reader() error = %v", err)
	}
	if password != "secret-password" {
		t.Fatalf("password = %q, want %q", password, "secret-password")
	}
	if prompt.String() != "master password: \n" {
		t.Fatalf("prompt = %q, want %q", prompt.String(), "master password: \n")
	}
}

func TestCommandRunnerHelp(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"help"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeSuccess)
	}
	if stdout.Len() == 0 {
		t.Fatal("stdout is empty, want usage output")
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestCommandRunnerRejectsUnsupportedOutputFormat(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"--output", "yaml", "version"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != "unsupported output format: yaml\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), "unsupported output format: yaml\n")
	}
}

func TestCommandRunnerRootParseErrorUsesJSONOutputForUnknownFlag(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"--output", "json", "--unknown"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(stderr.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload["error"] != domain.ErrorCodeInvalidRequest {
		t.Fatalf("error = %q, want %q", payload["error"], domain.ErrorCodeInvalidRequest)
	}
	if payload["message"] == "" {
		t.Fatal("message is empty, want parse error")
	}
}

func TestCommandRunnerRootParseErrorUsesJSONOutputForInvalidTimeout(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"--output", "json", "--timeout", "nope", "version"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(stderr.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload["error"] != domain.ErrorCodeInvalidRequest {
		t.Fatalf("error = %q, want %q", payload["error"], domain.ErrorCodeInvalidRequest)
	}
	if payload["message"] == "" {
		t.Fatal("message is empty, want parse error")
	}
}

func TestCommandRunnerRegisterParseErrorUsesJSONOutput(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"register", "--output", "json", "extra"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(stderr.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload["error"] != domain.ErrorCodeInvalidRequest {
		t.Fatalf("error = %q, want %q", payload["error"], domain.ErrorCodeInvalidRequest)
	}
	if payload["message"] != "unexpected arguments: extra" {
		t.Fatalf("message = %q, want %q", payload["message"], "unexpected arguments: extra")
	}
}

func TestCommandRunnerLoginInvalidCredentials(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(domain.ErrorResponse{
			Error:   domain.ErrorCodeInvalidCredentials,
			Message: "invalid username or password",
		})
	}))
	t.Cleanup(server.Close)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
		PasswordReader: func(string) (string, error) {
			return "wrong-password", nil
		},
	})

	code := runner.Run([]string{"login", "--server", server.URL, "--username", "alice", "--insecure"})
	if code != exitCodeAuth {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeAuth)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\nauthentication failed\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\nauthentication failed\n")
	}
}

func TestCommandRunnerRegisterRequiresUsername(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := NewCommandRunner(CommandRunnerConfig{
		Stdout: &stdout,
		Stderr: &stderr,
	})

	code := runner.Run([]string{"register", "--server", "https://vault.example.test"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stderr.String() != "username is required\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), "username is required\n")
	}
}

func TestMapCommandError(t *testing.T) {
	t.Parallel()

	runner := NewCommandRunner(CommandRunnerConfig{})

	testCases := []struct {
		name string
		err  error
		want cliError
	}{
		{
			name: "invalid credentials",
			err: &APIError{
				Code:    domain.ErrorCodeInvalidCredentials,
				Message: "invalid username or password",
			},
			want: cliError{
				ExitCode: exitCodeAuth,
				Code:     domain.ErrorCodeInvalidCredentials,
				Message:  "authentication failed",
			},
		},
		{
			name: "unauthorized",
			err: &APIError{
				Code:    domain.ErrorCodeUnauthorized,
				Message: "unauthorized",
			},
			want: cliError{
				ExitCode: exitCodeAuth,
				Code:     domain.ErrorCodeUnauthorized,
				Message:  "session expired",
			},
		},
		{
			name: "username taken",
			err: &APIError{
				Code:    domain.ErrorCodeUsernameTaken,
				Message: "username is already taken",
			},
			want: cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeUsernameTaken,
				Message:  "username already exists",
			},
		},
		{
			name: "invalid request",
			err: &APIError{
				Code:    domain.ErrorCodeInvalidRequest,
				Message: "bad request",
			},
			want: cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  "bad request",
			},
		},
		{
			name: "generic api error",
			err: &APIError{
				Code:    domain.ErrorCodeInternalError,
				Message: "boom",
			},
			want: cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "boom",
			},
		},
		{
			name: "non api error",
			err:  errors.New("boom"),
			want: cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "boom",
			},
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runner.mapCommandError(tc.err)
			if got != tc.want {
				t.Fatalf("mapCommandError() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRequestedOutput(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		args         []string
		defaultValue string
		want         string
	}{
		{
			name:         "default text",
			args:         []string{"extra"},
			defaultValue: OutputText,
			want:         OutputText,
		},
		{
			name:         "output as separate flag",
			args:         []string{"--output", "json", "extra"},
			defaultValue: OutputText,
			want:         OutputJSON,
		},
		{
			name:         "output as equals flag",
			args:         []string{"--output=json", "extra"},
			defaultValue: OutputText,
			want:         OutputJSON,
		},
		{
			name:         "invalid output falls back",
			args:         []string{"--output", "yaml", "extra"},
			defaultValue: OutputText,
			want:         OutputText,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := requestedOutput(tc.args, tc.defaultValue); got != tc.want {
				t.Fatalf("requestedOutput() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewPasswordReaderWithInteractiveTerminalRequiresSecureInput(t *testing.T) {
	t.Parallel()

	var prompt bytes.Buffer
	file, err := os.CreateTemp(t.TempDir(), "stdin-*")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	t.Cleanup(func() {
		_ = file.Close()
	})

	reader := newPasswordReaderWith(file, &prompt, func(*os.File) bool {
		return true
	}, func(*os.File) (string, error) {
		return "", errTerminalNotSupported
	})

	_, err = reader("master password: ")
	if !errors.Is(err, errSecurePasswordInputUnavailable) {
		t.Fatalf("reader() error = %v, want %v", err, errSecurePasswordInputUnavailable)
	}
	if prompt.String() != "master password: \n" {
		t.Fatalf("prompt = %q, want %q", prompt.String(), "master password: \n")
	}
}

func TestNewPasswordReaderWithPipeFallsBackToBufferedInput(t *testing.T) {
	t.Parallel()

	readPipe, writePipe, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	t.Cleanup(func() {
		_ = readPipe.Close()
		_ = writePipe.Close()
	})

	if _, err := io.WriteString(writePipe, "secret-password\n"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := writePipe.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	var prompt bytes.Buffer
	reader := newPasswordReaderWith(readPipe, &prompt, func(*os.File) bool {
		return false
	}, func(*os.File) (string, error) {
		t.Fatal("terminal reader should not be called for non-interactive input")
		return "", nil
	})

	password, err := reader("master password: ")
	if err != nil {
		t.Fatalf("reader() error = %v", err)
	}
	if password != "secret-password" {
		t.Fatalf("password = %q, want %q", password, "secret-password")
	}
}

func newTestSessionStore(t *testing.T) *SessionStore {
	t.Helper()

	configDir := t.TempDir()
	return &SessionStore{
		configDir: func() (string, error) {
			return configDir, nil
		},
	}
}

func decodeClientRequestJSON(t *testing.T, r *http.Request, target any) {
	t.Helper()

	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
}

func supportedTestEncryptionMetadata() domain.EncryptionMetadata {
	return testEncryptionMetadata("0123456789abcdef", domain.EncryptionMetadataVersionV1)
}

func unsupportedTestEncryptionMetadata() domain.EncryptionMetadata {
	return testEncryptionMetadata("fedcba9876543210", domain.EncryptionMetadataVersionV1+1)
}

func testEncryptionMetadata(rawSalt string, version int) domain.EncryptionMetadata {
	return domain.EncryptionMetadata{
		Version: version,
		Salt:    base64.RawStdEncoding.EncodeToString([]byte(rawSalt)),
	}
}
