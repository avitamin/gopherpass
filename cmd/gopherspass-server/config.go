package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/BurntSushi/toml"

	sharedconfig "github.com/avitamin/gopherspass/internal/config"
)

type config struct {
	ListenAddr  string
	PostgresDSN string
}

type configFile struct {
	ListenAddr  string `toml:"listen_addr"`
	PostgresDSN string `toml:"postgres_dsn"`
}

func loadConfig(args []string, getenv func(string) string, readFile func(string) ([]byte, error)) (config, error) {
	cfg := config{
		ListenAddr: defaultListenAddr,
	}

	configPath, err := configPathFromArgs(args)
	if err != nil {
		return config{}, err
	}

	if configPath != "" {
		fileCfg, err := loadConfigFile(configPath, readFile)
		if err != nil {
			return config{}, err
		}
		overlayConfig(&cfg, fileCfg)
	}

	overlayConfig(&cfg, config{
		ListenAddr:  sharedconfig.GetTrimmed(getenv, sharedconfig.EnvServerAddr),
		PostgresDSN: sharedconfig.GetTrimmed(getenv, sharedconfig.EnvPostgresDSN),
	})

	flagSet := flag.NewFlagSet("gopherspass-server", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	flagSet.StringVar(&configPath, "config", configPath, "path to TOML config file")
	flagSet.StringVar(&cfg.ListenAddr, "listen-addr", cfg.ListenAddr, "server listen address")
	flagSet.StringVar(&cfg.PostgresDSN, "postgres-dsn", cfg.PostgresDSN, "postgres connection DSN")

	if err := flagSet.Parse(args); err != nil {
		return config{}, err
	}
	if len(flagSet.Args()) != 0 {
		return config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(flagSet.Args(), " "))
	}

	cfg.ListenAddr = strings.TrimSpace(cfg.ListenAddr)
	cfg.PostgresDSN = strings.TrimSpace(cfg.PostgresDSN)

	if cfg.ListenAddr == "" {
		cfg.ListenAddr = defaultListenAddr
	}
	if cfg.PostgresDSN == "" {
		return config{}, fmt.Errorf("postgres dsn is required; set --postgres-dsn, %s, or postgres_dsn in --config", sharedconfig.EnvPostgresDSN)
	}

	return cfg, nil
}

func loadConfigFromEnv() (config, error) {
	return loadConfig(nil, os.Getenv, os.ReadFile)
}

func configPathFromArgs(args []string) (string, error) {
	var path string

	for i := 0; i < len(args); i++ {
		argument := strings.TrimSpace(args[i])
		switch {
		case argument == "--config", argument == "-config":
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag needs an argument: -config")
			}
			path = strings.TrimSpace(args[i+1])
			i++
		case strings.HasPrefix(argument, "--config="):
			path = strings.TrimSpace(strings.TrimPrefix(argument, "--config="))
		case strings.HasPrefix(argument, "-config="):
			path = strings.TrimSpace(strings.TrimPrefix(argument, "-config="))
		}
	}

	if path == "" {
		return "", nil
	}

	return path, nil
}

func loadConfigFile(path string, readFile func(string) ([]byte, error)) (config, error) {
	if readFile == nil {
		return config{}, fmt.Errorf("config reader is not set")
	}

	data, err := readFile(path)
	if err != nil {
		return config{}, fmt.Errorf("read config file %s: %w", path, err)
	}

	var raw configFile
	meta, err := toml.Decode(string(data), &raw)
	if err != nil {
		return config{}, fmt.Errorf("decode config file %s: %w", path, err)
	}
	if undecoded := meta.Undecoded(); len(undecoded) != 0 {
		return config{}, fmt.Errorf("decode config file %s: unknown keys: %v", path, undecoded)
	}

	return config{
		ListenAddr:  strings.TrimSpace(raw.ListenAddr),
		PostgresDSN: strings.TrimSpace(raw.PostgresDSN),
	}, nil
}

func overlayConfig(dst *config, src config) {
	if dst == nil {
		return
	}

	if strings.TrimSpace(src.ListenAddr) != "" {
		dst.ListenAddr = strings.TrimSpace(src.ListenAddr)
	}
	if strings.TrimSpace(src.PostgresDSN) != "" {
		dst.PostgresDSN = strings.TrimSpace(src.PostgresDSN)
	}
}
