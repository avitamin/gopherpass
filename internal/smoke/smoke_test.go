package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	sharedconfig "github.com/avitamin/gopherspass/internal/config"
	"github.com/avitamin/gopherspass/internal/domain"
)

func TestLoadConfigUsesTestPostgresDSNFallback(t *testing.T) {
	t.Parallel()

	cfg, err := loadConfig(nil, func(key string) string {
		switch key {
		case sharedconfig.EnvSmokeBinDir:
			return ""
		case sharedconfig.EnvSmokePostgresDSN:
			return ""
		case sharedconfig.EnvTestPostgresDSN:
			return "postgres://fallback"
		case sharedconfig.EnvSmokeServerAddr:
			return ""
		case sharedconfig.EnvSmokeTimeout:
			return "45s"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}

	if cfg.BinDir != defaultBinDir {
		t.Fatalf("BinDir = %q, want %q", cfg.BinDir, defaultBinDir)
	}
	if cfg.PostgresDSN != "postgres://fallback" {
		t.Fatalf("PostgresDSN = %q, want %q", cfg.PostgresDSN, "postgres://fallback")
	}
	if cfg.Timeout != 45*time.Second {
		t.Fatalf("Timeout = %v, want %v", cfg.Timeout, 45*time.Second)
	}
}

func TestAuthCheckUsesUniqueUsernamePerRun(t *testing.T) {
	t.Parallel()

	var (
		mu        sync.Mutex
		usernames []string
		passwords = map[string]string{}
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/register":
			var req domain.RegisterRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode register request: %v", err)
			}

			mu.Lock()
			usernames = append(usernames, req.Username)
			passwords[req.Username] = req.Password
			mu.Unlock()

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(domain.RegisterResponse{UserID: "usr_smoke"})
		case "/api/v1/auth/login":
			var req domain.LoginRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode login request: %v", err)
			}

			mu.Lock()
			password, ok := passwords[req.Username]
			mu.Unlock()
			if !ok || password != req.Password {
				t.Fatalf("login credentials = (%q, %q), want a registered run-scoped user", req.Username, req.Password)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(domain.LoginResponse{Token: "tok_" + req.Username})
		case "/api/v1/auth/logout":
			if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "Bearer tok_smoke-") {
				t.Fatalf("Authorization = %q, want bearer token from login", got)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state := &State{
		baseURL:    server.URL,
		httpClient: server.Client(),
	}

	check := authCheck()
	for range 2 {
		if err := check.Run(context.Background(), state); err != nil {
			t.Fatalf("authCheck().Run() error = %v", err)
		}
	}

	mu.Lock()
	defer mu.Unlock()

	if len(usernames) != 2 {
		t.Fatalf("register usernames len = %d, want 2", len(usernames))
	}
	if usernames[0] == usernames[1] {
		t.Fatalf("register usernames = %q and %q, want unique values", usernames[0], usernames[1])
	}
	for _, username := range usernames {
		if !strings.HasPrefix(username, "smoke-") {
			t.Fatalf("username = %q, want smoke- prefix", username)
		}
	}
}

func TestMainHelp(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := Main([]string{"help"}, &stdout, &stderr)
	if code != exitCodeSuccess {
		t.Fatalf("Main() exit code = %d, want %d", code, exitCodeSuccess)
	}
	if !strings.Contains(stdout.String(), "usage: gopherspass-smoke [flags]") {
		t.Fatalf("stdout = %q, want usage output", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}
