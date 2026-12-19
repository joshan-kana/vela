package ytcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Client wraps YouTrack API operations.
type Client struct {
	credentialsMu   sync.RWMutex
	baseURL         string
	token           string
	authenticatedID string
	storageKey      string
	httpClient      *http.Client
	choiceCache     *schemaCache
}

// Schema results are shared by request snapshots from one account only.
type schemaCache struct {
	mu        sync.RWMutex
	fields    map[string][]ChoiceField
	fetchedAt map[string]time.Time
}

// escapePathSegment keeps caller-supplied identifiers from changing an API
// path's structure. YouTrack IDs are normally safe, but the CLI accepts a
// user-supplied issue target and every path segment should be encoded alike.
func escapePathSegment(segment string) string {
	return url.PathEscape(segment)
}

// Snapshot creates a request client with fixed credentials and the schema
// cache belonging to that account. A credential change replaces cache ownership.
func (c *Client) Snapshot() *Client {
	if c == nil {
		return nil
	}
	c.credentialsMu.Lock()
	if c.choiceCache == nil {
		c.choiceCache = &schemaCache{}
	}
	snapshot := &Client{
		baseURL: c.baseURL, token: c.token,
		authenticatedID: c.authenticatedID, storageKey: c.storageKey,
		httpClient: c.httpClient, choiceCache: c.choiceCache,
	}
	c.credentialsMu.Unlock()
	return snapshot
}

// NewClient creates a new REST Client and loads credentials from config.json.
func NewClient() *Client {
	c := &Client{
		choiceCache: &schemaCache{},
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
	if url, token, err := config.ReadCredentials(); err == nil {
		c.baseURL = url
		c.token = token
	}

	// 1. Resolve $env variables from config if they are present
	c.baseURL = resolveEnvValue(c.baseURL)
	c.token = resolveEnvValue(c.token)

	// 2. Check standard environment variable overrides
	if envURL := os.Getenv("YOUTRACK_BASE_URL"); envURL != "" {
		c.baseURL = envURL
	}
	if envToken := os.Getenv("YOUTRACK_TOKEN"); envToken != "" {
		c.token = envToken
	}

	return c
}

// newRequest helper initializes an http.Request with necessary headers.
func (c *Client) newRequest(method, endpoint string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, endpoint, body)
	if err != nil {
		return nil, err
	}
	c.credentialsMu.RLock()
	token := c.token
	c.credentialsMu.RUnlock()
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// doRequest helper executes the http.Request and returns body and status.
func (c *Client) doRequest(req *http.Request) ([]byte, int, error) {
	client := c.httpClient
	if client == nil {
		client = &http.Client{
			Timeout: 15 * time.Second,
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		errStr := err.Error()
		if strings.Contains(errStr, "timeout") || strings.Contains(errStr, "deadline exceeded") || strings.Contains(errStr, "Client.Timeout") {
			return nil, 0, fmt.Errorf("connection timed out: %w", err)
		}
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return respBody, resp.StatusCode, nil
}

// APIStatusError retains the HTTP response classification for write recovery.
type APIStatusError struct {
	StatusCode int
	Message    string
}

func (e *APIStatusError) Error() string { return e.Message }

// NotSentError means a write failed locally or during read-only preflight;
// no mutation request reached YouTrack.
type NotSentError struct{ Err error }

func (e *NotSentError) Error() string { return e.Err.Error() }
func (e *NotSentError) Unwrap() error { return e.Err }

// DefinitelyRejected reports an outcome known not to have applied: either
// preflight prevented dispatch or the server refused the mutation.
// Timeouts, rate limiting, server errors and lost write replies remain ambiguous.
func DefinitelyRejected(err error) bool {
	var unsent *NotSentError
	if errors.As(err, &unsent) {
		return true
	}
	var status *APIStatusError
	return errors.As(err, &status) &&
		status.StatusCode >= 400 && status.StatusCode < 500 &&
		status.StatusCode != http.StatusRequestTimeout && status.StatusCode != http.StatusTooManyRequests
}

// parseAPIError formats YouTrack API error responses.
func parseAPIError(statusCode int, body []byte) error {
	var apiErr struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if json.Unmarshal(body, &apiErr) == nil && apiErr.ErrorDescription != "" {
		return &APIStatusError{StatusCode: statusCode, Message: fmt.Sprintf("API error: %s (%s)", apiErr.ErrorDescription, apiErr.Error)}
	}
	return &APIStatusError{StatusCode: statusCode, Message: fmt.Sprintf("API returned status %d: %s", statusCode, string(body))}
}

// CheckAuth check YouTrack API auth status.
func (c *Client) CheckAuth() (bool, error) {
	requestClient := c.Snapshot()
	if requestClient.baseURL == "" || requestClient.token == "" {
		return false, nil
	}

	baseURL := requestClient.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/users/me?fields=id,login"

	req, err := requestClient.newRequest("GET", apiURL, nil)
	if err != nil {
		return false, err
	}

	body, statusCode, err := requestClient.doRequest(req)
	if err != nil {
		return false, err
	}

	if statusCode == http.StatusOK {
		var current struct {
			ID    string `json:"id"`
			Login string `json:"login"`
		}
		if err := json.Unmarshal(body, &current); err != nil {
			return false, fmt.Errorf("invalid authenticated user identity: %w", err)
		}
		identity := current.ID
		if identity == "" {
			identity = current.Login
		}
		if identity == "" {
			return false, errors.New("YouTrack omitted the authenticated user identity")
		}
		c.credentialsMu.Lock()
		if c.baseURL == requestClient.baseURL && c.token == requestClient.token {
			if c.authenticatedID != identity {
				c.storageKey = ""
			}
			c.authenticatedID = identity
		}
		c.credentialsMu.Unlock()
		return true, nil
	}
	if statusCode == http.StatusUnauthorized {
		return false, fmt.Errorf("unauthorized: invalid token or URL")
	}
	return false, parseAPIError(statusCode, body)
}
