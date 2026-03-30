package config

import (
	"fmt"
	"strings"
	"time"
)

const (
	EnvServerAddr       = "GOPHERSPASS_SERVER_ADDR"
	EnvPostgresDSN      = "GOPHERSPASS_POSTGRES_DSN"
	EnvAllowInsecureTLS = "GOPHERSPASS_ALLOW_INSECURE_TLS"
	EnvSmokeBinDir      = "GOPHERSPASS_SMOKE_BIN_DIR"
	EnvSmokePostgresDSN = "GOPHERSPASS_SMOKE_POSTGRES_DSN"
	EnvSmokeServerAddr  = "GOPHERSPASS_SMOKE_SERVER_ADDR"
	EnvSmokeTimeout     = "GOPHERSPASS_SMOKE_TIMEOUT"
	EnvTestPostgresDSN  = "GOPHERSPASS_TEST_POSTGRES_DSN"
)

const DefaultServerListenAddr = "127.0.0.1:8080"

const DefaultSmokeBinDir = "bin"

const DefaultSmokeTimeout = 2 * time.Minute

type LookupFunc func(string) string

func GetTrimmed(lookup LookupFunc, key string) string {
	if lookup == nil {
		return ""
	}

	return strings.TrimSpace(lookup(key))
}

func GetOrDefault(lookup LookupFunc, key, fallback string) string {
	value := GetTrimmed(lookup, key)
	if value == "" {
		return fallback
	}

	return value
}

func GetFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}

func GetRequired(lookup LookupFunc, key string) (string, error) {
	value := GetTrimmed(lookup, key)
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}

	return value, nil
}

func GetDurationOrDefault(lookup LookupFunc, key string, fallback time.Duration) (time.Duration, error) {
	raw := GetTrimmed(lookup, key)
	if raw == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}

	return parsed, nil
}
