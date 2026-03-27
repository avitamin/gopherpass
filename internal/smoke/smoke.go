package smoke

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	envSmokeBinDir      = "GOPHERSPASS_SMOKE_BIN_DIR"
	envSmokePostgresDSN = "GOPHERSPASS_SMOKE_POSTGRES_DSN"
	envSmokeServerAddr  = "GOPHERSPASS_SMOKE_SERVER_ADDR"
	envSmokeTimeout     = "GOPHERSPASS_SMOKE_TIMEOUT"
	envTestPostgresDSN  = "GOPHERSPASS_TEST_POSTGRES_DSN"

	defaultBinDir  = "bin"
	defaultTimeout = 2 * time.Minute

	exitCodeSuccess = 0
	exitCodeFailure = 1
	exitCodeUsage   = 2
)

type Config struct {
	BinDir      string
	PostgresDSN string
	ServerAddr  string
	Timeout     time.Duration
}

func (c Config) CLIBinaryPath() string {
	return filepath.Join(c.BinDir, "gopherspass")
}

func (c Config) ServerBinaryPath() string {
	return filepath.Join(c.BinDir, "gopherspass-server")
}

type State struct {
	cfg        Config
	baseURL    string
	serverAddr string
	serverCmd  *exec.Cmd
	serverWait <-chan error
	serverLogs bytes.Buffer
	httpClient *http.Client
}

type Check interface {
	Name() string
	Run(context.Context, *State) error
}

type checkFunc struct {
	name string
	run  func(context.Context, *State) error
}

func (c checkFunc) Name() string {
	return c.name
}

func (c checkFunc) Run(ctx context.Context, state *State) error {
	return c.run(ctx, state)
}

func Main(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		printUsage(stdout)
		return exitCodeSuccess
	}

	cfg, err := loadConfig(args, os.Getenv)
	if err != nil {
		fmt.Fprintln(stderr, err)
		printUsage(stderr)
		return exitCodeUsage
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	state := &State{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}

	defer cleanupServer(state)

	checks := []Check{
		artifactCheck("client version", cfg.CLIBinaryPath()),
		artifactCheck("server version", cfg.ServerBinaryPath()),
		serverCheck(),
		authCheck(),
	}

	for _, check := range checks {
		fmt.Fprintf(stderr, "START %s\n", check.Name())
		if err := check.Run(ctx, state); err != nil {
			fmt.Fprintf(stderr, "FAIL %s: %v\n", check.Name(), err)
			return exitCodeFailure
		}
		fmt.Fprintf(stderr, "PASS %s\n", check.Name())
	}

	fmt.Fprintln(stdout, "smoke passed")

	return exitCodeSuccess
}

func loadConfig(args []string, getenv func(string) string) (Config, error) {
	flagSet := flag.NewFlagSet("gopherspass-smoke", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)

	defaultTimeoutValue := defaultTimeout
	if raw := strings.TrimSpace(getenv(envSmokeTimeout)); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse %s: %w", envSmokeTimeout, err)
		}
		defaultTimeoutValue = parsed
	}

	cfg := Config{
		BinDir:      firstNonEmpty(strings.TrimSpace(getenv(envSmokeBinDir)), defaultBinDir),
		PostgresDSN: firstNonEmpty(strings.TrimSpace(getenv(envSmokePostgresDSN)), strings.TrimSpace(getenv(envTestPostgresDSN))),
		ServerAddr:  strings.TrimSpace(getenv(envSmokeServerAddr)),
		Timeout:     defaultTimeoutValue,
	}

	flagSet.StringVar(&cfg.BinDir, "bin-dir", cfg.BinDir, "directory containing built binaries")
	flagSet.StringVar(&cfg.PostgresDSN, "postgres-dsn", cfg.PostgresDSN, "postgres DSN for the smoke server")
	flagSet.StringVar(&cfg.ServerAddr, "server-addr", cfg.ServerAddr, "server listen address, defaults to an ephemeral local port")
	flagSet.DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "overall smoke timeout")

	if err := flagSet.Parse(args); err != nil {
		return Config{}, err
	}
	if flagSet.NArg() != 0 {
		return Config{}, errors.New("unexpected positional arguments")
	}

	cfg.BinDir = strings.TrimSpace(cfg.BinDir)
	cfg.PostgresDSN = strings.TrimSpace(cfg.PostgresDSN)
	cfg.ServerAddr = strings.TrimSpace(cfg.ServerAddr)

	if cfg.BinDir == "" {
		return Config{}, errors.New("bin dir is required")
	}
	if cfg.PostgresDSN == "" {
		return Config{}, fmt.Errorf("postgres dsn is required; set --postgres-dsn, %s, or %s", envSmokePostgresDSN, envTestPostgresDSN)
	}
	if cfg.Timeout <= 0 {
		return Config{}, errors.New("timeout must be greater than zero")
	}

	return cfg, nil
}

func artifactCheck(name, binaryPath string) Check {
	return checkFunc{
		name: name,
		run: func(ctx context.Context, _ *State) error {
			output, err := exec.CommandContext(ctx, binaryPath, "version").CombinedOutput()
			if err != nil {
				return fmt.Errorf("run %s version: %w\n%s", binaryPath, err, strings.TrimSpace(string(output)))
			}

			text := string(output)
			if !strings.Contains(text, "version:") || !strings.Contains(text, "build_date:") {
				return fmt.Errorf("%s output does not contain build metadata", binaryPath)
			}

			return nil
		},
	}
}

func serverCheck() Check {
	return checkFunc{
		name: "server startup",
		run: func(ctx context.Context, state *State) error {
			if state.serverCmd != nil {
				return nil
			}

			serverAddr := state.cfg.ServerAddr
			if serverAddr == "" {
				addr, err := reserveListenAddr()
				if err != nil {
					return err
				}
				serverAddr = addr
			}

			cmd := exec.CommandContext(ctx, state.cfg.ServerBinaryPath())
			cmd.Env = append(os.Environ(),
				"GOPHERSPASS_POSTGRES_DSN="+state.cfg.PostgresDSN,
				"GOPHERSPASS_SERVER_ADDR="+serverAddr,
			)
			cmd.Stdout = &state.serverLogs
			cmd.Stderr = &state.serverLogs

			if err := cmd.Start(); err != nil {
				return fmt.Errorf("start server binary: %w", err)
			}

			waitCh := make(chan error, 1)
			go func() {
				waitCh <- cmd.Wait()
			}()

			state.serverCmd = cmd
			state.serverWait = waitCh
			state.serverAddr = serverAddr
			state.baseURL = "http://" + serverAddr

			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()

			for {
				if err := probeHealthz(ctx, state); err == nil {
					return nil
				}

				select {
				case err := <-waitCh:
					return fmt.Errorf("server exited before readiness: %w\n%s", err, strings.TrimSpace(state.serverLogs.String()))
				case <-ctx.Done():
					return fmt.Errorf("wait for /healthz: %w\n%s", ctx.Err(), strings.TrimSpace(state.serverLogs.String()))
				case <-ticker.C:
				}
			}
		},
	}
}

func authCheck() Check {
	return checkFunc{
		name: "auth roundtrip",
		run: func(ctx context.Context, state *State) error {
			username, password, err := newSmokeCredentials()
			if err != nil {
				return err
			}

			registerReq := domain.RegisterRequest{
				Username: username,
				Password: password,
			}
			var registerResp domain.RegisterResponse
			if err := state.doJSON(ctx, http.MethodPost, "/api/v1/auth/register", registerReq, http.StatusCreated, "", &registerResp); err != nil {
				return fmt.Errorf("register %q: %w", username, err)
			}
			if !strings.HasPrefix(registerResp.UserID, "usr_") {
				return fmt.Errorf("register user id %q does not use usr_ prefix", registerResp.UserID)
			}

			loginReq := domain.LoginRequest{
				Username: username,
				Password: password,
			}
			var loginResp domain.LoginResponse
			if err := state.doJSON(ctx, http.MethodPost, "/api/v1/auth/login", loginReq, http.StatusOK, "", &loginResp); err != nil {
				return fmt.Errorf("login %q: %w", username, err)
			}
			if strings.TrimSpace(loginResp.Token) == "" {
				return errors.New("login returned an empty token")
			}

			if err := state.doJSON(ctx, http.MethodPost, "/api/v1/auth/logout", nil, http.StatusNoContent, "Bearer "+loginResp.Token, nil); err != nil {
				return fmt.Errorf("logout %q: %w", username, err)
			}

			return nil
		},
	}
}

func (s *State) doJSON(ctx context.Context, method, path string, requestBody any, expectedStatus int, authHeader string, responseBody any) error {
	if strings.TrimSpace(s.baseURL) == "" {
		return errors.New("base URL is not ready")
	}

	var body io.Reader
	if requestBody != nil {
		payload, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		body = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if requestBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("perform request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != expectedStatus {
		var apiErr domain.ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&apiErr); err == nil && (apiErr.Error != "" || apiErr.Message != "") {
			return fmt.Errorf("unexpected status %d: %s: %s", resp.StatusCode, apiErr.Error, apiErr.Message)
		}

		payload, _ := io.ReadAll(resp.Body)
		if len(payload) == 0 {
			return fmt.Errorf("unexpected status %d", resp.StatusCode)
		}
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	if responseBody == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}

	if err := json.NewDecoder(resp.Body).Decode(responseBody); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	return nil
}

func probeHealthz(ctx context.Context, state *State) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, state.baseURL+"/healthz", nil)
	if err != nil {
		return err
	}

	resp, err := state.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz status %d", resp.StatusCode)
	}

	var payload domain.HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}
	if payload.Status != "ok" {
		return fmt.Errorf("healthz status payload %q", payload.Status)
	}

	return nil
}

func cleanupServer(state *State) {
	if state == nil || state.serverCmd == nil || state.serverCmd.Process == nil {
		return
	}

	_ = state.serverCmd.Process.Signal(os.Interrupt)

	if state.serverWait != nil {
		select {
		case <-state.serverWait:
			return
		case <-time.After(2 * time.Second):
		}
	}

	_ = state.serverCmd.Process.Kill()

	if state.serverWait != nil {
		select {
		case <-state.serverWait:
		case <-time.After(2 * time.Second):
		}
	}
}

func reserveListenAddr() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("reserve server address: %w", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		return "", fmt.Errorf("close reserved server address: %w", err)
	}
	return addr, nil
}

func newSmokeCredentials() (string, string, error) {
	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", "", fmt.Errorf("generate smoke username suffix: %w", err)
	}

	encoded := hex.EncodeToString(suffix[:])
	username := fmt.Sprintf("smoke-%d-%s", time.Now().UTC().UnixNano(), encoded)
	password := "correct horse battery staple " + encoded

	return username, password, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func wantsHelp(args []string) bool {
	if len(args) == 0 {
		return false
	}

	switch strings.TrimSpace(args[0]) {
	case "help", "-h", "--help":
		return true
	default:
		return false
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: gopherspass-smoke [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "flags:")
	fmt.Fprintf(w, "  --bin-dir <path>        built binaries directory (env %s, default %s)\n", envSmokeBinDir, defaultBinDir)
	fmt.Fprintf(w, "  --postgres-dsn <dsn>    postgres dsn (env %s, fallback %s)\n", envSmokePostgresDSN, envTestPostgresDSN)
	fmt.Fprintf(w, "  --server-addr <addr>    listen addr for the smoke server (env %s, default ephemeral 127.0.0.1:0)\n", envSmokeServerAddr)
	fmt.Fprintf(w, "  --timeout <duration>    suite timeout (env %s, default %s)\n", envSmokeTimeout, defaultTimeout)
}
