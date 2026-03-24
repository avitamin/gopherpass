package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	appcrypto "github.com/avitamin/gopherspass/internal/crypto"
	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	pathHealthz      = "/healthz"
	pathAuthRegister = "/api/v1/auth/register"
	pathAuthLogin    = "/api/v1/auth/login"
	pathAuthLogout   = "/api/v1/auth/logout"
)

type authActions struct {
	createUser       func(context.Context, string, string) (*User, error)
	authenticateUser func(context.Context, string, string) (*User, error)
	createSession    func(context.Context, string) (*Session, error)
	getSession       func(context.Context, string) (*Session, error)
	deleteSession    func(context.Context, string) error
}

type httpHandler struct {
	auth authActions
}

func NewHandler(store *Store) http.Handler {
	if store == nil {
		return newHandler(authActions{})
	}

	return newHandler(authActions{
		createUser:       store.CreateUser,
		authenticateUser: store.AuthenticateUser,
		createSession:    store.CreateSession,
		getSession:       store.GetSession,
		deleteSession:    store.DeleteSession,
	})
}

func newHandler(actions authActions) http.Handler {
	return &httpHandler{auth: actions}
}

func (h *httpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case pathHealthz:
		if r.Method != http.MethodGet {
			h.writeMethodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleHealthz(w)
	case pathAuthRegister:
		if r.Method != http.MethodPost {
			h.writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleRegister(w, r)
	case pathAuthLogin:
		if r.Method != http.MethodPost {
			h.writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleLogin(w, r)
	case pathAuthLogout:
		if r.Method != http.MethodPost {
			h.writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleLogout(w, r)
	default:
		h.writeError(w, http.StatusNotFound, domain.ErrorCodeNotFound, "resource not found")
	}
}

func (h *httpHandler) handleHealthz(w http.ResponseWriter) {
	h.writeJSON(w, http.StatusOK, domain.HealthResponse{Status: "ok"})
}

func (h *httpHandler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req domain.RegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	if err := validateAuthRequest(req.Username, req.Password); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	user, err := h.auth.createUserOrErr(r.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrUsernameTaken):
			h.writeError(w, http.StatusConflict, domain.ErrorCodeUsernameTaken, "username is already taken")
		case errors.Is(err, ErrEmptyUsername), errors.Is(err, appcrypto.ErrEmptyPassword):
			h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, "username and password are required")
		default:
			h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		}
		return
	}

	h.writeJSON(w, http.StatusCreated, domain.RegisterResponse{UserID: user.ID})
}

func (h *httpHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req domain.LoginRequest
	if err := decodeJSON(r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	if err := validateAuthRequest(req.Username, req.Password); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	user, err := h.auth.authenticateUserOrErr(r.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			h.writeError(w, http.StatusUnauthorized, domain.ErrorCodeInvalidCredentials, "invalid username or password")
		case errors.Is(err, ErrEmptyUsername), errors.Is(err, appcrypto.ErrEmptyPassword):
			h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, "username and password are required")
		default:
			h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		}
		return
	}

	session, err := h.auth.createSessionOrErr(r.Context(), user.ID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	h.writeJSON(w, http.StatusOK, domain.LoginResponse{
		Token:     session.Token,
		ExpiresAt: session.ExpiresAt,
	})
}

func (h *httpHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	token, err := bearerToken(r.Header.Get("Authorization"))
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, domain.ErrorCodeUnauthorized, "authorization required")
		return
	}

	if _, err := h.auth.getSessionOrErr(r.Context(), token); err != nil {
		if errors.Is(err, ErrUnauthorized) {
			h.writeError(w, http.StatusUnauthorized, domain.ErrorCodeUnauthorized, "authorization required")
			return
		}

		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	if err := h.auth.deleteSessionOrErr(r.Context(), token); err != nil {
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *httpHandler) writeMethodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	h.writeError(w, http.StatusMethodNotAllowed, domain.ErrorCodeInvalidRequest, "method not allowed")
}

func (h *httpHandler) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *httpHandler) writeError(w http.ResponseWriter, status int, code, message string) {
	h.writeJSON(w, status, domain.ErrorResponse{
		Error:   code,
		Message: message,
	})
}

func (a authActions) createUserOrErr(ctx context.Context, username, password string) (*User, error) {
	if a.createUser == nil {
		return nil, errors.New("create user action is not configured")
	}

	return a.createUser(ctx, username, password)
}

func (a authActions) authenticateUserOrErr(ctx context.Context, username, password string) (*User, error) {
	if a.authenticateUser == nil {
		return nil, errors.New("authenticate user action is not configured")
	}

	return a.authenticateUser(ctx, username, password)
}

func (a authActions) createSessionOrErr(ctx context.Context, userID string) (*Session, error) {
	if a.createSession == nil {
		return nil, errors.New("create session action is not configured")
	}

	return a.createSession(ctx, userID)
}

func (a authActions) getSessionOrErr(ctx context.Context, token string) (*Session, error) {
	if a.getSession == nil {
		return nil, errors.New("get session action is not configured")
	}

	return a.getSession(ctx, token)
}

func (a authActions) deleteSessionOrErr(ctx context.Context, token string) error {
	if a.deleteSession == nil {
		return errors.New("delete session action is not configured")
	}

	return a.deleteSession(ctx, token)
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}

	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return errors.New("request body must be valid JSON")
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}

	return nil
}

func validateAuthRequest(username, password string) error {
	if strings.TrimSpace(username) == "" || password == "" {
		return errors.New("username and password are required")
	}

	return nil
}

func bearerToken(header string) (string, error) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", ErrUnauthorized
	}

	return parts[1], nil
}
