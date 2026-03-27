package main

import (
	"os"

	sharedconfig "github.com/avitamin/gopherspass/internal/config"
)

type config struct {
	ListenAddr  string
	PostgresDSN string
}

func loadConfigFromEnv() (config, error) {
	postgresDSN, err := sharedconfig.GetRequired(os.Getenv, sharedconfig.EnvPostgresDSN)
	if err != nil {
		return config{}, err
	}

	return config{
		ListenAddr:  sharedconfig.GetOrDefault(os.Getenv, sharedconfig.EnvServerAddr, defaultListenAddr),
		PostgresDSN: postgresDSN,
	}, nil
}
