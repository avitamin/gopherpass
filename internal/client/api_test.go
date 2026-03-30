package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

func TestClientInjectsBearerToken(t *testing.T) {
	t.Parallel()

	var gotAuthorization string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{
		BaseURL:    server.URL,
		Token:      "opaque-session-token",
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	response, err := client.ListItems(context.Background())
	if err != nil {
		t.Fatalf("ListItems() error = %v", err)
	}

	if gotAuthorization != "Bearer opaque-session-token" {
		t.Fatalf("Authorization header = %q, want %q", gotAuthorization, "Bearer opaque-session-token")
	}

	if len(response.Items) != 0 {
		t.Fatalf("items len = %d, want 0", len(response.Items))
	}
}

func TestClientOmitsBearerTokenWhenSessionIsEmpty(t *testing.T) {
	t.Parallel()

	var gotAuthorization string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(domain.RegisterResponse{
			UserID:             "usr_123",
			EncryptionMetadata: supportedTestEncryptionMetadata(),
		})
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	response, err := client.Register(context.Background(), domain.RegisterRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if response.UserID != "usr_123" || response.EncryptionMetadata != supportedTestEncryptionMetadata() {
		t.Fatalf("register response = %+v", response)
	}

	if gotAuthorization != "" {
		t.Fatalf("Authorization header = %q, want empty", gotAuthorization)
	}
}

func TestNewRejectsNonHTTPSBaseURL(t *testing.T) {
	t.Parallel()

	_, err := New(Config{BaseURL: "http://example.com"})
	if err == nil {
		t.Fatal("New() error = nil, want validation error")
	}
	if !strings.Contains(err.Error(), "https") {
		t.Fatalf("New() error = %q, want https validation message", err)
	}
}

func TestClientUsesConfiguredTimeoutAndInsecureTLS(t *testing.T) {
	t.Parallel()

	client, err := New(Config{
		BaseURL:          "https://example.com",
		Timeout:          5 * time.Second,
		InsecureTLS:      true,
		AllowInsecureTLS: true,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if client.httpClient.Timeout != 5*time.Second {
		t.Fatalf("timeout = %v, want %v", client.httpClient.Timeout, 5*time.Second)
	}

	transport, ok := client.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", client.httpClient.Transport)
	}
	if transport.TLSClientConfig == nil || !transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("TLSClientConfig.InsecureSkipVerify = false, want true")
	}
}

func TestNewRejectsInsecureTLSWithoutOptIn(t *testing.T) {
	t.Parallel()

	_, err := New(Config{
		BaseURL:     "https://example.com",
		InsecureTLS: true,
	})
	if err == nil {
		t.Fatal("New() error = nil, want policy error")
	}
	if !strings.Contains(err.Error(), "explicit opt-in") {
		t.Fatalf("New() error = %q, want explicit opt-in message", err)
	}
}

func TestNewAllowsInsecureTLSWithOptInAndWarns(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	client, err := New(Config{
		BaseURL:          "https://example.com",
		InsecureTLS:      true,
		AllowInsecureTLS: true,
		WarningWriter:    &stderr,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("warning = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}

	transport, ok := client.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", client.httpClient.Transport)
	}
	if transport.TLSClientConfig == nil || !transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("TLSClientConfig.InsecureSkipVerify = false, want true")
	}
}

func TestClientSetToken(t *testing.T) {
	t.Parallel()

	client, err := New(Config{BaseURL: "https://example.com"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	client.SetToken("opaque-session-token")
	if client.token != "opaque-session-token" {
		t.Fatalf("token = %q, want %q", client.token, "opaque-session-token")
	}
}

func TestClientLogin(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/auth/login" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/auth/login")
		}

		var req domain.LoginRequest
		req = decodeRequestJSON[domain.LoginRequest](t, r)
		if req.Username != "alice" || req.Password != "secret" {
			t.Fatalf("login request = %+v", req)
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(domain.LoginResponse{
			Token:              "opaque-session-token",
			ExpiresAt:          time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
			EncryptionMetadata: supportedTestEncryptionMetadata(),
		})
	})

	client := newTestClient(t, server.URL, server.Client(), "")
	response, err := client.Login(context.Background(), domain.LoginRequest{
		Username: "alice",
		Password: "secret",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	if response.Token != "opaque-session-token" {
		t.Fatalf("token = %q, want %q", response.Token, "opaque-session-token")
	}
	if response.EncryptionMetadata != supportedTestEncryptionMetadata() {
		t.Fatalf("encryption metadata = %+v, want %+v", response.EncryptionMetadata, supportedTestEncryptionMetadata())
	}
}

func TestClientLogout(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/auth/logout" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/auth/logout")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer opaque-session-token" {
			t.Fatalf("Authorization header = %q, want %q", got, "Bearer opaque-session-token")
		}

		w.WriteHeader(http.StatusNoContent)
	})

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	if err := client.Logout(context.Background()); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
}

func TestClientCreateItem(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/items" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/items")
		}

		var req domain.CreateItemRequest
		req = decodeRequestJSON[domain.CreateItemRequest](t, r)
		if req.Type != domain.ItemTypeText || req.Ciphertext != "ciphertext" || req.Nonce != "nonce" {
			t.Fatalf("create item request = %+v", req)
		}

		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(domain.CreateItemResponse{
			ID:        "itm_123",
			Version:   1,
			CreatedAt: time.Date(2026, 3, 24, 11, 0, 0, 0, time.UTC),
			UpdatedAt: time.Date(2026, 3, 24, 11, 0, 0, 0, time.UTC),
		})
	})

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	response, err := client.CreateItem(context.Background(), domain.CreateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext",
		Nonce:      "nonce",
	})
	if err != nil {
		t.Fatalf("CreateItem() error = %v", err)
	}

	if response.ID != "itm_123" || response.Version != 1 {
		t.Fatalf("create item response = %+v", response)
	}
}

func TestClientGetItem(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodGet)
		}
		if r.URL.Path != "/api/v1/items/itm_123" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/items/itm_123")
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(domain.ItemEnvelope{
			ID:         "itm_123",
			Type:       domain.ItemTypeText,
			Ciphertext: "ciphertext",
			Nonce:      "nonce",
			Version:    3,
		})
	})

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	response, err := client.GetItem(context.Background(), "itm_123")
	if err != nil {
		t.Fatalf("GetItem() error = %v", err)
	}

	if response.ID != "itm_123" || response.Version != 3 {
		t.Fatalf("get item response = %+v", response)
	}
}

func TestClientUpdateItem(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPut)
		}
		if r.URL.Path != "/api/v1/items/itm_123" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/items/itm_123")
		}

		var req domain.UpdateItemRequest
		req = decodeRequestJSON[domain.UpdateItemRequest](t, r)
		if req.Type != domain.ItemTypeText || req.Version != 3 {
			t.Fatalf("update item request = %+v", req)
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(domain.UpdateItemResponse{
			ID:        "itm_123",
			Version:   4,
			UpdatedAt: time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
		})
	})

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	response, err := client.UpdateItem(context.Background(), "itm_123", domain.UpdateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext",
		Nonce:      "nonce",
		Version:    3,
	})
	if err != nil {
		t.Fatalf("UpdateItem() error = %v", err)
	}

	if response.ID != "itm_123" || response.Version != 4 {
		t.Fatalf("update item response = %+v", response)
	}
}

func TestClientDeleteItemUsesVersionQuery(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodDelete)
		}
		if r.URL.Path != "/root/api/v1/items/itm_123" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/root/api/v1/items/itm_123")
		}
		if got := r.URL.Query().Get("version"); got != "4" {
			t.Fatalf("version query = %q, want %q", got, "4")
		}

		w.WriteHeader(http.StatusNoContent)
	})

	client := newTestClient(t, server.URL+"/root/", server.Client(), "opaque-session-token")
	if err := client.DeleteItem(context.Background(), "itm_123", 4); err != nil {
		t.Fatalf("DeleteItem() error = %v", err)
	}
}

func TestClientReturnsStructuredAPIError(t *testing.T) {
	t.Parallel()

	server := newJSONTLSServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(domain.ErrorResponse{
			Error:   domain.ErrorCodeVersionConflict,
			Message: "stale version",
		})
	})

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	_, err := client.UpdateItem(context.Background(), "itm_123", domain.UpdateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext",
		Nonce:      "nonce",
		Version:    3,
	})
	if err == nil {
		t.Fatal("UpdateItem() error = nil, want APIError")
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusConflict {
		t.Fatalf("status code = %d, want %d", apiErr.StatusCode, http.StatusConflict)
	}
	if apiErr.Code != domain.ErrorCodeVersionConflict {
		t.Fatalf("error code = %q, want %q", apiErr.Code, domain.ErrorCodeVersionConflict)
	}
	if apiErr.Message != "stale version" {
		t.Fatalf("message = %q, want %q", apiErr.Message, "stale version")
	}
	if apiErr.Error() != "version_conflict: stale version" {
		t.Fatalf("Error() = %q, want %q", apiErr.Error(), "version_conflict: stale version")
	}
}

func TestClientRejectsResponseWithUnknownFields(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"unexpected":true}`))
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	_, err := client.ListItems(context.Background())
	if err == nil {
		t.Fatal("ListItems() error = nil, want decode error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("ListItems() error = %q, want unknown field", err)
	}
}

func TestClientRejectsResponseWithMultipleJSONObjects(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}{"items":[]}`))
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	_, err := client.ListItems(context.Background())
	if err == nil {
		t.Fatal("ListItems() error = nil, want decode error")
	}
	if !strings.Contains(err.Error(), "single JSON object") {
		t.Fatalf("ListItems() error = %q, want single JSON object message", err)
	}
}

func TestClientReturnsHTTPStatusWhenErrorBodyIsNotJSON(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server.URL, server.Client(), "opaque-session-token")
	err := client.DeleteItem(context.Background(), "itm_123", 4)
	if err == nil {
		t.Fatal("DeleteItem() error = nil, want APIError")
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *APIError", err)
	}
	if apiErr.Message != http.StatusText(http.StatusInternalServerError) && apiErr.Message != "500 Internal Server Error" {
		t.Fatalf("message = %q, want fallback HTTP status", apiErr.Message)
	}
}

func TestAPIErrorErrorFormatting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  *APIError
		want string
	}{
		{
			name: "code and message",
			err:  &APIError{StatusCode: http.StatusConflict, Code: domain.ErrorCodeVersionConflict, Message: "stale version"},
			want: "version_conflict: stale version",
		},
		{
			name: "message only",
			err:  &APIError{StatusCode: http.StatusUnauthorized, Message: "unauthorized"},
			want: "unauthorized",
		},
		{
			name: "code only",
			err:  &APIError{StatusCode: http.StatusUnauthorized, Code: domain.ErrorCodeUnauthorized},
			want: "unauthorized",
		},
		{
			name: "status only",
			err:  &APIError{StatusCode: http.StatusBadGateway},
			want: "api request failed with status 502",
		},
		{
			name: "nil",
			err:  nil,
			want: "<nil>",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.err.Error(); got != tt.want {
				t.Fatalf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTransportForConfigLeavesTLSVerificationEnabledByDefault(t *testing.T) {
	t.Parallel()

	roundTripper := transportForConfig(false)
	transport, ok := roundTripper.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", roundTripper)
	}

	if transport.TLSClientConfig != nil && transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("TLSClientConfig.InsecureSkipVerify = true, want false")
	}

	cloned := transport.Clone()
	if cloned.TLSClientConfig != nil && cloned.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("cloned transport has insecure TLS enabled unexpectedly")
	}
}

func newTestClient(t *testing.T, baseURL string, httpClient *http.Client, token string) *Client {
	t.Helper()

	client, err := New(Config{
		BaseURL:    baseURL,
		Token:      token,
		HTTPClient: httpClient,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return client
}

func newJSONTLSServer(t *testing.T, handler func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

func mustDecodeJSON[T any](t *testing.T, r io.Reader) T {
	t.Helper()

	var decoded T
	if err := json.NewDecoder(r).Decode(&decoded); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}

	return decoded
}

func decodeRequestJSON[T any](t *testing.T, r *http.Request) T {
	t.Helper()

	defer r.Body.Close()

	return mustDecodeJSON[T](t, r.Body)
}
