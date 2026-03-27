package domain

import (
	"net/http"
	"net/url"
	"strings"
)

type APIEndpoint struct {
	Method        string
	Path          string
	SuccessStatus int
}

var (
	HealthzEndpoint = APIEndpoint{
		Method:        http.MethodGet,
		Path:          "/healthz",
		SuccessStatus: http.StatusOK,
	}
	RegisterEndpoint = APIEndpoint{
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/register",
		SuccessStatus: http.StatusCreated,
	}
	LoginEndpoint = APIEndpoint{
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/login",
		SuccessStatus: http.StatusOK,
	}
	LogoutEndpoint = APIEndpoint{
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/logout",
		SuccessStatus: http.StatusNoContent,
	}
	CreateItemEndpoint = APIEndpoint{
		Method:        http.MethodPost,
		Path:          "/api/v1/items",
		SuccessStatus: http.StatusCreated,
	}
	ListItemsEndpoint = APIEndpoint{
		Method:        http.MethodGet,
		Path:          "/api/v1/items",
		SuccessStatus: http.StatusOK,
	}
	GetItemEndpoint = APIEndpoint{
		Method:        http.MethodGet,
		Path:          "/api/v1/items/{itemID}",
		SuccessStatus: http.StatusOK,
	}
	UpdateItemEndpoint = APIEndpoint{
		Method:        http.MethodPut,
		Path:          "/api/v1/items/{itemID}",
		SuccessStatus: http.StatusOK,
	}
	DeleteItemEndpoint = APIEndpoint{
		Method:        http.MethodDelete,
		Path:          "/api/v1/items/{itemID}",
		SuccessStatus: http.StatusNoContent,
	}
)

func ItemResourcePath(itemID string) string {
	return itemResourcePrefix() + url.PathEscape(strings.TrimSpace(itemID))
}

func IsItemResourcePath(requestPath string) bool {
	return strings.HasPrefix(requestPath, itemResourcePrefix())
}

func ItemIDFromPath(requestPath string) (string, bool) {
	if !IsItemResourcePath(requestPath) {
		return "", false
	}

	itemID := strings.TrimPrefix(requestPath, itemResourcePrefix())
	if itemID == "" || strings.Contains(itemID, "/") {
		return "", false
	}

	return itemID, true
}

func ItemsCollectionAllowHeader() string {
	return strings.Join([]string{ListItemsEndpoint.Method, CreateItemEndpoint.Method}, ", ")
}

func ItemResourceAllowHeader() string {
	return strings.Join([]string{GetItemEndpoint.Method, UpdateItemEndpoint.Method, DeleteItemEndpoint.Method}, ", ")
}

func itemResourcePrefix() string {
	return ListItemsEndpoint.Path + "/"
}
