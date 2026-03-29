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
	sharedconfig "github.com/avitamin/gopherspass/internal/config"
	"github.com/avitamin/gopherspass/internal/server"
)

const (
	defaultListenAddr       = sharedconfig.DefaultServerListenAddr
	shutdownTimeout         = 5 * time.Second
	serverReadHeaderTimeout = 5 * time.Second
	serverReadTimeout       = 30 * time.Second
	serverWriteTimeout      = 30 * time.Second
	serverIdleTimeout       = 60 * time.Second
	serverMaxHeaderBytes    = 1 << 20
)

func main() {
	os.Exit(runContext(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runContext(context.Background(), args, stdout, stderr)
}

func runContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		switch arg {
		case "version", "-version", "--version":
			fmt.Fprint(stdout, buildinfo.Text())
			return 0
		case "help", "-h", "--help":
			printUsage(stdout)
			return 0
		}
	}

	cfg, err := loadConfig(args, os.Getenv, os.ReadFile)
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
	fmt.Fprintln(w, "usage: gopherspass-server [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "flags:")
	fmt.Fprintln(w, "  --config <path>         TOML config file path")
	fmt.Fprintf(w, "  --listen-addr <addr>    listen address (env %s, default %s)\n", sharedconfig.EnvServerAddr, defaultListenAddr)
	fmt.Fprintf(w, "  --postgres-dsn <dsn>    postgres dsn (env %s)\n", sharedconfig.EnvPostgresDSN)
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "precedence:")
	fmt.Fprintln(w, "  defaults < config file < env < flags")
}
