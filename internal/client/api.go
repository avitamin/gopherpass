package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

const defaultTimeout = 30 * time.Second

const insecureTLSWarningMessage = "warning: insecure TLS mode enabled; certificate verification is disabled"

type Config struct {
	BaseURL          string
	Timeout          time.Duration
	InsecureTLS      bool
	AllowInsecureTLS bool
	WarningWriter    io.Writer
	Token            string
	HTTPClient       *http.Client
}

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	token      string
}

type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Code == "" && e.Message == "" {
		return fmt.Sprintf("api request failed with status %d", e.StatusCode)
	}
	if e.Code == "" {
		return e.Message
	}
	if e.Message == "" {
		return e.Code
	}

	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func New(cfg Config) (*Client, error) {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		return nil, errors.New("base URL is required")
	}

	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base URL: %w", err)
	}
	if parsedURL.Scheme == "" || parsedURL.Host == "" {
		return nil, errors.New("base URL must include scheme and host")
	}
	if !strings.EqualFold(parsedURL.Scheme, "https") {
		return nil, errors.New("base URL must use https")
	}
	if cfg.InsecureTLS {
		if !cfg.AllowInsecureTLS {
			return nil, errors.New("insecure TLS mode requires explicit opt-in")
		}
		if cfg.WarningWriter != nil {
			fmt.Fprintln(cfg.WarningWriter, insecureTLSWarningMessage)
		}
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = defaultTimeout
		}

		httpClient = &http.Client{
			Timeout:   timeout,
			Transport: transportForConfig(cfg.InsecureTLS),
		}
	}

	return &Client{
		baseURL:    parsedURL,
		httpClient: httpClient,
		token:      strings.TrimSpace(cfg.Token),
	}, nil
}

func (c *Client) SetToken(token string) {
	if c == nil {
		return
	}

	c.token = strings.TrimSpace(token)
}

func (c *Client) Register(ctx context.Context, req domain.RegisterRequest) (*domain.RegisterResponse, error) {
	var response domain.RegisterResponse
	if err := c.doJSON(ctx, domain.RegisterEndpoint.Method, domain.RegisterEndpoint.Path, nil, req, domain.RegisterEndpoint.SuccessStatus, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (c *Client) Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error) {
	var response domain.LoginResponse
	if err := c.doJSON(ctx, domain.LoginEndpoint.Method, domain.LoginEndpoint.Path, nil, req, domain.LoginEndpoint.SuccessStatus, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (c *Client) Logout(ctx context.Context) error {
	return c.doJSON(ctx, domain.LogoutEndpoint.Method, domain.LogoutEndpoint.Path, nil, nil, domain.LogoutEndpoint.SuccessStatus, nil)
}

func (c *Client) CreateItem(ctx context.Context, req domain.CreateItemRequest) (*domain.CreateItemResponse, error) {
	var response domain.CreateItemResponse
	if err := c.doJSON(ctx, domain.CreateItemEndpoint.Method, domain.CreateItemEndpoint.Path, nil, req, domain.CreateItemEndpoint.SuccessStatus, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (c *Client) ListItems(ctx context.Context) (*domain.ListItemsResponse, error) {
	var response domain.ListItemsResponse
	if err := c.doJSON(ctx, domain.ListItemsEndpoint.Method, domain.ListItemsEndpoint.Path, nil, nil, domain.ListItemsEndpoint.SuccessStatus, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (c *Client) GetItem(ctx context.Context, itemID string) (*domain.ItemEnvelope, error) {
	var response domain.ItemEnvelope
	if err := c.doJSON(ctx, domain.GetItemEndpoint.Method, domain.ItemResourcePath(itemID), nil, nil, domain.GetItemEndpoint.SuccessStatus, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (c *Client) UpdateItem(ctx context.Context, itemID string, req domain.UpdateItemRequest) (*domain.UpdateItemResponse, error) {
	var response domain.UpdateItemResponse
	if err := c.doJSON(ctx, domain.UpdateItemEndpoint.Method, domain.ItemResourcePath(itemID), nil, req, domain.UpdateItemEndpoint.SuccessStatus, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (c *Client) DeleteItem(ctx context.Context, itemID string, version int64) error {
	query := url.Values{}
	query.Set("version", strconv.FormatInt(version, 10))

	return c.doJSON(ctx, domain.DeleteItemEndpoint.Method, domain.ItemResourcePath(itemID), query, nil, domain.DeleteItemEndpoint.SuccessStatus, nil)
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, query url.Values, requestBody any, expectedStatus int, responseBody any) error {
	if c == nil {
		return errors.New("nil client")
	}

	requestURL, err := c.resolveURL(endpoint, query)
	if err != nil {
		return err
	}

	var body io.Reader
	if requestBody != nil {
		payload, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		body = bytes.NewReader(payload)
	}

	request, err := http.NewRequestWithContext(ctx, method, requestURL, body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}

	if requestBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("perform request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != expectedStatus {
		return decodeAPIError(response)
	}

	if responseBody == nil {
		_, _ = io.Copy(io.Discard, response.Body)
		return nil
	}

	if err := decodeJSONResponse(response.Body, responseBody); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	return nil
}

func (c *Client) resolveURL(endpoint string, query url.Values) (string, error) {
	relative, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("parse endpoint: %w", err)
	}

	resolved := *c.baseURL
	if relative.Path != "" {
		resolved.Path = joinURLPath(c.baseURL.Path, relative.Path)
	}
	resolved.RawQuery = query.Encode()

	return resolved.String(), nil
}

func decodeAPIError(response *http.Response) error {
	if response == nil {
		return errors.New("nil response")
	}

	apiErr := &APIError{StatusCode: response.StatusCode}
	var errorResponse domain.ErrorResponse
	if err := decodeJSONResponse(response.Body, &errorResponse); err != nil {
		apiErr.Message = response.Status
		return apiErr
	}
	apiErr.Code = errorResponse.Error
	apiErr.Message = errorResponse.Message

	if apiErr.Message == "" {
		apiErr.Message = response.Status
	}

	return apiErr
}

func decodeJSONResponse(body io.Reader, target any) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("response body must contain a single JSON object")
		}
		return err
	}

	return nil
}

func joinURLPath(basePath, endpointPath string) string {
	if basePath == "" {
		return endpointPath
	}

	if endpointPath == "" {
		return basePath
	}

	baseHasTrailingSlash := strings.HasSuffix(basePath, "/")
	joined := path.Join(basePath, endpointPath)

	if strings.HasSuffix(endpointPath, "/") && !strings.HasSuffix(joined, "/") {
		return joined + "/"
	}
	if baseHasTrailingSlash && !strings.HasPrefix(endpointPath, "/") && !strings.HasPrefix(joined, "/") {
		return "/" + joined
	}

	return joined
}

func transportForConfig(insecureTLS bool) http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if insecureTLS {
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{}
		}
		transport.TLSClientConfig.InsecureSkipVerify = true
	}

	return transport
}
