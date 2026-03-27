package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestDecodeStrictJSONRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	var payload struct {
		Name string `json:"name"`
	}

	err := DecodeStrictJSON(strings.NewReader(`{"name":"alice","extra":true}`), &payload)
	if err == nil {
		t.Fatal("DecodeStrictJSON() error = nil, want unknown field error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("DecodeStrictJSON() error = %q, want unknown field", err)
	}
}

func TestDecodeStrictJSONRejectsTrailingJSONValues(t *testing.T) {
	t.Parallel()

	var payload struct {
		Name string `json:"name"`
	}

	err := DecodeStrictJSON(strings.NewReader(`{"name":"alice"}{"name":"bob"}`), &payload)
	if !errors.Is(err, ErrExtraJSONValues) {
		t.Fatalf("DecodeStrictJSON() error = %v, want %v", err, ErrExtraJSONValues)
	}
}
