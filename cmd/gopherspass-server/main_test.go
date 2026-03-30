package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/avitamin/gopherspass/internal/buildinfo"
	sharedconfig "github.com/avitamin/gopherspass/internal/config"
	"github.com/avitamin/gopherspass/internal/domain"
	"github.com/avitamin/gopherspass/internal/server"
	_ "github.com/lib/pq"
)

const defaultTestPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable"

func TestRunVersion(t *testing.T) {
	originalVersion := buildinfo.Version
	originalBuildDate := buildinfo.BuildDate
	buildinfo.Version = "9.9.9"
	buildinfo.BuildDate = "2026-03-24T11:00:00Z"
	t.Cleanup(func() {
		buildinfo.Version = originalVersion
		buildinfo.BuildDate = originalBuildDate
	})

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := run([]string{"version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() exit code = %d, want 0", code)
	}

	want := "version: 9.9.9\nbuild_date: 2026-03-24T11:00:00Z\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}

	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunWithoutArgs(t *testing.T) {
	t.Setenv(sharedconfig.EnvPostgresDSN, "")
	t.Setenv(sharedconfig.EnvServerAddr, "")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := run(nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run() exit code = %d, want 2", code)
	}

	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	if !strings.Contains(stderr.String(), sharedconfig.EnvPostgresDSN) {
		t.Fatalf("stderr = %q, want mention of %s", stderr.String(), sharedconfig.EnvPostgresDSN)
	}
}

func TestRunContextOpenStoreFailure(t *testing.T) {
	t.Setenv(sharedconfig.EnvPostgresDSN, "postgres://invalid dsn")
	t.Setenv(sharedconfig.EnvServerAddr, "")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := runContext(context.Background(), nil, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("runContext() exit code = %d, want 1", code)
	}

	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	if !strings.Contains(stderr.String(), "open store:") {
		t.Fatalf("stderr = %q, want open store error", stderr.String())
	}
}

func TestRunContextListenFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	t.Setenv(sharedconfig.EnvPostgresDSN, createIsolatedTestDSN(t))

	occupiedListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer occupiedListener.Close()

	t.Setenv(sharedconfig.EnvServerAddr, occupiedListener.Addr().String())

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := runContext(ctx, nil, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("runContext() exit code = %d, want 1", code)
	}

	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	if !strings.Contains(stderr.String(), "listen "+occupiedListener.Addr().String()+":") {
		t.Fatalf("stderr = %q, want listen error", stderr.String())
	}
}

func TestRunHelp(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := run([]string{"help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() exit code = %d, want 0", code)
	}

	if stdout.Len() == 0 {
		t.Fatal("stdout is empty, want usage output")
	}

	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunHelpAfterConfigFlag(t *testing.T) {
	configPath := writeTempConfigFile(t, "postgres_dsn = 'postgres://from-file'\n")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := run([]string{"--config", configPath, "--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() exit code = %d, want 0", code)
	}
	if stdout.Len() == 0 {
		t.Fatal("stdout is empty, want usage output")
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestLoadConfig(t *testing.T) {
	t.Run("uses env over defaults", func(t *testing.T) {
		t.Setenv(sharedconfig.EnvPostgresDSN, "postgres://example")
		t.Setenv(sharedconfig.EnvServerAddr, "")

		cfg, err := loadConfig(nil, os.Getenv, os.ReadFile)
		if err != nil {
			t.Fatalf("loadConfig() error = %v", err)
		}

		if cfg.PostgresDSN != "postgres://example" {
			t.Fatalf("PostgresDSN = %q, want %q", cfg.PostgresDSN, "postgres://example")
		}
		if cfg.ListenAddr != defaultListenAddr {
			t.Fatalf("ListenAddr = %q, want %q", cfg.ListenAddr, defaultListenAddr)
		}
	})

	t.Run("uses config file over defaults", func(t *testing.T) {
		t.Setenv(sharedconfig.EnvPostgresDSN, "")
		t.Setenv(sharedconfig.EnvServerAddr, "")

		configPath := writeTempConfigFile(t, "listen_addr = '127.0.0.1:9000'\npostgres_dsn = 'postgres://from-file'\n")

		cfg, err := loadConfig([]string{"--config", configPath}, os.Getenv, os.ReadFile)
		if err != nil {
			t.Fatalf("loadConfig() error = %v", err)
		}

		if cfg.ListenAddr != "127.0.0.1:9000" {
			t.Fatalf("ListenAddr = %q, want %q", cfg.ListenAddr, "127.0.0.1:9000")
		}
		if cfg.PostgresDSN != "postgres://from-file" {
			t.Fatalf("PostgresDSN = %q, want %q", cfg.PostgresDSN, "postgres://from-file")
		}
	})

	t.Run("uses single-dash config flag", func(t *testing.T) {
		t.Setenv(sharedconfig.EnvPostgresDSN, "")
		t.Setenv(sharedconfig.EnvServerAddr, "")

		configPath := writeTempConfigFile(t, "listen_addr = '127.0.0.1:9300'\npostgres_dsn = 'postgres://from-file'\n")

		cfg, err := loadConfig([]string{"-config", configPath}, os.Getenv, os.ReadFile)
		if err != nil {
			t.Fatalf("loadConfig() error = %v", err)
		}

		if cfg.ListenAddr != "127.0.0.1:9300" {
			t.Fatalf("ListenAddr = %q, want %q", cfg.ListenAddr, "127.0.0.1:9300")
		}
		if cfg.PostgresDSN != "postgres://from-file" {
			t.Fatalf("PostgresDSN = %q, want %q", cfg.PostgresDSN, "postgres://from-file")
		}
	})

	t.Run("uses env over config file", func(t *testing.T) {
		t.Setenv(sharedconfig.EnvPostgresDSN, "postgres://from-env")
		t.Setenv(sharedconfig.EnvServerAddr, "127.0.0.1:9100")

		configPath := writeTempConfigFile(t, "listen_addr = '127.0.0.1:9000'\npostgres_dsn = 'postgres://from-file'\n")

		cfg, err := loadConfig([]string{"--config", configPath}, os.Getenv, os.ReadFile)
		if err != nil {
			t.Fatalf("loadConfig() error = %v", err)
		}

		if cfg.ListenAddr != "127.0.0.1:9100" {
			t.Fatalf("ListenAddr = %q, want %q", cfg.ListenAddr, "127.0.0.1:9100")
		}
		if cfg.PostgresDSN != "postgres://from-env" {
			t.Fatalf("PostgresDSN = %q, want %q", cfg.PostgresDSN, "postgres://from-env")
		}
	})

	t.Run("uses flags over env and config file", func(t *testing.T) {
		t.Setenv(sharedconfig.EnvPostgresDSN, "postgres://from-env")
		t.Setenv(sharedconfig.EnvServerAddr, "127.0.0.1:9100")

		configPath := writeTempConfigFile(t, "listen_addr = '127.0.0.1:9000'\npostgres_dsn = 'postgres://from-file'\n")

		cfg, err := loadConfig([]string{
			"--config", configPath,
			"--listen-addr", "127.0.0.1:9200",
			"--postgres-dsn", "postgres://from-flag",
		}, os.Getenv, os.ReadFile)
		if err != nil {
			t.Fatalf("loadConfig() error = %v", err)
		}

		if cfg.ListenAddr != "127.0.0.1:9200" {
			t.Fatalf("ListenAddr = %q, want %q", cfg.ListenAddr, "127.0.0.1:9200")
		}
		if cfg.PostgresDSN != "postgres://from-flag" {
			t.Fatalf("PostgresDSN = %q, want %q", cfg.PostgresDSN, "postgres://from-flag")
		}
	})

	t.Run("rejects invalid config file", func(t *testing.T) {
		t.Setenv(sharedconfig.EnvPostgresDSN, "")
		t.Setenv(sharedconfig.EnvServerAddr, "")

		configPath := writeTempConfigFile(t, "postgres_dsn = 'postgres://from-file'\nextra = 'nope'\n")

		_, err := loadConfig([]string{"--config", configPath}, os.Getenv, os.ReadFile)
		if err == nil || !strings.Contains(err.Error(), "decode config file") {
			t.Fatalf("loadConfig() error = %v, want config decode error", err)
		}
	})
}

func writeTempConfigFile(t *testing.T, contents string) string {
	t.Helper()

	path := t.TempDir() + "/server-config.toml"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	return path
}

func TestServeRejectsNilDependencies(t *testing.T) {
	t.Run("nil listener", func(t *testing.T) {
		err := serve(context.Background(), nil, io.Discard, &server.Store{})
		if err == nil || !strings.Contains(err.Error(), "nil listener") {
			t.Fatalf("serve() error = %v, want nil listener error", err)
		}
	})

	t.Run("nil store", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("net.Listen() error = %v", err)
		}
		defer listener.Close()

		err = serve(context.Background(), listener, io.Discard, nil)
		if err == nil || !strings.Contains(err.Error(), "nil store") {
			t.Fatalf("serve() error = %v, want nil store error", err)
		}
	})
}

func TestNewHTTPServerUsesDefensiveDefaults(t *testing.T) {
	t.Parallel()

	httpServer := newHTTPServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	if httpServer.ReadHeaderTimeout <= 0 {
		t.Fatalf("ReadHeaderTimeout = %v, want non-zero", httpServer.ReadHeaderTimeout)
	}
	if httpServer.ReadTimeout <= 0 {
		t.Fatalf("ReadTimeout = %v, want non-zero", httpServer.ReadTimeout)
	}
	if httpServer.WriteTimeout <= 0 {
		t.Fatalf("WriteTimeout = %v, want non-zero", httpServer.WriteTimeout)
	}
	if httpServer.IdleTimeout <= 0 {
		t.Fatalf("IdleTimeout = %v, want non-zero", httpServer.IdleTimeout)
	}
	if httpServer.MaxHeaderBytes <= 0 {
		t.Fatalf("MaxHeaderBytes = %d, want non-zero", httpServer.MaxHeaderBytes)
	}

	if httpServer.MaxHeaderBytes != serverMaxHeaderBytes {
		t.Fatalf("MaxHeaderBytes = %d, want %d", httpServer.MaxHeaderBytes, serverMaxHeaderBytes)
	}
}

func TestServeAuthHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dsn := createIsolatedTestDSN(t)

	store, err := server.OpenStore(ctx, dsn)
	if err != nil {
		t.Fatalf("server.OpenStore() error = %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}

	serveCtx, stop := context.WithCancel(context.Background())
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- serve(serveCtx, listener, io.Discard, store)
	}()

	baseURL := "http://" + listener.Addr().String()
	waitForHealthz(t, baseURL)

	assertHealthz(t, baseURL)

	registerResponse := postJSON[domain.RegisterResponse](t, baseURL+"/api/v1/auth/register", domain.RegisterRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if !strings.HasPrefix(registerResponse.UserID, "usr_") {
		t.Fatalf("register user_id = %q, want prefix usr_", registerResponse.UserID)
	}

	loginResponse := postJSON[domain.LoginResponse](t, baseURL+"/api/v1/auth/login", domain.LoginRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if loginResponse.Token == "" {
		t.Fatal("login token is empty")
	}

	request, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/logout", nil)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+loginResponse.Token)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("logout request error = %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}

	stop()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serve() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve() did not stop after context cancellation")
	}
}

func waitForHealthz(t *testing.T, baseURL string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		response, err := http.Get(baseURL + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatal("server did not become ready")
}

func assertHealthz(t *testing.T, baseURL string) {
	t.Helper()

	response, err := http.Get(baseURL + "/healthz")
	if err != nil {
		t.Fatalf("healthz request error = %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want %d", response.StatusCode, http.StatusOK)
	}

	payload := mustDecodeJSON[domain.HealthResponse](t, response.Body)

	if payload.Status != "ok" {
		t.Fatalf("healthz payload status = %q, want ok", payload.Status)
	}
}

func postJSON[T any](t *testing.T, url string, payload any, token string) T {
	t.Helper()

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request error = %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var errorResponse domain.ErrorResponse
		_ = json.NewDecoder(response.Body).Decode(&errorResponse)
		t.Fatalf("status = %d, error = %+v", response.StatusCode, errorResponse)
	}

	return mustDecodeJSON[T](t, response.Body)
}

func mustDecodeJSON[T any](t *testing.T, r io.Reader) T {
	t.Helper()

	var decoded T
	if err := json.NewDecoder(r).Decode(&decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	return decoded
}

func createIsolatedTestDSN(t *testing.T) string {
	t.Helper()

	adminDSN := testPostgresDSN(t)
	adminDB, err := sql.Open("postgres", adminDSN)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatalf("db.PingContext() error = %v", err)
	}

	databaseName := fmt.Sprintf("gopherspass_cmd_%d", time.Now().UnixNano())
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE "+databaseName); err != nil {
		t.Fatalf("create database: %v", err)
	}

	t.Cleanup(func() {
		defer adminDB.Close()

		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()

		if _, err := adminDB.ExecContext(cleanupCtx, `
SELECT pg_terminate_backend(pid)
FROM pg_stat_activity
WHERE datname = $1 AND pid <> pg_backend_pid()
`, databaseName); err != nil {
			t.Fatalf("terminate test database connections: %v", err)
		}

		if _, err := adminDB.ExecContext(cleanupCtx, "DROP DATABASE "+databaseName); err != nil {
			t.Fatalf("drop test database: %v", err)
		}
	})

	parsedDSN, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}

	parsedDSN.Path = "/" + databaseName
	return parsedDSN.String()
}

func testPostgresDSN(t *testing.T) string {
	t.Helper()

	if dsn := os.Getenv("GOPHERSPASS_TEST_POSTGRES_DSN"); dsn != "" {
		return dsn
	}

	return defaultTestPostgresDSN
}
