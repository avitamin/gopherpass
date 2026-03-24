package main

import (
	"bytes"
	"testing"

	"github.com/avitamin/gopherspass/internal/buildinfo"
)

func TestRunVersion(t *testing.T) {
	t.Setenv("TZ", "UTC")

	originalVersion := buildinfo.Version
	originalBuildDate := buildinfo.BuildDate
	buildinfo.Version = "1.2.3"
	buildinfo.BuildDate = "2026-03-24T10:00:00Z"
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

	want := "version: 1.2.3\nbuild_date: 2026-03-24T10:00:00Z\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}

	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunWithoutArgs(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := run(nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run() exit code = %d, want 2", code)
	}

	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	if stderr.Len() == 0 {
		t.Fatal("stderr is empty, want usage output")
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

func TestRunUnknownCommand(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	code := run([]string{"unknown"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run() exit code = %d, want 2", code)
	}

	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}

	if stderr.Len() == 0 {
		t.Fatal("stderr is empty, want error output")
	}
}
