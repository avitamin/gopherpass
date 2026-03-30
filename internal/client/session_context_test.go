package client

import "testing"

func TestSessionContextUsesStoredRuntimeState(t *testing.T) {
	t.Parallel()

	session := Session{
		Token:     "opaque-session-token",
		ServerURL: "https://vault.example.test",
	}

	context, err := session.Context()
	if err != nil {
		t.Fatalf("Context() error = %v", err)
	}

	if context.Token != session.Token {
		t.Fatalf("Token = %q, want %q", context.Token, session.Token)
	}
	if context.ServerURL != session.ServerURL {
		t.Fatalf("ServerURL = %q, want %q", context.ServerURL, session.ServerURL)
	}
}

func TestSessionContextRejectsInvalidSession(t *testing.T) {
	t.Parallel()

	_, err := (Session{}).Context()
	if err == nil {
		t.Fatal("Context() error = nil, want validation error")
	}
}
