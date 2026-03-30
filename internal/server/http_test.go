package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

const authLimiterLeakDetectionKeyCount = 10000

func TestAuthLimiterExpiredUniqueKeysBoundedState(t *testing.T) {
	t.Parallel()

	limiter := newAuthLimiter()
	baseTime := time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC)

	for i := 0; i < authLimiterLeakDetectionKeyCount; i++ {
		key := fmt.Sprintf("%s:192.0.2.%d", domain.LoginEndpoint.Path, i)
		now := baseTime.Add(time.Duration(i) * (authThrottleWindow + time.Second))
		if !limiter.allow(key, now) {
			t.Fatalf("allow(%q) = false, want true", key)
		}
	}

	if got := len(limiter.buckets); got > authThrottleLimit {
		t.Fatalf("authLimiter retained %d buckets after %d expired unique keys, want bounded state <= %d", got, authLimiterLeakDetectionKeyCount, authThrottleLimit)
	}
}

func TestNewHandlerSupportsHealthz(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	NewHandler(nil).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestHandlerHealthz(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response domain.HealthResponse
	response = decodeResponseJSON[domain.HealthResponse](t, recorder)

	if response.Status != "ok" {
		t.Fatalf("status payload = %q, want ok", response.Status)
	}
}

func TestHandlerHealthzRejectsMethodNotAllowed(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/healthz", nil)

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest)

	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("Allow header = %q, want %q", got, http.MethodGet)
	}
}

func TestHandlerHealthzRejectsHead(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodHead, "/healthz", nil)

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest)

	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("Allow header = %q, want %q", got, http.MethodGet)
	}
}

func TestHandlerReturnsJSONNotFound(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
}

func TestHandlerReturnsJSONNotFoundForTrailingSlash(t *testing.T) {
	t.Parallel()

	endpoints := []string{
		"/healthz/",
		"/api/v1/items/",
		"/api/v1/items/itm_123/",
	}

	for _, endpoint := range endpoints {
		endpoint := endpoint
		t.Run(endpoint, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, endpoint, nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestHandlerCanonicalPathGuardPreventsServeMuxPathCleaning(t *testing.T) {
	t.Parallel()

	rawMuxHandler := &httpHandler{authLimiter: newAuthLimiter()}
	rawMux := rawMuxHandler.newServeMux()
	guardedHandler := newHandler(authActions{}, itemActions{})

	paths := []string{
		"//healthz",
		"/./healthz",
		"/api/v1/items/../itm_123",
	}

	for _, requestPath := range paths {
		requestPath := requestPath
		t.Run(requestPath, func(t *testing.T) {
			t.Parallel()

			rawRecorder := httptest.NewRecorder()
			rawMux.ServeHTTP(rawRecorder, newRequestWithPath(http.MethodGet, requestPath))
			if rawRecorder.Code == http.StatusNotFound {
				t.Fatalf("raw ServeMux status = %d, want behavior different from guarded JSON 404", rawRecorder.Code)
			}

			guardedRecorder := httptest.NewRecorder()
			guardedHandler.ServeHTTP(guardedRecorder, newRequestWithPath(http.MethodGet, requestPath))
			assertErrorResponse(t, guardedRecorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestHandlerReturnsJSONNotFoundForEscapedSlashInItemID(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/items/itm%2F123", nil)

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
}

func TestServeMuxDirectlyNormalizesNonCanonicalPaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantPath   string
	}{
		{name: "double slash", method: http.MethodGet, target: "//healthz", wantStatus: http.StatusTemporaryRedirect, wantPath: "/healthz"},
		{name: "dot segment", method: http.MethodGet, target: "/api/v1/./auth/login", wantStatus: http.StatusTemporaryRedirect, wantPath: "/api/v1/auth/login"},
		{name: "dot dot segment", method: http.MethodGet, target: "/api/v1/auth/../auth/login", wantStatus: http.StatusTemporaryRedirect, wantPath: "/api/v1/auth/login"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := &httpHandler{authLimiter: newAuthLimiter()}
			h.mux = h.newServeMux()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.target, nil)

			h.mux.ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.wantStatus)
			}
			if got := recorder.Header().Get("Location"); got != tc.wantPath {
				t.Fatalf("Location = %q, want %q", got, tc.wantPath)
			}
		})
	}
}

func TestHandlerRejectsNonCanonicalPathsBeforeServeMux(t *testing.T) {
	t.Parallel()

	cases := []string{
		"//healthz",
		"/api/v1/./auth/login",
		"/api/v1/auth/../auth/login",
	}

	for _, target := range cases {
		target := target
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, target, nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestServeMuxDoesNotNormalizeEncodedDotSegments(t *testing.T) {
	t.Parallel()

	cases := []string{
		"/api/v1/%2e/auth/login",
		"/api/v1/auth/%2e%2e/auth/login",
	}

	for _, target := range cases {
		target := target
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			h := &httpHandler{authLimiter: newAuthLimiter()}
			h.mux = h.newServeMux()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, target, nil)

			h.mux.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
			}
		})
	}
}

func TestHandlerRejectsEncodedDotSegmentsBeforeServeMux(t *testing.T) {
	t.Parallel()

	cases := []string{
		"/api/v1/%2e/auth/login",
		"/api/v1/auth/%2e%2e/auth/login",
	}

	for _, target := range cases {
		target := target
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, target, nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestHandlerRejectsNonCanonicalPathsBeforeServeMuxForOtherMethods(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		method string
		target string
	}{
		{name: "post double slash", method: http.MethodPost, target: "//api/v1/auth/login"},
		{name: "delete dot segment", method: http.MethodDelete, target: "/api/v1/items/./itm_123?version=1"},
		{name: "options dot dot segment", method: http.MethodOptions, target: "/api/v1/auth/../auth/login"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.target, nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestServeMuxDirectlyNormalizesMalformedPathsForOtherMethods(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantPath   string
	}{
		{name: "post double slash", method: http.MethodPost, target: "//api/v1/auth/login", wantStatus: http.StatusTemporaryRedirect, wantPath: "/api/v1/auth/login"},
		{name: "delete dot segment", method: http.MethodDelete, target: "/api/v1/items/./itm_123?version=1", wantStatus: http.StatusTemporaryRedirect, wantPath: "/api/v1/items/itm_123?version=1"},
		{name: "options dot dot segment", method: http.MethodOptions, target: "/api/v1/auth/../auth/login", wantStatus: http.StatusTemporaryRedirect, wantPath: "/api/v1/auth/login"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := &httpHandler{authLimiter: newAuthLimiter()}
			h.mux = h.newServeMux()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.target, nil)

			h.mux.ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.wantStatus)
			}
			if got := recorder.Header().Get("Location"); got != tc.wantPath {
				t.Fatalf("Location = %q, want %q", got, tc.wantPath)
			}
		})
	}
}

func TestHandlerRejectsMalformedPathsBeforeServeMuxForAnyMethod(t *testing.T) {
	t.Parallel()

	cases := []struct {
		method string
		target string
	}{
		{method: http.MethodGet, target: "//healthz"},
		{method: http.MethodPost, target: "//healthz"},
		{method: http.MethodOptions, target: "//healthz"},
		{method: http.MethodOptions, target: "/api/v1/auth/../auth/login"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.target, nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestServeMuxCanonicalizationWouldChangeRoutingContract(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		path         string
		wantLocation string
	}{
		{name: "double slash healthz", path: "//healthz", wantLocation: "/healthz"},
		{name: "dot segment healthz", path: "/./healthz", wantLocation: "/healthz"},
		{name: "double slash item resource", path: "/api/v1/items//itm_123", wantLocation: "/api/v1/items/itm_123"},
		{name: "dot segment auth route", path: "/api/v1/items/../auth/login", wantLocation: "/api/v1/auth/login"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := &httpHandler{authLimiter: newAuthLimiter()}
			rawMux := h.newServeMux()

			rawRecorder := httptest.NewRecorder()
			rawRequest := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rawMux.ServeHTTP(rawRecorder, rawRequest)

			if rawRecorder.Code < 300 || rawRecorder.Code >= 400 {
				t.Fatalf("raw ServeMux status = %d, want redirect for path %q", rawRecorder.Code, tc.path)
			}
			if got := rawRecorder.Header().Get("Location"); got != tc.wantLocation {
				t.Fatalf("raw ServeMux Location = %q, want %q", got, tc.wantLocation)
			}

			guardedRecorder := httptest.NewRecorder()
			guardedRequest := httptest.NewRequest(http.MethodGet, tc.path, nil)
			newHandler(authActions{}, itemActions{}).ServeHTTP(guardedRecorder, guardedRequest)

			assertErrorResponse(t, guardedRecorder, http.StatusNotFound, domain.ErrorCodeNotFound)
		})
	}
}

func TestHandlerAuthEndpointsRejectMethodNotAllowed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		method string
		path   string
		allow  string
	}{
		{name: "register", method: http.MethodGet, path: domain.RegisterEndpoint.Path, allow: domain.RegisterEndpoint.Method},
		{name: "login", method: http.MethodGet, path: domain.LoginEndpoint.Path, allow: domain.LoginEndpoint.Method},
		{name: "logout", method: http.MethodGet, path: domain.LogoutEndpoint.Path, allow: domain.LogoutEndpoint.Method},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.path, nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest)

			if got := recorder.Header().Get("Allow"); got != tc.allow {
				t.Fatalf("Allow header = %q, want %q", got, tc.allow)
			}
		})
	}
}

func TestHandlerRegister(t *testing.T) {
	t.Parallel()

	var gotUsername string
	var gotPassword string
	handler := newHandler(authActions{
		createUser: func(_ context.Context, username, password string) (*User, error) {
			gotUsername = username
			gotPassword = password
			return &User{
				ID: "usr_123",
				EncryptionMetadata: domain.EncryptionMetadata{
					Version: domain.EncryptionMetadataVersionV1,
					Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
				},
			}, nil
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}

	if gotUsername != "alice" || gotPassword != "correct horse battery staple" {
		t.Fatalf("createUser args = (%q, %q), want (%q, %q)", gotUsername, gotPassword, "alice", "correct horse battery staple")
	}

	var response domain.RegisterResponse
	response = decodeResponseJSON[domain.RegisterResponse](t, recorder)

	if response.UserID != "usr_123" {
		t.Fatalf("user_id = %q, want %q", response.UserID, "usr_123")
	}
	if response.EncryptionMetadata != (domain.EncryptionMetadata{
		Version: domain.EncryptionMetadataVersionV1,
		Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
	}) {
		t.Fatalf("encryption_metadata = %+v", response.EncryptionMetadata)
	}
}

func TestHandlerRegisterRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"","password":"secret"}`))

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerRegisterRejectsShortPassword(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		createUser: func(context.Context, string, string) (*User, error) {
			t.Fatal("createUser should not be called for a short registration password")
			return nil, nil
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"short"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerRegisterRejectsWhitespaceOnlyPassword(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		createUser: func(context.Context, string, string) (*User, error) {
			t.Fatal("createUser should not be called for a whitespace-only registration password")
			return nil, nil
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"        "}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerRegisterRejectsUsernameTakenWithoutRevealingExistence(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		createUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrUsernameTaken
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerLoginResponsesAreUniformForUnknownAndExistingUsers(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		authenticateUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrInvalidCredentials
		},
	}, itemActions{})

	cases := []struct {
		name string
		body string
	}{
		{name: "unknown user", body: `{"username":"unknown","password":"wrong"}`},
		{name: "existing user", body: `{"username":"alice","password":"wrong"}`},
	}

	var firstResponse domain.ErrorResponse
	for i, tc := range cases {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(tc.body))

		handler.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d, want %d", tc.name, recorder.Code, http.StatusUnauthorized)
		}

		var response domain.ErrorResponse
		response = decodeResponseJSON[domain.ErrorResponse](t, recorder)

		if response.Error != domain.ErrorCodeInvalidCredentials {
			t.Fatalf("%s error code = %q, want %q", tc.name, response.Error, domain.ErrorCodeInvalidCredentials)
		}
		if response.Message == "" {
			t.Fatalf("%s error message is empty", tc.name)
		}

		if i == 0 {
			firstResponse = response
			continue
		}

		if response != firstResponse {
			t.Fatalf("login error response = %+v, want %+v", response, firstResponse)
		}
	}
}

func TestHandlerRegisterThrottlesRepeatedAttempts(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		createUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrUsernameTaken
		},
	}, itemActions{})

	for i := 0; i < authThrottleLimit; i++ {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

		handler.ServeHTTP(recorder, request)

		assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusTooManyRequests, domain.ErrorCodeInvalidRequest)
}

func TestHandlerLoginThrottlesRepeatedAttempts(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		authenticateUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrInvalidCredentials
		},
	}, itemActions{})

	for i := 0; i < authThrottleLimit; i++ {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"wrong"}`))

		handler.ServeHTTP(recorder, request)

		assertErrorResponse(t, recorder, http.StatusUnauthorized, domain.ErrorCodeInvalidCredentials)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"wrong"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusTooManyRequests, domain.ErrorCodeInvalidRequest)
}

// This benchmark is an intentional leak detector for the current authLimiter implementation.
// It advances time past the throttle window on every unique key, so expired buckets should not
// accumulate without bound in a bounded-state implementation.
func BenchmarkAuthLimiterExpiredUniqueKeysBoundedState(b *testing.B) {
	limiter := newAuthLimiter()
	baseTime := time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < authLimiterLeakDetectionKeyCount; i++ {
		key := fmt.Sprintf("%s:192.0.2.%d", domain.LoginEndpoint.Path, i)
		now := baseTime.Add(time.Duration(i) * (authThrottleWindow + time.Second))
		if !limiter.allow(key, now) {
			b.Fatalf("allow(%q) = false, want true", key)
		}
	}

	b.StopTimer()

	if got := len(limiter.buckets); got > authThrottleLimit {
		b.Fatalf("authLimiter retained %d buckets after %d expired unique keys, want bounded state <= %d", got, authLimiterLeakDetectionKeyCount, authThrottleLimit)
	}
}

func TestHandlerLogin(t *testing.T) {
	t.Parallel()

	expiresAt := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	handler := newHandler(authActions{
		authenticateUser: func(_ context.Context, username, password string) (*User, error) {
			if username != "alice" || password != "correct horse battery staple" {
				t.Fatalf("AuthenticateUser() args = (%q, %q)", username, password)
			}

			return &User{
				ID: "usr_123",
				EncryptionMetadata: domain.EncryptionMetadata{
					Version: domain.EncryptionMetadataVersionV1,
					Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
				},
			}, nil
		},
		createSession: func(_ context.Context, userID string) (*Session, error) {
			if userID != "usr_123" {
				t.Fatalf("CreateSession() userID = %q, want %q", userID, "usr_123")
			}

			return &Session{
				Token:     "opaque-session-token",
				ExpiresAt: expiresAt,
			}, nil
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response domain.LoginResponse
	response = decodeResponseJSON[domain.LoginResponse](t, recorder)

	if response.Token != "opaque-session-token" {
		t.Fatalf("token = %q, want %q", response.Token, "opaque-session-token")
	}

	if !response.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("expires_at = %v, want %v", response.ExpiresAt, expiresAt)
	}
	if response.EncryptionMetadata != (domain.EncryptionMetadata{
		Version: domain.EncryptionMetadataVersionV1,
		Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
	}) {
		t.Fatalf("encryption_metadata = %+v", response.EncryptionMetadata)
	}
}

func TestHandlerLoginRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"secret","extra":true}`))

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerLoginRejectsInvalidCredentials(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		authenticateUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrInvalidCredentials
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"wrong password"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusUnauthorized, domain.ErrorCodeInvalidCredentials)
}

func TestHandlerLoginHandlesSessionCreationFailure(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		authenticateUser: func(context.Context, string, string) (*User, error) {
			return &User{
				ID: "usr_123",
				EncryptionMetadata: domain.EncryptionMetadata{
					Version: domain.EncryptionMetadataVersionV1,
					Salt:    "MDEyMzQ1Njc4OWFiY2RlZg",
				},
			}, nil
		},
		createSession: func(context.Context, string) (*Session, error) {
			return nil, errors.New("boom")
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"secret"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusInternalServerError, domain.ErrorCodeInternalError)
}

func TestHandlerLogout(t *testing.T) {
	t.Parallel()

	var deletedToken string
	handler := newHandler(authActions{
		getSession: func(_ context.Context, token string) (*Session, error) {
			if token != "opaque-session-token" {
				t.Fatalf("GetSession() token = %q, want %q", token, "opaque-session-token")
			}

			return &Session{Token: token, UserID: "usr_123"}, nil
		},
		deleteSession: func(_ context.Context, token string) error {
			deletedToken = token
			return nil
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}

	if deletedToken != "opaque-session-token" {
		t.Fatalf("deleteSession token = %q, want %q", deletedToken, "opaque-session-token")
	}

	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func TestHandlerLogoutRejectsUnauthorized(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		getSession: func(context.Context, string) (*Session, error) {
			return nil, ErrUnauthorized
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	request.Header.Set("Authorization", "Bearer expired-token")

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusUnauthorized, domain.ErrorCodeUnauthorized)
}

func TestHandlerLogoutRejectsMissingAuthorizationHeader(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)

	newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusUnauthorized, domain.ErrorCodeUnauthorized)
}

func TestHandlerLogoutHandlesDeleteFailure(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		getSession: func(context.Context, string) (*Session, error) {
			return &Session{Token: "opaque-session-token", UserID: "usr_123"}, nil
		},
		deleteSession: func(context.Context, string) error {
			return errors.New("boom")
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusInternalServerError, domain.ErrorCodeInternalError)
}

func TestHandlerUsesJSONErrorsForInternalFailures(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		createUser: func(context.Context, string, string) (*User, error) {
			return nil, errors.New("boom")
		},
	}, itemActions{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusInternalServerError, domain.ErrorCodeInternalError)
}

func TestHandlerCreateItemAuthorized(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	handler := newHandler(authActions{
		getSession: func(_ context.Context, token string) (*Session, error) {
			if token != "opaque-session-token" {
				t.Fatalf("GetSession() token = %q, want %q", token, "opaque-session-token")
			}

			return &Session{Token: token, UserID: "usr_123"}, nil
		},
	}, itemActions{
		createItem: func(_ context.Context, userID string, req domain.CreateItemRequest) (*Item, error) {
			if userID != "usr_123" {
				t.Fatalf("CreateItem() userID = %q, want %q", userID, "usr_123")
			}
			if req.Type != domain.ItemTypeLoginPassword || req.Ciphertext != "ciphertext-1" || req.Nonce != "nonce-1" {
				t.Fatalf("CreateItem() request = %+v", req)
			}

			return &Item{
				ID:        "itm_123",
				UserID:    userID,
				Type:      req.Type,
				Version:   1,
				CreatedAt: now,
				UpdatedAt: now,
			}, nil
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/items", bytes.NewBufferString(`{"type":"login_password","ciphertext":"ciphertext-1","nonce":"nonce-1"}`))
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}

	var response domain.CreateItemResponse
	response = decodeResponseJSON[domain.CreateItemResponse](t, recorder)

	if response.ID != "itm_123" {
		t.Fatalf("id = %q, want %q", response.ID, "itm_123")
	}
	if response.Version != 1 {
		t.Fatalf("version = %d, want %d", response.Version, 1)
	}
	if !response.CreatedAt.Equal(now) || !response.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps = (%v, %v), want (%v, %v)", response.CreatedAt, response.UpdatedAt, now, now)
	}
}

func TestHandlerListItemsAuthorizedSafeSummary(t *testing.T) {
	t.Parallel()

	updatedAt := time.Date(2026, 3, 24, 12, 5, 0, 0, time.UTC)
	handler := newHandler(authActions{
		getSession: func(context.Context, string) (*Session, error) {
			return &Session{UserID: "usr_123"}, nil
		},
	}, itemActions{
		listItems: func(_ context.Context, userID string) ([]domain.ItemSummary, error) {
			if userID != "usr_123" {
				t.Fatalf("ListItems() userID = %q, want %q", userID, "usr_123")
			}

			return []domain.ItemSummary{
				{
					ID:        "itm_123",
					Type:      domain.ItemTypeText,
					Version:   3,
					UpdatedAt: updatedAt,
				},
			}, nil
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/items", nil)
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if body := recorder.Body.String(); strings.Contains(body, `"ciphertext"`) || strings.Contains(body, `"nonce"`) {
		t.Fatalf("list body exposes protected fields: %s", body)
	}

	var response domain.ListItemsResponse
	response = decodeResponseJSON[domain.ListItemsResponse](t, recorder)

	if len(response.Items) != 1 {
		t.Fatalf("items len = %d, want %d", len(response.Items), 1)
	}
	if response.Items[0].ID != "itm_123" || response.Items[0].Type != domain.ItemTypeText || response.Items[0].Version != 3 {
		t.Fatalf("item summary = %+v", response.Items[0])
	}
	if !response.Items[0].UpdatedAt.Equal(updatedAt) {
		t.Fatalf("updated_at = %v, want %v", response.Items[0].UpdatedAt, updatedAt)
	}
}

func TestHandlerGetItemAuthorized(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 3, 24, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	handler := newHandler(authActions{
		getSession: func(context.Context, string) (*Session, error) {
			return &Session{UserID: "usr_123"}, nil
		},
	}, itemActions{
		getItem: func(_ context.Context, userID, itemID string) (*Item, error) {
			if userID != "usr_123" || itemID != "itm_123" {
				t.Fatalf("GetItem() args = (%q, %q), want (%q, %q)", userID, itemID, "usr_123", "itm_123")
			}

			return &Item{
				ID:         itemID,
				UserID:     userID,
				Type:       domain.ItemTypeCard,
				Ciphertext: "ciphertext-1",
				Nonce:      "nonce-1",
				Version:    3,
				CreatedAt:  createdAt,
				UpdatedAt:  updatedAt,
			}, nil
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/items/itm_123", nil)
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response domain.ItemEnvelope
	response = decodeResponseJSON[domain.ItemEnvelope](t, recorder)

	if response.ID != "itm_123" || response.Type != domain.ItemTypeCard || response.Ciphertext != "ciphertext-1" || response.Nonce != "nonce-1" || response.Version != 3 {
		t.Fatalf("response = %+v", response)
	}
	if !response.CreatedAt.Equal(createdAt) || !response.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("timestamps = (%v, %v), want (%v, %v)", response.CreatedAt, response.UpdatedAt, createdAt, updatedAt)
	}
}

func TestHandlerUpdateItemAuthorized(t *testing.T) {
	t.Parallel()

	updatedAt := time.Date(2026, 3, 24, 12, 15, 0, 0, time.UTC)
	handler := newHandler(authActions{
		getSession: func(context.Context, string) (*Session, error) {
			return &Session{UserID: "usr_123"}, nil
		},
	}, itemActions{
		updateItem: func(_ context.Context, userID, itemID string, req domain.UpdateItemRequest) (*Item, error) {
			if userID != "usr_123" || itemID != "itm_123" {
				t.Fatalf("UpdateItem() args = (%q, %q), want (%q, %q)", userID, itemID, "usr_123", "itm_123")
			}
			if req.Type != domain.ItemTypeText || req.Ciphertext != "ciphertext-2" || req.Nonce != "nonce-2" || req.Version != 3 {
				t.Fatalf("UpdateItem() request = %+v", req)
			}

			return &Item{
				ID:        itemID,
				UserID:    userID,
				Type:      req.Type,
				Version:   4,
				UpdatedAt: updatedAt,
			}, nil
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/items/itm_123", bytes.NewBufferString(`{"type":"text","ciphertext":"ciphertext-2","nonce":"nonce-2","version":3}`))
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response domain.UpdateItemResponse
	response = decodeResponseJSON[domain.UpdateItemResponse](t, recorder)

	if response.ID != "itm_123" || response.Version != 4 {
		t.Fatalf("response = %+v", response)
	}
	if !response.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("updated_at = %v, want %v", response.UpdatedAt, updatedAt)
	}
}

func TestHandlerDeleteItemAuthorized(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		getSession: func(context.Context, string) (*Session, error) {
			return &Session{UserID: "usr_123"}, nil
		},
	}, itemActions{
		deleteItem: func(_ context.Context, userID, itemID string, version int64) error {
			if userID != "usr_123" || itemID != "itm_123" || version != 4 {
				t.Fatalf("DeleteItem() args = (%q, %q, %d), want (%q, %q, %d)", userID, itemID, version, "usr_123", "itm_123", 4)
			}

			return nil
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodDelete, "/api/v1/items/itm_123?version=4", nil)
	request.Header.Set("Authorization", "Bearer opaque-session-token")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}

	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func TestHandlerItemsRejectUnauthorized(t *testing.T) {
	t.Parallel()

	endpoints := []struct {
		name   string
		method string
		url    string
		body   string
	}{
		{name: "create", method: http.MethodPost, url: "/api/v1/items", body: `{"type":"text","ciphertext":"ciphertext-1","nonce":"nonce-1"}`},
		{name: "list", method: http.MethodGet, url: "/api/v1/items"},
		{name: "get", method: http.MethodGet, url: "/api/v1/items/itm_123"},
		{name: "update", method: http.MethodPut, url: "/api/v1/items/itm_123", body: `{"type":"text","ciphertext":"ciphertext-2","nonce":"nonce-2","version":1}`},
		{name: "delete", method: http.MethodDelete, url: "/api/v1/items/itm_123?version=1"},
	}
	authCases := []struct {
		name             string
		header           string
		wantSessionCalls int
	}{
		{name: "missing token"},
		{name: "invalid token", header: "Bearer invalid-token", wantSessionCalls: 1},
	}

	for _, authCase := range authCases {
		authCase := authCase
		t.Run(authCase.name, func(t *testing.T) {
			t.Parallel()

			for _, endpoint := range endpoints {
				endpoint := endpoint
				t.Run(endpoint.name, func(t *testing.T) {
					t.Parallel()

					sessionCalls := 0
					handler := newHandler(authActions{
						getSession: func(_ context.Context, token string) (*Session, error) {
							sessionCalls++
							if token != "invalid-token" {
								t.Fatalf("GetSession() token = %q, want %q", token, "invalid-token")
							}
							return nil, ErrUnauthorized
						},
					}, failingItemActions(t))

					var body io.Reader
					if endpoint.body != "" {
						body = strings.NewReader(endpoint.body)
					}

					request := httptest.NewRequest(endpoint.method, endpoint.url, body)
					if authCase.header != "" {
						request.Header.Set("Authorization", authCase.header)
					}

					recorder := httptest.NewRecorder()
					handler.ServeHTTP(recorder, request)

					assertErrorResponse(t, recorder, http.StatusUnauthorized, domain.ErrorCodeUnauthorized)

					if sessionCalls != authCase.wantSessionCalls {
						t.Fatalf("getSession calls = %d, want %d", sessionCalls, authCase.wantSessionCalls)
					}
				})
			}
		})
	}
}

func TestHandlerItemsCollectionRejectsMethodNotAllowed(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodHead, http.MethodPatch} {
		method := method
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(method, "/api/v1/items", nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest)

			if got := recorder.Header().Get("Allow"); got != domain.ItemsCollectionAllowHeader() {
				t.Fatalf("Allow header = %q, want %q", got, domain.ItemsCollectionAllowHeader())
			}
		})
	}
}

func TestHandlerItemResourceRejectsMethodNotAllowed(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPatch} {
		method := method
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(method, "/api/v1/items/itm_123", nil)

			newHandler(authActions{}, itemActions{}).ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest)

			if got := recorder.Header().Get("Allow"); got != domain.ItemResourceAllowHeader() {
				t.Fatalf("Allow header = %q, want %q", got, domain.ItemResourceAllowHeader())
			}
		})
	}
}

func TestHandlerItemVersionConflict(t *testing.T) {
	t.Parallel()

	conflictCases := []struct {
		name    string
		method  string
		url     string
		body    string
		actions itemActions
	}{
		{
			name:   "update",
			method: http.MethodPut,
			url:    "/api/v1/items/itm_123",
			body:   `{"type":"text","ciphertext":"ciphertext-2","nonce":"nonce-2","version":3}`,
			actions: itemActions{
				updateItem: func(context.Context, string, string, domain.UpdateItemRequest) (*Item, error) {
					return nil, ErrVersionConflict
				},
			},
		},
		{
			name:   "delete",
			method: http.MethodDelete,
			url:    "/api/v1/items/itm_123?version=3",
			actions: itemActions{
				deleteItem: func(context.Context, string, string, int64) error {
					return ErrVersionConflict
				},
			},
		},
	}

	for _, conflictCase := range conflictCases {
		conflictCase := conflictCase
		t.Run(conflictCase.name, func(t *testing.T) {
			t.Parallel()

			handler := newHandler(authActions{
				getSession: func(context.Context, string) (*Session, error) {
					return &Session{UserID: "usr_123"}, nil
				},
			}, conflictCase.actions)

			var body io.Reader
			if conflictCase.body != "" {
				body = strings.NewReader(conflictCase.body)
			}

			request := httptest.NewRequest(conflictCase.method, conflictCase.url, body)
			request.Header.Set("Authorization", "Bearer opaque-session-token")

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			assertErrorResponse(t, recorder, http.StatusConflict, domain.ErrorCodeVersionConflict)
		})
	}
}

func newRequestWithPath(method, requestPath string) *http.Request {
	req := httptest.NewRequest(method, "http://example.com/", nil)
	req.URL = &url.URL{Path: requestPath, RawPath: requestPath}
	req.RequestURI = requestPath
	return req
}

func TestIntegrationNewHandlerAuthFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	store, err := OpenStore(ctx, createIsolatedTestDSN(t))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	defer store.Close()

	httpServer := httptest.NewServer(NewHandler(store))
	defer httpServer.Close()

	assertIntegrationHealthz(t, httpServer.URL)

	registerRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/register", domain.RegisterRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if registerRecorder.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d, want %d", registerRecorder.StatusCode, http.StatusCreated)
	}

	var registerResponse domain.RegisterResponse
	registerResponse = decodeHTTPResponseJSON[domain.RegisterResponse](t, registerRecorder)
	if !strings.HasPrefix(registerResponse.UserID, "usr_") {
		t.Fatalf("register user_id = %q, want prefix usr_", registerResponse.UserID)
	}
	if registerResponse.EncryptionMetadata.Version != domain.EncryptionMetadataVersionV1 || registerResponse.EncryptionMetadata.Salt == "" {
		t.Fatalf("register encryption metadata = %+v", registerResponse.EncryptionMetadata)
	}

	loginRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/login", domain.LoginRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if loginRecorder.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginRecorder.StatusCode, http.StatusOK)
	}

	var loginResponse domain.LoginResponse
	loginResponse = decodeHTTPResponseJSON[domain.LoginResponse](t, loginRecorder)
	if loginResponse.Token == "" {
		t.Fatal("login token is empty")
	}
	if loginResponse.EncryptionMetadata != registerResponse.EncryptionMetadata {
		t.Fatalf("login encryption metadata = %+v, want %+v", loginResponse.EncryptionMetadata, registerResponse.EncryptionMetadata)
	}

	logoutRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/logout", nil, loginResponse.Token)
	if logoutRecorder.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want %d", logoutRecorder.StatusCode, http.StatusNoContent)
	}
}

func TestIntegrationNewHandlerItemFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	store, err := OpenStore(ctx, createIsolatedTestDSN(t))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	defer store.Close()

	httpServer := httptest.NewServer(NewHandler(store))
	defer httpServer.Close()

	registerRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/register", domain.RegisterRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if registerRecorder.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d, want %d", registerRecorder.StatusCode, http.StatusCreated)
	}

	loginRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/login", domain.LoginRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if loginRecorder.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginRecorder.StatusCode, http.StatusOK)
	}

	var loginResponse domain.LoginResponse
	loginResponse = decodeHTTPResponseJSON[domain.LoginResponse](t, loginRecorder)
	if loginResponse.Token == "" {
		t.Fatal("login token is empty")
	}

	createResponse := requestJSON(t, http.MethodPost, httpServer.URL+"/api/v1/items", domain.CreateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-1",
		Nonce:      "nonce-1",
	}, loginResponse.Token)
	if createResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create item status = %d, want %d", createResponse.StatusCode, http.StatusCreated)
	}

	var createdItem domain.CreateItemResponse
	createdItem = decodeHTTPResponseJSON[domain.CreateItemResponse](t, createResponse)
	if createdItem.ID == "" {
		t.Fatal("created item id is empty")
	}
	if createdItem.Version != 1 {
		t.Fatalf("created item version = %d, want %d", createdItem.Version, 1)
	}

	listResponse := requestJSON(t, http.MethodGet, httpServer.URL+"/api/v1/items", nil, loginResponse.Token)
	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list items status = %d, want %d", listResponse.StatusCode, http.StatusOK)
	}

	var listedItems domain.ListItemsResponse
	listedItems = decodeHTTPResponseJSON[domain.ListItemsResponse](t, listResponse)
	if len(listedItems.Items) != 1 {
		t.Fatalf("list items len = %d, want %d", len(listedItems.Items), 1)
	}
	if listedItems.Items[0].ID != createdItem.ID || listedItems.Items[0].Type != domain.ItemTypeText || listedItems.Items[0].Version != 1 {
		t.Fatalf("list items response = %+v", listedItems.Items[0])
	}

	getResponse := requestJSON(t, http.MethodGet, httpServer.URL+"/api/v1/items/"+createdItem.ID, nil, loginResponse.Token)
	if getResponse.StatusCode != http.StatusOK {
		t.Fatalf("get item status = %d, want %d", getResponse.StatusCode, http.StatusOK)
	}

	var envelope domain.ItemEnvelope
	envelope = decodeHTTPResponseJSON[domain.ItemEnvelope](t, getResponse)
	if envelope.ID != createdItem.ID || envelope.Type != domain.ItemTypeText || envelope.Ciphertext != "ciphertext-1" || envelope.Nonce != "nonce-1" || envelope.Version != 1 {
		t.Fatalf("get item response = %+v", envelope)
	}

	updateResponse := requestJSON(t, http.MethodPut, httpServer.URL+"/api/v1/items/"+createdItem.ID, domain.UpdateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-2",
		Nonce:      "nonce-2",
		Version:    createdItem.Version,
	}, loginResponse.Token)
	if updateResponse.StatusCode != http.StatusOK {
		t.Fatalf("update item status = %d, want %d", updateResponse.StatusCode, http.StatusOK)
	}

	var updatedItem domain.UpdateItemResponse
	updatedItem = decodeHTTPResponseJSON[domain.UpdateItemResponse](t, updateResponse)
	if updatedItem.ID != createdItem.ID || updatedItem.Version != createdItem.Version+1 {
		t.Fatalf("update item response = %+v", updatedItem)
	}

	staleDeleteResponse := requestJSON(t, http.MethodDelete, httpServer.URL+"/api/v1/items/"+createdItem.ID+"?version=1", nil, loginResponse.Token)
	assertHTTPErrorResponse(t, staleDeleteResponse, http.StatusConflict, domain.ErrorCodeVersionConflict)

	deleteResponse := requestJSON(t, http.MethodDelete, httpServer.URL+"/api/v1/items/"+createdItem.ID+"?version=2", nil, loginResponse.Token)
	if deleteResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("delete item status = %d, want %d", deleteResponse.StatusCode, http.StatusNoContent)
	}

	getMissingResponse := requestJSON(t, http.MethodGet, httpServer.URL+"/api/v1/items/"+createdItem.ID, nil, loginResponse.Token)
	assertHTTPErrorResponse(t, getMissingResponse, http.StatusNotFound, domain.ErrorCodeNotFound)
}

func TestDecodeJSONRejectsMultipleObjects(t *testing.T) {
	t.Parallel()

	var request domain.LoginRequest
	httpRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"secret"}{"username":"bob","password":"secret"}`))

	err := decodeJSON(httpRequest, &request)
	if err == nil {
		t.Fatal("decodeJSON() error = nil, want error")
	}
}

func assertIntegrationHealthz(t *testing.T, baseURL string) {
	t.Helper()

	response, err := http.Get(baseURL + "/healthz")
	if err != nil {
		t.Fatalf("healthz request error = %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want %d", response.StatusCode, http.StatusOK)
	}

	var payload domain.HealthResponse
	payload = decodeHTTPResponseJSON[domain.HealthResponse](t, response)

	if payload.Status != "ok" {
		t.Fatalf("healthz payload = %q, want ok", payload.Status)
	}
}

func postRequest(t *testing.T, url string, payload any, token string) *http.Response {
	t.Helper()

	return requestJSON(t, http.MethodPost, url, payload, token)
}

func requestJSON(t *testing.T, method, url string, payload any, token string) *http.Response {
	t.Helper()

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}

		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}

	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request error = %v", err)
	}

	return response
}

func assertHTTPErrorResponse(t *testing.T, response *http.Response, wantStatus int, wantCode string) {
	t.Helper()

	if response.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d", response.StatusCode, wantStatus)
	}

	var payload domain.ErrorResponse
	payload = decodeHTTPResponseJSON[domain.ErrorResponse](t, response)

	if payload.Error != wantCode {
		t.Fatalf("error code = %q, want %q", payload.Error, wantCode)
	}

	if payload.Message == "" {
		t.Fatal("error message is empty")
	}
}

func failingItemActions(t *testing.T) itemActions {
	t.Helper()

	return itemActions{
		createItem: func(context.Context, string, domain.CreateItemRequest) (*Item, error) {
			t.Fatal("createItem should not be called")
			return nil, nil
		},
		listItems: func(context.Context, string) ([]domain.ItemSummary, error) {
			t.Fatal("listItems should not be called")
			return nil, nil
		},
		getItem: func(context.Context, string, string) (*Item, error) {
			t.Fatal("getItem should not be called")
			return nil, nil
		},
		updateItem: func(context.Context, string, string, domain.UpdateItemRequest) (*Item, error) {
			t.Fatal("updateItem should not be called")
			return nil, nil
		},
		deleteItem: func(context.Context, string, string, int64) error {
			t.Fatal("deleteItem should not be called")
			return nil
		},
	}
}

func mustDecodeJSON[T any](t *testing.T, r io.Reader) T {
	t.Helper()

	var decoded T
	if err := json.NewDecoder(r).Decode(&decoded); err != nil {
		t.Fatalf("json.Decode() error = %v", err)
	}

	return decoded
}

func decodeHTTPResponseJSON[T any](t *testing.T, response *http.Response) T {
	t.Helper()

	if got := response.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	defer response.Body.Close()
	return mustDecodeJSON[T](t, response.Body)
}

func decodeResponseJSON[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	var decoded T
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	return decoded
}

func assertErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d", recorder.Code, wantStatus)
	}

	var response domain.ErrorResponse
	response = decodeResponseJSON[domain.ErrorResponse](t, recorder)

	if response.Error != wantCode {
		t.Fatalf("error code = %q, want %q", response.Error, wantCode)
	}

	if response.Message == "" {
		t.Fatal("error message is empty")
	}
}
