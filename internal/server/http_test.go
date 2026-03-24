package server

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

	newHandler(authActions{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response domain.HealthResponse
	decodeResponseJSON(t, recorder, &response)

	if response.Status != "ok" {
		t.Fatalf("status payload = %q, want ok", response.Status)
	}
}

func TestHandlerHealthzRejectsMethodNotAllowed(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/healthz", nil)

	newHandler(authActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest)

	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("Allow header = %q, want %q", got, http.MethodGet)
	}
}

func TestHandlerReturnsJSONNotFound(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)

	newHandler(authActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusNotFound, domain.ErrorCodeNotFound)
}

func TestHandlerRegister(t *testing.T) {
	t.Parallel()

	var gotUsername string
	var gotPassword string
	handler := newHandler(authActions{
		createUser: func(_ context.Context, username, password string) (*User, error) {
			gotUsername = username
			gotPassword = password
			return &User{ID: "usr_123"}, nil
		},
	})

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
	decodeResponseJSON(t, recorder, &response)

	if response.UserID != "usr_123" {
		t.Fatalf("user_id = %q, want %q", response.UserID, "usr_123")
	}
}

func TestHandlerRegisterRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"","password":"secret"}`))

	newHandler(authActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerRegisterRejectsUsernameTaken(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		createUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrUsernameTaken
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"secret"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusConflict, domain.ErrorCodeUsernameTaken)
}

func TestHandlerLogin(t *testing.T) {
	t.Parallel()

	expiresAt := time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
	handler := newHandler(authActions{
		authenticateUser: func(_ context.Context, username, password string) (*User, error) {
			if username != "alice" || password != "correct horse battery staple" {
				t.Fatalf("AuthenticateUser() args = (%q, %q)", username, password)
			}

			return &User{ID: "usr_123"}, nil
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
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"correct horse battery staple"}`))

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response domain.LoginResponse
	decodeResponseJSON(t, recorder, &response)

	if response.Token != "opaque-session-token" {
		t.Fatalf("token = %q, want %q", response.Token, "opaque-session-token")
	}

	if !response.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("expires_at = %v, want %v", response.ExpiresAt, expiresAt)
	}
}

func TestHandlerLoginRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"secret","extra":true}`))

	newHandler(authActions{}).ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusBadRequest, domain.ErrorCodeInvalidRequest)
}

func TestHandlerLoginRejectsInvalidCredentials(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		authenticateUser: func(context.Context, string, string) (*User, error) {
			return nil, ErrInvalidCredentials
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"wrong password"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusUnauthorized, domain.ErrorCodeInvalidCredentials)
}

func TestHandlerLoginHandlesSessionCreationFailure(t *testing.T) {
	t.Parallel()

	handler := newHandler(authActions{
		authenticateUser: func(context.Context, string, string) (*User, error) {
			return &User{ID: "usr_123"}, nil
		},
		createSession: func(context.Context, string) (*Session, error) {
			return nil, errors.New("boom")
		},
	})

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
	})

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
	})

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

	newHandler(authActions{}).ServeHTTP(recorder, request)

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
	})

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
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alice","password":"secret"}`))

	handler.ServeHTTP(recorder, request)

	assertErrorResponse(t, recorder, http.StatusInternalServerError, domain.ErrorCodeInternalError)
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
	decodeHTTPResponseJSON(t, registerRecorder, &registerResponse)
	if !strings.HasPrefix(registerResponse.UserID, "usr_") {
		t.Fatalf("register user_id = %q, want prefix usr_", registerResponse.UserID)
	}

	loginRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/login", domain.LoginRequest{
		Username: "alice",
		Password: "correct horse battery staple",
	}, "")
	if loginRecorder.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginRecorder.StatusCode, http.StatusOK)
	}

	var loginResponse domain.LoginResponse
	decodeHTTPResponseJSON(t, loginRecorder, &loginResponse)
	if loginResponse.Token == "" {
		t.Fatal("login token is empty")
	}

	logoutRecorder := postRequest(t, httpServer.URL+"/api/v1/auth/logout", nil, loginResponse.Token)
	if logoutRecorder.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want %d", logoutRecorder.StatusCode, http.StatusNoContent)
	}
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
	decodeHTTPResponseJSON(t, response, &payload)

	if payload.Status != "ok" {
		t.Fatalf("healthz payload = %q, want ok", payload.Status)
	}
}

func postRequest(t *testing.T, url string, payload any, token string) *http.Response {
	t.Helper()

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}

		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequest(http.MethodPost, url, body)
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

func decodeHTTPResponseJSON(t *testing.T, response *http.Response, dst any) {
	t.Helper()

	if got := response.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(dst); err != nil {
		t.Fatalf("json.Decode() error = %v", err)
	}
}

func decodeResponseJSON(t *testing.T, recorder *httptest.ResponseRecorder, dst any) {
	t.Helper()

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	if err := json.Unmarshal(recorder.Body.Bytes(), dst); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
}

func assertErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d", recorder.Code, wantStatus)
	}

	var response domain.ErrorResponse
	decodeResponseJSON(t, recorder, &response)

	if response.Error != wantCode {
		t.Fatalf("error code = %q, want %q", response.Error, wantCode)
	}

	if response.Message == "" {
		t.Fatal("error message is empty")
	}
}
