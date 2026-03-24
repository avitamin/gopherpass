package buildinfo

import "testing"

func TestText(t *testing.T) {
	originalVersion := Version
	originalBuildDate := BuildDate
	Version = "2.0.0"
	BuildDate = "2026-03-24T12:00:00Z"
	t.Cleanup(func() {
		Version = originalVersion
		BuildDate = originalBuildDate
	})

	got := Text()
	want := "version: 2.0.0\nbuild_date: 2026-03-24T12:00:00Z\n"
	if got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
}
