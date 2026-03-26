package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/avitamin/gopherspass/internal/buildinfo"
	"github.com/avitamin/gopherspass/internal/server"
)

const (
	defaultListenAddr       = "127.0.0.1:8080"
	envListenAddr           = "GOPHERSPASS_SERVER_ADDR"
	envPostgresDSN          = "GOPHERSPASS_POSTGRES_DSN"
	shutdownTimeout         = 5 * time.Second
	serverReadHeaderTimeout = 5 * time.Second
	serverReadTimeout       = 30 * time.Second
	serverWriteTimeout      = 30 * time.Second
	serverIdleTimeout       = 60 * time.Second
	serverMaxHeaderBytes    = 1 << 20
)

type config struct {
	ListenAddr  string
	PostgresDSN string
}

func main() {
	os.Exit(runContext(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runContext(context.Background(), args, stdout, stderr)
}

func runContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "version", "-version", "--version":
			fmt.Fprint(stdout, buildinfo.Text())
			return 0
		case "help", "-h", "--help":
			printUsage(stdout)
			return 0
		}
	}

	cfg, err := loadConfigFromEnv()
	if err != nil {
		fmt.Fprintln(stderr, err)
		printUsage(stderr)
		return 2
	}

	store, err := server.OpenStore(ctx, cfg.PostgresDSN)
	if err != nil {
		fmt.Fprintf(stderr, "open store: %v\n", err)
		return 1
	}

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		_ = store.Close()
		fmt.Fprintf(stderr, "listen %s: %v\n", cfg.ListenAddr, err)
		return 1
	}

	if err := serve(ctx, listener, stderr, store); err != nil {
		fmt.Fprintf(stderr, "serve: %v\n", err)
		return 1
	}

	return 0
}

func loadConfigFromEnv() (config, error) {
	cfg := config{
		ListenAddr:  stringsOrDefault(os.Getenv(envListenAddr), defaultListenAddr),
		PostgresDSN: os.Getenv(envPostgresDSN),
	}

	if cfg.PostgresDSN == "" {
		return config{}, fmt.Errorf("%s is required", envPostgresDSN)
	}

	return cfg, nil
}

func serve(ctx context.Context, listener net.Listener, stderr io.Writer, store *server.Store) error {
	if listener == nil {
		return errors.New("nil listener")
	}
	if store == nil {
		return errors.New("nil store")
	}

	defer listener.Close()
	defer store.Close()

	httpServer := newHTTPServer(server.NewHandler(store))

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.Serve(listener)
	}()

	fmt.Fprintf(stderr, "listening on %s\n", listener.Addr().String())

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return err
		}

		err := <-errCh
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func stringsOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: serverReadHeaderTimeout,
		ReadTimeout:       serverReadTimeout,
		WriteTimeout:      serverWriteTimeout,
		IdleTimeout:       serverIdleTimeout,
		MaxHeaderBytes:    serverMaxHeaderBytes,
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: gopherspass-server [version]")
	fmt.Fprintln(w, "")
	fmt.Fprintf(w, "env:\n  %s   listen address (default %s)\n  %s   postgres dsn\n", envListenAddr, defaultListenAddr, envPostgresDSN)
}
