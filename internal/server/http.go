package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	appcrypto "github.com/avitamin/gopherspass/internal/crypto"
	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	authThrottleLimit           = 5
	authThrottleWindow          = time.Minute
	registrationPasswordMinimum = 8
)

type authActions struct {
	createUser       func(context.Context, string, string) (*User, error)
	authenticateUser func(context.Context, string, string) (*User, error)
	createSession    func(context.Context, string) (*Session, error)
	getSession       func(context.Context, string) (*Session, error)
	deleteSession    func(context.Context, string) error
}

type itemActions struct {
	createItem func(context.Context, string, domain.CreateItemRequest) (*Item, error)
	listItems  func(context.Context, string) ([]domain.ItemSummary, error)
	getItem    func(context.Context, string, string) (*Item, error)
	updateItem func(context.Context, string, string, domain.UpdateItemRequest) (*Item, error)
	deleteItem func(context.Context, string, string, int64) error
}

type httpHandler struct {
	auth        authActions
	items       itemActions
	authLimiter *authLimiter
	mux         *http.ServeMux
}

func NewHandler(store *Store) http.Handler {
	if store == nil {
		return newHandler(authActions{}, itemActions{})
	}

	return newHandler(authActions{
		createUser:       store.CreateUser,
		authenticateUser: store.AuthenticateUser,
		createSession:    store.CreateSession,
		getSession:       store.GetSession,
		deleteSession:    store.DeleteSession,
	}, itemActions{
		createItem: store.CreateItem,
		listItems:  store.ListItems,
		getItem:    store.GetItem,
		updateItem: store.UpdateItem,
		deleteItem: store.DeleteItem,
	})
}

func newHandler(auth authActions, items itemActions) http.Handler {
	h := &httpHandler{
		auth:        auth,
		items:       items,
		authLimiter: newAuthLimiter(),
	}

	h.mux = h.newServeMux()

	return h
}

func (h *httpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.mux == nil {
		http.NotFound(w, r)
		return
	}
	if !isCanonicalRequestPath(r.URL.Path) {
		h.writeError(w, http.StatusNotFound, domain.ErrorCodeNotFound, "resource not found")
		return
	}

	h.mux.ServeHTTP(w, r)
}

func (h *httpHandler) handleHealthz(w http.ResponseWriter) {
	h.writeJSON(w, domain.HealthzEndpoint.SuccessStatus, domain.HealthResponse{Status: "ok"})
}

func (h *httpHandler) newServeMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc(domain.HealthzEndpoint.Path, h.serveHealthz)
	mux.HandleFunc(domain.RegisterEndpoint.Path, h.serveRegister)
	mux.HandleFunc(domain.LoginEndpoint.Path, h.serveLogin)
	mux.HandleFunc(domain.LogoutEndpoint.Path, h.serveLogout)
	mux.HandleFunc(domain.ListItemsEndpoint.Path, h.serveItemsCollection)
	mux.HandleFunc(domain.GetItemEndpoint.Path, h.serveItemResource)
	mux.HandleFunc("/", h.serveNotFound)

	return mux
}

func (h *httpHandler) serveHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != domain.HealthzEndpoint.Method {
		h.writeMethodNotAllowed(w, domain.HealthzEndpoint.Method)
		return
	}

	h.handleHealthz(w)
}

func (h *httpHandler) serveRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != domain.RegisterEndpoint.Method {
		h.writeMethodNotAllowed(w, domain.RegisterEndpoint.Method)
		return
	}

	h.handleRegister(w, r)
}

func (h *httpHandler) serveLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != domain.LoginEndpoint.Method {
		h.writeMethodNotAllowed(w, domain.LoginEndpoint.Method)
		return
	}

	h.handleLogin(w, r)
}

func (h *httpHandler) serveLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != domain.LogoutEndpoint.Method {
		h.writeMethodNotAllowed(w, domain.LogoutEndpoint.Method)
		return
	}

	h.requireAuth(h.handleLogout).ServeHTTP(w, r)
}

func (h *httpHandler) serveNotFound(w http.ResponseWriter, _ *http.Request) {
	h.writeError(w, http.StatusNotFound, domain.ErrorCodeNotFound, "resource not found")
}

func (h *httpHandler) handleRegister(w http.ResponseWriter, r *http.Request) {
	username, password, ok := h.prepareAuthRequest(w, r, domain.RegisterEndpoint.Path, func(r *http.Request) (string, string, error) {
		var req domain.RegisterRequest
		if err := decodeJSON(r, &req); err != nil {
			return "", "", err
		}

		return req.Username, req.Password, nil
	})
	if !ok {
		return
	}

	if err := validateRegistrationPassword(password); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	user, err := h.auth.createUserOrErr(r.Context(), username, password)
	if err != nil {
		switch {
		case errors.Is(err, ErrUsernameTaken):
			h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, "invalid registration request")
		case errors.Is(err, ErrEmptyUsername), errors.Is(err, appcrypto.ErrEmptyPassword):
			h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, "username and password are required")
		default:
			h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		}
		return
	}

	encryptionMetadata, err := ensureSupportedEncryptionMetadata(user.EncryptionMetadata)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	h.writeJSON(w, domain.RegisterEndpoint.SuccessStatus, domain.RegisterResponse{
		UserID:             user.ID,
		EncryptionMetadata: encryptionMetadata,
	})
}

func (h *httpHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	username, password, ok := h.prepareAuthRequest(w, r, domain.LoginEndpoint.Path, func(r *http.Request) (string, string, error) {
		var req domain.LoginRequest
		if err := decodeJSON(r, &req); err != nil {
			return "", "", err
		}

		return req.Username, req.Password, nil
	})
	if !ok {
		return
	}

	user, err := h.auth.authenticateUserOrErr(r.Context(), username, password)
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

	encryptionMetadata, err := ensureSupportedEncryptionMetadata(user.EncryptionMetadata)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	session, err := h.auth.createSessionOrErr(r.Context(), user.ID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	h.writeJSON(w, domain.LoginEndpoint.SuccessStatus, domain.LoginResponse{
		Token:              session.Token,
		ExpiresAt:          session.ExpiresAt,
		EncryptionMetadata: encryptionMetadata,
	})
}

func (h *httpHandler) handleLogout(w http.ResponseWriter, r *http.Request, _ *Session, token string) {
	if err := h.auth.deleteSessionOrErr(r.Context(), token); err != nil {
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
		return
	}

	w.WriteHeader(domain.LogoutEndpoint.SuccessStatus)
}

func (h *httpHandler) serveItemsCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case domain.CreateItemEndpoint.Method:
		h.requireAuth(h.handleCreateItem).ServeHTTP(w, r)
	case domain.ListItemsEndpoint.Method:
		h.requireAuth(h.handleListItems).ServeHTTP(w, r)
	default:
		h.writeMethodNotAllowed(w, domain.ItemsCollectionAllowHeader())
	}
}

func (h *httpHandler) serveItemResource(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemID")
	if itemID == "" || strings.Contains(itemID, "/") {
		h.writeError(w, http.StatusNotFound, domain.ErrorCodeNotFound, "resource not found")
		return
	}

	switch r.Method {
	case domain.GetItemEndpoint.Method:
		h.requireAuth(func(w http.ResponseWriter, r *http.Request, session *Session, _ string) {
			h.handleGetItem(w, r, session, itemID)
		}).ServeHTTP(w, r)
	case domain.UpdateItemEndpoint.Method:
		h.requireAuth(func(w http.ResponseWriter, r *http.Request, session *Session, _ string) {
			h.handleUpdateItem(w, r, session, itemID)
		}).ServeHTTP(w, r)
	case domain.DeleteItemEndpoint.Method:
		h.requireAuth(func(w http.ResponseWriter, r *http.Request, session *Session, _ string) {
			h.handleDeleteItem(w, r, session, itemID)
		}).ServeHTTP(w, r)
	default:
		h.writeMethodNotAllowed(w, domain.ItemResourceAllowHeader())
	}
}

func (h *httpHandler) handleCreateItem(w http.ResponseWriter, r *http.Request, session *Session, _ string) {
	var req domain.CreateItemRequest
	if err := decodeJSON(r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	item, err := h.items.createItemOrErr(r.Context(), session.UserID, req)
	if err != nil {
		h.writeItemError(w, err)
		return
	}

	h.writeJSON(w, domain.CreateItemEndpoint.SuccessStatus, domain.CreateItemResponse{
		ID:        item.ID,
		Version:   item.Version,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	})
}

func (h *httpHandler) handleListItems(w http.ResponseWriter, r *http.Request, session *Session, _ string) {
	items, err := h.items.listItemsOrErr(r.Context(), session.UserID)
	if err != nil {
		h.writeItemError(w, err)
		return
	}

	h.writeJSON(w, domain.ListItemsEndpoint.SuccessStatus, domain.ListItemsResponse{Items: items})
}

func (h *httpHandler) handleGetItem(w http.ResponseWriter, r *http.Request, session *Session, itemID string) {
	item, err := h.items.getItemOrErr(r.Context(), session.UserID, itemID)
	if err != nil {
		h.writeItemError(w, err)
		return
	}

	h.writeJSON(w, domain.GetItemEndpoint.SuccessStatus, domain.ItemEnvelope{
		ID:         item.ID,
		Type:       item.Type,
		Ciphertext: item.Ciphertext,
		Nonce:      item.Nonce,
		Version:    item.Version,
		CreatedAt:  item.CreatedAt,
		UpdatedAt:  item.UpdatedAt,
	})
}

func (h *httpHandler) handleUpdateItem(w http.ResponseWriter, r *http.Request, session *Session, itemID string) {
	var req domain.UpdateItemRequest
	if err := decodeJSON(r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	item, err := h.items.updateItemOrErr(r.Context(), session.UserID, itemID, req)
	if err != nil {
		h.writeItemError(w, err)
		return
	}

	h.writeJSON(w, domain.UpdateItemEndpoint.SuccessStatus, domain.UpdateItemResponse{
		ID:        item.ID,
		Version:   item.Version,
		UpdatedAt: item.UpdatedAt,
	})
}

func (h *httpHandler) handleDeleteItem(w http.ResponseWriter, r *http.Request, session *Session, itemID string) {
	version, err := deleteItemVersion(r)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return
	}

	if err := h.items.deleteItemOrErr(r.Context(), session.UserID, itemID, version); err != nil {
		h.writeItemError(w, err)
		return
	}

	w.WriteHeader(domain.DeleteItemEndpoint.SuccessStatus)
}

func ensureSupportedEncryptionMetadata(metadata domain.EncryptionMetadata) (domain.EncryptionMetadata, error) {
	if metadata.Version != domain.EncryptionMetadataVersionV1 {
		return domain.EncryptionMetadata{}, errors.New("unsupported encryption metadata version")
	}
	if strings.TrimSpace(metadata.Salt) == "" {
		return domain.EncryptionMetadata{}, errors.New("encryption metadata salt is required")
	}

	return metadata, nil
}

func (h *httpHandler) rejectAuthThrottle(w http.ResponseWriter, r *http.Request, endpoint string) bool {
	if h.authLimiter == nil {
		return false
	}

	if !h.authLimiter.allow(authThrottleKey(endpoint, r.RemoteAddr), time.Now().UTC()) {
		h.writeError(w, http.StatusTooManyRequests, domain.ErrorCodeInvalidRequest, "too many requests")
		return true
	}

	return false
}

func authThrottleKey(endpoint, remoteAddr string) string {
	// MVP: throttle by net/http RemoteAddr. Reverse proxy deployments need an
	// explicit trusted-client-IP strategy instead of blindly trusting headers.
	remoteAddr = strings.TrimSpace(remoteAddr)
	if remoteAddr == "" {
		return endpoint + ":unknown"
	}

	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}

	return endpoint + ":" + host
}

type authLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*authLimiterBucket
	// MVP: we only reclaim expired buckets; active unique keys within the current
	// window are still allowed to grow until they age out.
	lastCleanup time.Time
}

type authLimiterBucket struct {
	count   int
	resetAt time.Time
}

func newAuthLimiter() *authLimiter {
	return &authLimiter{
		buckets: make(map[string]*authLimiterBucket),
	}
}

func (l *authLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.lastCleanup.IsZero() || !now.Before(l.lastCleanup.Add(authThrottleWindow)) {
		l.cleanupExpiredLocked(now)
		l.lastCleanup = now
	}

	bucket := l.buckets[key]
	if bucket == nil || !now.Before(bucket.resetAt) {
		l.buckets[key] = &authLimiterBucket{
			count:   1,
			resetAt: now.Add(authThrottleWindow),
		}
		return true
	}

	if bucket.count >= authThrottleLimit {
		return false
	}

	bucket.count++
	return true
}

func (l *authLimiter) cleanupExpiredLocked(now time.Time) {
	for key, bucket := range l.buckets {
		if bucket == nil || !now.Before(bucket.resetAt) {
			delete(l.buckets, key)
		}
	}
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

func (a itemActions) createItemOrErr(ctx context.Context, userID string, req domain.CreateItemRequest) (*Item, error) {
	if a.createItem == nil {
		return nil, errors.New("create item action is not configured")
	}

	return a.createItem(ctx, userID, req)
}

func (a itemActions) listItemsOrErr(ctx context.Context, userID string) ([]domain.ItemSummary, error) {
	if a.listItems == nil {
		return nil, errors.New("list items action is not configured")
	}

	return a.listItems(ctx, userID)
}

func (a itemActions) getItemOrErr(ctx context.Context, userID, itemID string) (*Item, error) {
	if a.getItem == nil {
		return nil, errors.New("get item action is not configured")
	}

	return a.getItem(ctx, userID, itemID)
}

func (a itemActions) updateItemOrErr(ctx context.Context, userID, itemID string, req domain.UpdateItemRequest) (*Item, error) {
	if a.updateItem == nil {
		return nil, errors.New("update item action is not configured")
	}

	return a.updateItem(ctx, userID, itemID, req)
}

func (a itemActions) deleteItemOrErr(ctx context.Context, userID, itemID string, version int64) error {
	if a.deleteItem == nil {
		return errors.New("delete item action is not configured")
	}

	return a.deleteItem(ctx, userID, itemID, version)
}

type authorizedHandler func(http.ResponseWriter, *http.Request, *Session, string)

func (h *httpHandler) requireAuth(next authorizedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := bearerToken(r.Header.Get("Authorization"))
		if err != nil {
			h.writeError(w, http.StatusUnauthorized, domain.ErrorCodeUnauthorized, "authorization required")
			return
		}

		session, err := h.auth.getSessionOrErr(r.Context(), token)
		if err != nil {
			if errors.Is(err, ErrUnauthorized) {
				h.writeError(w, http.StatusUnauthorized, domain.ErrorCodeUnauthorized, "authorization required")
				return
			}

			h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
			return
		}

		next(w, r, session, token)
	}
}

func (h *httpHandler) writeItemError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidItem):
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, "invalid item request")
	case errors.Is(err, ErrItemNotFound):
		h.writeError(w, http.StatusNotFound, domain.ErrorCodeNotFound, "item not found")
	case errors.Is(err, ErrVersionConflict):
		h.writeError(w, http.StatusConflict, domain.ErrorCodeVersionConflict, "item version conflict")
	default:
		h.writeError(w, http.StatusInternalServerError, domain.ErrorCodeInternalError, "internal server error")
	}
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}

	if err := domain.DecodeStrictJSONLimit(r.Body, 1<<20, dst); err != nil {
		if errors.Is(err, domain.ErrExtraJSONValues) {
			return errors.New("request body must contain a single JSON object")
		}

		return errors.New("request body must be valid JSON")
	}

	return nil
}

func (h *httpHandler) prepareAuthRequest(
	w http.ResponseWriter,
	r *http.Request,
	throttlePath string,
	decodeCredentials func(*http.Request) (string, string, error),
) (string, string, bool) {
	username, password, err := decodeCredentials(r)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return "", "", false
	}

	if h.rejectAuthThrottle(w, r, throttlePath) {
		return "", "", false
	}

	if err := validateAuthRequest(username, password); err != nil {
		h.writeError(w, http.StatusBadRequest, domain.ErrorCodeInvalidRequest, err.Error())
		return "", "", false
	}

	return username, password, true
}

func validateAuthRequest(username, password string) error {
	if strings.TrimSpace(username) == "" || password == "" {
		return errors.New("username and password are required")
	}

	return nil
}

func validateRegistrationPassword(password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("password must not be blank")
	}
	if len(password) < registrationPasswordMinimum {
		return errors.New("password must be at least 8 characters")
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

func deleteItemVersion(r *http.Request) (int64, error) {
	value := strings.TrimSpace(r.URL.Query().Get("version"))
	if value == "" {
		return 0, errors.New("version query parameter is required")
	}

	version, err := strconv.ParseInt(value, 10, 64)
	if err != nil || version < 1 {
		return 0, errors.New("version query parameter must be a positive integer")
	}

	return version, nil
}

func isCanonicalRequestPath(requestPath string) bool {
	if requestPath == "" || requestPath[0] != '/' {
		return false
	}

	return path.Clean(requestPath) == requestPath
}
