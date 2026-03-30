package domain

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestItemTypesMatchAPIContract(t *testing.T) {
	t.Parallel()

	got := ItemTypes()

	want := []string{
		"login_password",
		"text",
		"binary",
		"card",
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("item type %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestIsSupportedItemType(t *testing.T) {
	t.Parallel()

	for _, itemType := range ItemTypes() {
		if !IsSupportedItemType(itemType) {
			t.Fatalf("IsSupportedItemType(%q) = false, want true", itemType)
		}
	}

	if IsSupportedItemType("unknown") {
		t.Fatal(`IsSupportedItemType("unknown") = true, want false`)
	}
}

func TestErrorCodesMatchAPIContract(t *testing.T) {
	t.Parallel()

	got := []string{
		ErrorCodeInvalidRequest,
		ErrorCodeInvalidCredentials,
		ErrorCodeUnauthorized,
		ErrorCodeForbidden,
		ErrorCodeNotFound,
		ErrorCodeVersionConflict,
		ErrorCodeInternalError,
		ErrorCodeUsernameTaken,
	}

	want := []string{
		"invalid_request",
		"invalid_credentials",
		"unauthorized",
		"forbidden",
		"not_found",
		"version_conflict",
		"internal_error",
		"username_taken",
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("error code %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestLoginResponseJSONShape(t *testing.T) {
	t.Parallel()

	expiresAt := time.Date(2026, time.March, 23, 12, 0, 0, 0, time.UTC)
	payload, err := json.Marshal(LoginResponse{
		Token:     "opaque-session-token",
		ExpiresAt: expiresAt,
		EncryptionMetadata: EncryptionMetadata{
			Version: EncryptionMetadataVersionV1,
			Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
		},
	})
	if err != nil {
		t.Fatalf("marshal login response: %v", err)
	}

	want := `{"token":"opaque-session-token","expires_at":"2026-03-23T12:00:00Z","encryption_metadata":{"version":1,"salt":"MDEyMzQ1Njc4OWFiY2RlZg"}}`
	if string(payload) != want {
		t.Fatalf("json = %s, want %s", payload, want)
	}
}

func TestRegisterResponseJSONShape(t *testing.T) {
	t.Parallel()

	payload, err := json.Marshal(RegisterResponse{
		UserID: "usr_123",
		EncryptionMetadata: EncryptionMetadata{
			Version: EncryptionMetadataVersionV1,
			Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
		},
	})
	if err != nil {
		t.Fatalf("marshal register response: %v", err)
	}

	want := `{"user_id":"usr_123","encryption_metadata":{"version":1,"salt":"MDEyMzQ1Njc4OWFiY2RlZg"}}`
	if string(payload) != want {
		t.Fatalf("json = %s, want %s", payload, want)
	}
}

func TestItemEnvelopeJSONShape(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, time.March, 23, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, time.March, 23, 12, 0, 0, 0, time.UTC)

	payload, err := json.Marshal(ItemEnvelope{
		ID:         "itm_123",
		Type:       ItemTypeLoginPassword,
		Ciphertext: "base64...",
		Nonce:      "base64...",
		Version:    3,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	})
	if err != nil {
		t.Fatalf("marshal item envelope: %v", err)
	}

	want := `{"id":"itm_123","type":"login_password","ciphertext":"base64...","nonce":"base64...","version":3,"created_at":"2026-03-23T10:00:00Z","updated_at":"2026-03-23T12:00:00Z"}`
	if string(payload) != want {
		t.Fatalf("json = %s, want %s", payload, want)
	}
}

func TestDeleteItemRequestVersionContract(t *testing.T) {
	t.Parallel()

	field, ok := reflect.TypeOf(DeleteItemRequest{}).FieldByName("Version")
	if !ok {
		t.Fatal("DeleteItemRequest.Version field is missing")
	}

	if field.Type.Kind() != reflect.Int64 {
		t.Fatalf("Version type = %s, want int64", field.Type)
	}

	if got := field.Tag.Get("form"); got != "version" {
		t.Fatalf("form tag = %q, want %q", got, "version")
	}

	if got := field.Tag.Get("json"); got != "version" {
		t.Fatalf("json tag = %q, want %q", got, "version")
	}
}
