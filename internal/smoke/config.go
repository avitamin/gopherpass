package smoke

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	sharedconfig "github.com/avitamin/gopherspass/internal/config"
)

const (
	defaultBinDir  = sharedconfig.DefaultSmokeBinDir
	defaultTimeout = sharedconfig.DefaultSmokeTimeout
)

type Config struct {
	BinDir      string
	PostgresDSN string
	ServerAddr  string
	Timeout     time.Duration
}

func loadConfig(args []string, getenv func(string) string) (Config, error) {
	flagSet := flag.NewFlagSet("gopherspass-smoke", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)

	timeout, err := sharedconfig.GetDurationOrDefault(getenv, sharedconfig.EnvSmokeTimeout, defaultTimeout)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		BinDir: sharedconfig.GetOrDefault(getenv, sharedconfig.EnvSmokeBinDir, defaultBinDir),
		PostgresDSN: sharedconfig.GetFirstNonEmpty(
			sharedconfig.GetTrimmed(getenv, sharedconfig.EnvSmokePostgresDSN),
			sharedconfig.GetTrimmed(getenv, sharedconfig.EnvTestPostgresDSN),
		),
		ServerAddr: sharedconfig.GetTrimmed(getenv, sharedconfig.EnvSmokeServerAddr),
		Timeout:    timeout,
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
		return Config{}, fmt.Errorf("postgres dsn is required; set --postgres-dsn, %s, or %s", sharedconfig.EnvSmokePostgresDSN, sharedconfig.EnvTestPostgresDSN)
	}
	if cfg.Timeout <= 0 {
		return Config{}, errors.New("timeout must be greater than zero")
	}

	return cfg, nil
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
	fmt.Fprintf(w, "  --bin-dir <path>        built binaries directory (env %s, default %s)\n", sharedconfig.EnvSmokeBinDir, defaultBinDir)
	fmt.Fprintf(w, "  --postgres-dsn <dsn>    postgres dsn (env %s, fallback %s)\n", sharedconfig.EnvSmokePostgresDSN, sharedconfig.EnvTestPostgresDSN)
	fmt.Fprintf(w, "  --server-addr <addr>    listen addr for the smoke server (env %s, default ephemeral 127.0.0.1:0)\n", sharedconfig.EnvSmokeServerAddr)
	fmt.Fprintf(w, "  --timeout <duration>    suite timeout (env %s, default %s)\n", sharedconfig.EnvSmokeTimeout, defaultTimeout)
}
