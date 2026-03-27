package config

import (
	"testing"
	"time"
)

func TestGetTrimmed(t *testing.T) {
	t.Parallel()

	got := GetTrimmed(func(string) string { return "  value  " }, EnvServerAddr)
	if got != "value" {
		t.Fatalf("GetTrimmed() = %q, want %q", got, "value")
	}
}

func TestGetOrDefault(t *testing.T) {
	t.Parallel()

	got := GetOrDefault(func(string) string { return " " }, EnvServerAddr, "127.0.0.1:8080")
	if got != "127.0.0.1:8080" {
		t.Fatalf("GetOrDefault() = %q, want fallback", got)
	}
}

func TestGetFirstNonEmpty(t *testing.T) {
	t.Parallel()

	got := GetFirstNonEmpty("", "  ", " value ", "other")
	if got != "value" {
		t.Fatalf("GetFirstNonEmpty() = %q, want %q", got, "value")
	}
}

func TestGetRequired(t *testing.T) {
	t.Parallel()

	_, err := GetRequired(func(string) string { return " " }, EnvPostgresDSN)
	if err == nil {
		t.Fatal("GetRequired() error = nil, want error")
	}
}

func TestGetDurationOrDefault(t *testing.T) {
	t.Parallel()

	got, err := GetDurationOrDefault(func(string) string { return "45s" }, EnvSmokeTimeout, time.Minute)
	if err != nil {
		t.Fatalf("GetDurationOrDefault() error = %v", err)
	}
	if got != 45*time.Second {
		t.Fatalf("GetDurationOrDefault() = %v, want %v", got, 45*time.Second)
	}
}
