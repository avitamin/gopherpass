package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	appcrypto "github.com/avitamin/gopherspass/internal/crypto"
	"github.com/avitamin/gopherspass/internal/domain"
)

func TestCommandRunnerAddLoginPasswordEncryptsBeforeSendAndMapsType(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	var captured domain.CreateItemRequest
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/items" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/items")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer opaque-session-token" {
			t.Fatalf("Authorization header = %q, want %q", got, "Bearer opaque-session-token")
		}

		decodeClientRequestJSON(t, r, &captured)
		if captured.Type != domain.ItemTypeLoginPassword {
			t.Fatalf("type = %q, want %q", captured.Type, domain.ItemTypeLoginPassword)
		}

		plaintext, err := decryptTestPayload(supportedTestEncryptionMetadata(), "master-secret", captured.Ciphertext, captured.Nonce)
		if err != nil {
			t.Fatalf("decryptTestPayload() error = %v", err)
		}

		var payload loginPasswordPayload
		if err := json.Unmarshal(plaintext, &payload); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if payload.Title != "github" || payload.Login != "alice@example.com" || payload.Password != "secret-pass" || payload.Meta != "2FA enabled" {
			t.Fatalf("payload = %+v", payload)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(domain.CreateItemResponse{
			ID:        "itm_123",
			Version:   1,
			CreatedAt: time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC),
			UpdatedAt: time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC),
		})
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(prompt string) (string, error) {
			if prompt != "master password: " {
				t.Fatalf("prompt = %q, want %q", prompt, "master password: ")
			}
			return "master-secret", nil
		},
	})

	code := runner.Run([]string{
		"add", "login-password",
		"--title", "github",
		"--login", "alice@example.com",
		"--password", "secret-pass",
		"--meta", "2FA enabled",
		"--insecure",
	})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}
	if stdout.String() != "item created\nid: itm_123\nversion: 1\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
	if strings.Contains(captured.Ciphertext, "secret-pass") {
		t.Fatal("ciphertext contains plaintext password")
	}
}

func TestCommandRunnerAddFileMapsToBinary(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	tempDir := t.TempDir()
	filePath := tempDir + "/id_ed25519"
	if err := os.WriteFile(filePath, []byte("private-key-bytes"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request domain.CreateItemRequest
		decodeClientRequestJSON(t, r, &request)
		if request.Type != domain.ItemTypeBinary {
			t.Fatalf("type = %q, want %q", request.Type, domain.ItemTypeBinary)
		}

		plaintext, err := decryptTestPayload(supportedTestEncryptionMetadata(), "master-secret", request.Ciphertext, request.Nonce)
		if err != nil {
			t.Fatalf("decryptTestPayload() error = %v", err)
		}

		var payload binaryPayload
		if err := json.Unmarshal(plaintext, &payload); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if payload.Title != "ssh key" || payload.Filename != "id_ed25519" || payload.Data != base64.StdEncoding.EncodeToString([]byte("private-key-bytes")) || payload.Meta != "prod host" {
			t.Fatalf("payload = %+v", payload)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(domain.CreateItemResponse{
			ID:        "itm_file",
			Version:   1,
			CreatedAt: time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC),
			UpdatedAt: time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC),
		})
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(string) (string, error) {
			return "master-secret", nil
		},
	})

	code := runner.Run([]string{
		"add", "file",
		"--title", "ssh key",
		"--path", filePath,
		"--meta", "prod host",
		"--insecure",
	})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}
	if stdout.String() != "item created\nid: itm_file\nversion: 1\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
}

func TestCommandRunnerGetDecryptsAfterFetch(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	plaintext, err := json.Marshal(textPayload{
		Title:   "server note",
		Content: "root access notes",
		Meta:    "sensitive",
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ciphertext, nonce, cliErr := encryptItemPayload(supportedTestEncryptionMetadata(), "master-secret", plaintext)
		if cliErr != nil {
			t.Fatalf("encryptItemPayload() error = %+v", cliErr)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.ItemEnvelope{
			ID:         "itm_123",
			Type:       domain.ItemTypeText,
			Ciphertext: ciphertext,
			Nonce:      nonce,
			Version:    3,
			CreatedAt:  time.Date(2026, 3, 24, 9, 0, 0, 0, time.UTC),
			UpdatedAt:  time.Date(2026, 3, 24, 11, 0, 0, 0, time.UTC),
		})
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(prompt string) (string, error) {
			if prompt != "master password: " {
				t.Fatalf("prompt = %q, want %q", prompt, "master password: ")
			}
			return "master-secret", nil
		},
	})

	code := runner.Run([]string{"get", "--id", "itm_123", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "type: text\n") || !strings.Contains(output, "title: server note\n") || !strings.Contains(output, "content: root access notes\n") || !strings.Contains(output, "meta: sensitive\n") {
		t.Fatalf("stdout = %q", output)
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
}

func TestCommandRunnerUpdateEncryptsBeforeSendAndHandlesVersionConflict(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	originalPayload, err := json.Marshal(textPayload{
		Title:   "server note",
		Content: "old content",
		Meta:    "sensitive",
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/items/itm_123":
			ciphertext, nonce, cliErr := encryptItemPayload(supportedTestEncryptionMetadata(), "master-secret", originalPayload)
			if cliErr != nil {
				t.Fatalf("encryptItemPayload() error = %+v", cliErr)
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.ItemEnvelope{
				ID:         "itm_123",
				Type:       domain.ItemTypeText,
				Ciphertext: ciphertext,
				Nonce:      nonce,
				Version:    3,
				CreatedAt:  time.Date(2026, 3, 24, 9, 0, 0, 0, time.UTC),
				UpdatedAt:  time.Date(2026, 3, 24, 11, 0, 0, 0, time.UTC),
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/items/itm_123":
			var request domain.UpdateItemRequest
			decodeClientRequestJSON(t, r, &request)
			if request.Type != domain.ItemTypeText || request.Version != 3 {
				t.Fatalf("request = %+v", request)
			}

			plaintext, err := decryptTestPayload(supportedTestEncryptionMetadata(), "master-secret", request.Ciphertext, request.Nonce)
			if err != nil {
				t.Fatalf("decryptTestPayload() error = %v", err)
			}

			var payload textPayload
			if err := json.Unmarshal(plaintext, &payload); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if payload.Title != "server note" || payload.Content != "new content" || payload.Meta != "sensitive" {
				t.Fatalf("payload = %+v", payload)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(domain.ErrorResponse{
				Error:   domain.ErrorCodeVersionConflict,
				Message: "stale version",
			})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(prompt string) (string, error) {
			if prompt != "master password: " {
				t.Fatalf("prompt = %q, want %q", prompt, "master password: ")
			}
			return "master-secret", nil
		},
	})

	code := runner.Run([]string{"update", "--id", "itm_123", "--content", "new content", "--insecure"})
	if code != exitCodeVersionConflict {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeVersionConflict)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\nversion conflict\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\nversion conflict\n")
	}
}

func TestCommandRunnerDeleteRequiresVersion(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	writeTestSession(t, store, "https://vault.example.test")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"delete", "--id", "itm_123", "--insecure"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != "item version is required\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), "item version is required\n")
	}
}

func TestCommandRunnerListPrintsSafeSummary(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.ListItemsResponse{
			Items: []domain.ItemSummary{
				{
					ID:        "itm_1",
					Type:      domain.ItemTypeLoginPassword,
					Version:   3,
					UpdatedAt: time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
				},
			},
		})
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"list", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "ID        TYPE            VERSION   UPDATED_AT\n") || !strings.Contains(output, "itm_1") || !strings.Contains(output, domain.ItemTypeLoginPassword) {
		t.Fatalf("stdout = %q", output)
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
}

func TestCommandRunnerAddTextJSON(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request domain.CreateItemRequest
		decodeClientRequestJSON(t, r, &request)
		if request.Type != domain.ItemTypeText {
			t.Fatalf("type = %q, want %q", request.Type, domain.ItemTypeText)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(domain.CreateItemResponse{
			ID:        "itm_text",
			Version:   1,
			CreatedAt: time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC),
			UpdatedAt: time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC),
		})
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(string) (string, error) {
			return "master-secret", nil
		},
	})

	code := runner.Run([]string{"add", "text", "--title", "note", "--content", "hello", "--output", "json", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}

	var payload itemCommandOutput
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload.Status != "item created" || payload.ID != "itm_text" || payload.Version != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
}

func TestCommandRunnerUpdateSuccess(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	originalPayload, err := json.Marshal(textPayload{
		Title:   "server note",
		Content: "old content",
		Meta:    "sensitive",
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/items/itm_123":
			ciphertext, nonce, cliErr := encryptItemPayload(supportedTestEncryptionMetadata(), "master-secret", originalPayload)
			if cliErr != nil {
				t.Fatalf("encryptItemPayload() error = %+v", cliErr)
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.ItemEnvelope{
				ID:         "itm_123",
				Type:       domain.ItemTypeText,
				Ciphertext: ciphertext,
				Nonce:      nonce,
				Version:    3,
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/items/itm_123":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.UpdateItemResponse{
				ID:        "itm_123",
				Version:   4,
				UpdatedAt: time.Date(2026, 3, 24, 12, 5, 0, 0, time.UTC),
			})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
		PasswordReader: func(string) (string, error) {
			return "master-secret", nil
		},
	})

	code := runner.Run([]string{"update", "--id", "itm_123", "--content", "new content", "--insecure"})
	if code != exitCodeSuccess {
		t.Fatalf("Run() exit code = %d, want %d, stderr = %q", code, exitCodeSuccess, stderr.String())
	}
	if stdout.String() != "item updated\nid: itm_123\nversion: 4\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\n")
	}
}

func TestDecodeItemViewAndFormatSupportAdditionalTypes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		itemType  string
		plaintext []byte
		wantParts []string
	}{
		{
			name:     "login password",
			itemType: domain.ItemTypeLoginPassword,
			plaintext: mustMarshalJSON(t, loginPasswordPayload{
				Title:    "github",
				Login:    "alice@example.com",
				Password: "secret",
				Meta:     "2FA",
			}),
			wantParts: []string{"type: login_password", "login: alice@example.com", "password: secret"},
		},
		{
			name:     "binary",
			itemType: domain.ItemTypeBinary,
			plaintext: mustMarshalJSON(t, binaryPayload{
				Title:    "ssh key",
				Filename: "id_ed25519",
				Data:     "YmFzZTY0",
				Meta:     "prod",
			}),
			wantParts: []string{"type: binary", "filename: id_ed25519", "data: YmFzZTY0"},
		},
		{
			name:     "card",
			itemType: domain.ItemTypeCard,
			plaintext: mustMarshalJSON(t, cardPayload{
				Title:  "primary card",
				Number: "4111111111111111",
				Holder: "ALICE DOE",
				Expiry: "12/28",
				CVV:    "123",
				Meta:   "travel",
			}),
			wantParts: []string{"type: card", "number: 4111111111111111", "cvv: 123"},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			item, err := decodeItemView(&domain.ItemEnvelope{
				ID:         "itm_123",
				Type:       tt.itemType,
				Ciphertext: "ciphertext",
				Nonce:      "nonce",
				Version:    3,
				UpdatedAt:  time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC),
			}, tt.plaintext)
			if err != nil {
				t.Fatalf("decodeItemView() error = %v", err)
			}

			output := formatItemText(item)
			for _, part := range tt.wantParts {
				if !strings.Contains(output, part) {
					t.Fatalf("formatItemText() = %q, want substring %q", output, part)
				}
			}
		})
	}
}

func TestBuildUpdatedPayloadSupportsBinaryAndCard(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	filePath := tempDir + "/updated.bin"
	if err := os.WriteFile(filePath, []byte("updated-bytes"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	binaryBytes, err := buildUpdatedPayload(itemView{
		Type:     domain.ItemTypeBinary,
		Title:    "old title",
		Filename: "old.bin",
		Data:     "b2xk",
		Meta:     "old meta",
	}, updateItemFlags{
		title: optionalString{value: "new title", set: true},
		meta:  optionalString{value: "new meta", set: true},
		path:  optionalString{value: filePath, set: true},
	})
	if err != nil {
		t.Fatalf("buildUpdatedPayload() binary error = %v", err)
	}

	var binaryItem binaryPayload
	if err := json.Unmarshal(binaryBytes, &binaryItem); err != nil {
		t.Fatalf("json.Unmarshal() binary error = %v", err)
	}
	if binaryItem.Title != "new title" || binaryItem.Filename != "updated.bin" || binaryItem.Data != base64.StdEncoding.EncodeToString([]byte("updated-bytes")) || binaryItem.Meta != "new meta" {
		t.Fatalf("binary payload = %+v", binaryItem)
	}

	cardBytes, err := buildUpdatedPayload(itemView{
		Type:   domain.ItemTypeCard,
		Title:  "old card",
		Number: "4111",
		Holder: "OLD",
		Expiry: "12/28",
		CVV:    "111",
		Meta:   "old",
	}, updateItemFlags{
		number: optionalString{value: "5555", set: true},
		holder: optionalString{value: "ALICE DOE", set: true},
		cvv:    optionalString{value: "999", set: true},
	})
	if err != nil {
		t.Fatalf("buildUpdatedPayload() card error = %v", err)
	}

	var cardItem cardPayload
	if err := json.Unmarshal(cardBytes, &cardItem); err != nil {
		t.Fatalf("json.Unmarshal() card error = %v", err)
	}
	if cardItem.Number != "5555" || cardItem.Holder != "ALICE DOE" || cardItem.CVV != "999" || cardItem.Title != "old card" {
		t.Fatalf("card payload = %+v", cardItem)
	}
}

func TestItemTypeRegistryCoversSupportedServerTypes(t *testing.T) {
	t.Parallel()

	for _, itemType := range domain.ItemTypes() {
		descriptor, ok := descriptorForServerType(itemType)
		if !ok {
			t.Fatalf("descriptorForServerType(%q) missing", itemType)
		}
		if descriptor.decode == nil {
			t.Fatalf("descriptorForServerType(%q).decode is nil", itemType)
		}
		if descriptor.format == nil {
			t.Fatalf("descriptorForServerType(%q).format is nil", itemType)
		}
		if descriptor.buildUpdate == nil {
			t.Fatalf("descriptorForServerType(%q).buildUpdate is nil", itemType)
		}
	}
}

func TestCLIItemTypeMappingsResolveToSupportedServerTypes(t *testing.T) {
	t.Parallel()

	for cliType, serverType := range cliToServerItemType {
		descriptor, ok := descriptorForCLIType(cliType)
		if !ok {
			t.Fatalf("descriptorForCLIType(%q) missing", cliType)
		}
		if descriptor.serverType != serverType {
			t.Fatalf("descriptorForCLIType(%q).serverType = %q, want %q", cliType, descriptor.serverType, serverType)
		}
		if !domain.IsSupportedItemType(serverType) {
			t.Fatalf("serverType %q is not supported", serverType)
		}
		if descriptor.parseAdd == nil {
			t.Fatalf("descriptorForCLIType(%q).parseAdd is nil", cliType)
		}
	}
}

func TestNewAuthenticatedClientRequiresSession(t *testing.T) {
	t.Parallel()

	runner := NewCommandRunner(CommandRunnerConfig{
		SessionStore: newTestSessionStore(t),
	})

	client, session, cliErr := runner.newAuthenticatedClient(commonFlags{
		server:   "https://vault.example.test",
		timeout:  defaultTimeout,
		output:   OutputText,
		insecure: true,
	})
	if client != nil || session != nil {
		t.Fatalf("client/session = (%v, %v), want nil", client, session)
	}
	if cliErr == nil {
		t.Fatal("cliErr = nil, want unauthorized error")
	}
	if cliErr.ExitCode != exitCodeAuth || cliErr.Message != "no active session" {
		t.Fatalf("cliErr = %+v", cliErr)
	}
}

func TestNewAuthenticatedClientRejectsUnsupportedEncryptionMetadataVersion(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	writeTestSessionWithMetadata(t, store, "https://vault.example.test", unsupportedTestEncryptionMetadata())

	runner := NewCommandRunner(CommandRunnerConfig{
		SessionStore: store,
	})

	client, session, cliErr := runner.newAuthenticatedClient(commonFlags{
		server:   "https://vault.example.test",
		timeout:  defaultTimeout,
		output:   OutputText,
		insecure: true,
	})
	if client != nil || session != nil {
		t.Fatalf("client/session = (%v, %v), want nil", client, session)
	}
	if cliErr == nil {
		t.Fatal("cliErr = nil, want unsupported metadata error")
	}
	if cliErr.ExitCode != exitCodeError || cliErr.Code != domain.ErrorCodeInternalError || cliErr.Message != "unsupported encryption metadata version" {
		t.Fatalf("cliErr = %+v", cliErr)
	}
}

func TestDeriveSessionEncryptionKeyUsesEncryptionMetadata(t *testing.T) {
	t.Parallel()

	sameSaltMetadata := supportedTestEncryptionMetadata()
	otherSaltMetadata := testEncryptionMetadata("fedcba9876543210", domain.EncryptionMetadataVersionV1)

	key1, err := deriveSessionEncryptionKey(sameSaltMetadata, "correct horse battery staple")
	if err != nil {
		t.Fatalf("deriveSessionEncryptionKey() first call error = %v", err)
	}
	key2, err := deriveSessionEncryptionKey(sameSaltMetadata, "correct horse battery staple")
	if err != nil {
		t.Fatalf("deriveSessionEncryptionKey() second call error = %v", err)
	}
	if !bytes.Equal(key1, key2) {
		t.Fatal("deriveSessionEncryptionKey() returned different keys for the same metadata")
	}

	otherKey, err := deriveSessionEncryptionKey(otherSaltMetadata, "correct horse battery staple")
	if err != nil {
		t.Fatalf("deriveSessionEncryptionKey() different salt error = %v", err)
	}
	if bytes.Equal(key1, otherKey) {
		t.Fatal("deriveSessionEncryptionKey() returned equal keys for different salts")
	}
}

func TestCommandRunnerListRejectsMismatchedServerOverride(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	writeTestSession(t, store, "https://vault.example.test")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"list", "--server", "https://other.example.test", "--insecure"})
	if code != exitCodeUsage {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != "server override must match active session server\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), "server override must match active session server\n")
	}
}

func TestCommandRunnerDeleteVersionConflict(t *testing.T) {
	t.Parallel()

	store := newTestSessionStore(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("method = %s, want %s", r.Method, http.MethodDelete)
		}
		if r.URL.Path != "/api/v1/items/itm_123" {
			t.Fatalf("path = %s, want %s", r.URL.Path, "/api/v1/items/itm_123")
		}
		if got := r.URL.Query().Get("version"); got != "3" {
			t.Fatalf("version query = %q, want %q", got, "3")
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(domain.ErrorResponse{
			Error:   domain.ErrorCodeVersionConflict,
			Message: "stale version",
		})
	}))
	t.Cleanup(server.Close)

	writeTestSession(t, store, server.URL)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := newInsecureCommandRunner(CommandRunnerConfig{
		Stdout:       &stdout,
		Stderr:       &stderr,
		SessionStore: store,
	})

	code := runner.Run([]string{"delete", "--id", "itm_123", "--version", "3", "--insecure"})
	if code != exitCodeVersionConflict {
		t.Fatalf("Run() exit code = %d, want %d", code, exitCodeVersionConflict)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() != insecureTLSWarningMessage+"\nversion conflict\n" {
		t.Fatalf("stderr = %q, want %q", stderr.String(), insecureTLSWarningMessage+"\nversion conflict\n")
	}
}

func writeTestSession(t *testing.T, store *SessionStore, serverURL string) {
	t.Helper()

	if err := store.Write(Session{
		Token:              "opaque-session-token",
		ServerURL:          serverURL,
		EncryptionMetadata: supportedTestEncryptionMetadata(),
	}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
}

func decryptTestPayload(metadata domain.EncryptionMetadata, password, ciphertext, nonce string) ([]byte, error) {
	key, err := deriveSessionEncryptionKey(metadata, password)
	if err != nil {
		return nil, err
	}

	return appcrypto.DecryptEnvelope(ciphertext, nonce, key)
}

func writeTestSessionWithMetadata(t *testing.T, store *SessionStore, serverURL string, metadata domain.EncryptionMetadata) {
	t.Helper()

	if err := store.Write(Session{
		Token:              "opaque-session-token",
		ServerURL:          serverURL,
		EncryptionMetadata: metadata,
	}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
}

func mustMarshalJSON(t *testing.T, value any) []byte {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	return data
}
