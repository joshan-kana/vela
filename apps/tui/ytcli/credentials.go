package ytcli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"os"
	"path/filepath"
	"strings"
)

// GetConfiguredBaseURL reads the current base URL.
func (c *Client) GetConfiguredBaseURL() string {
	c.credentialsMu.RLock()
	defer c.credentialsMu.RUnlock()
	return c.baseURL
}

// AccountStorageKey isolates private local state by credential identity, not
// just host. It never exposes the bearer token or its full digest as a name.
func (c *Client) AccountStorageKey() string {
	if c == nil {
		return ""
	}
	c.credentialsMu.RLock()
	defer c.credentialsMu.RUnlock()
	if c.baseURL == "" || c.token == "" {
		return ""
	}
	if c.storageKey != "" {
		return c.storageKey
	}
	digest := sha256.Sum256([]byte(c.token))
	return strings.TrimRight(strings.ToLower(c.baseURL), "/") + "#account-" + hex.EncodeToString(digest[:16])
}

// AuthenticatedAccountID returns the identity verified by YouTrack for these credentials.
func (c *Client) AuthenticatedAccountID() string {
	c.credentialsMu.RLock()
	defer c.credentialsMu.RUnlock()
	return c.authenticatedID
}

// BindAccountStorageKey selects the existing private storage namespace for a verified account.
func (c *Client) BindAccountStorageKey(key string) error {
	c.credentialsMu.Lock()
	defer c.credentialsMu.Unlock()
	if c.authenticatedID == "" || key == "" {
		return fmt.Errorf("cannot bind storage without a verified account identity")
	}
	c.storageKey = key
	return nil
}

// HasCredentials checks whether a server and token are configured.
func (c *Client) HasCredentials() bool {
	c.credentialsMu.RLock()
	defer c.credentialsMu.RUnlock()
	return c.baseURL != "" && c.token != ""
}

func (c *Client) SetCredentials(baseURL, token string) {
	resolvedURL := resolveEnvValue(baseURL)
	resolvedToken := resolveEnvValue(token)
	c.credentialsMu.Lock()
	defer c.credentialsMu.Unlock()
	if c.baseURL == resolvedURL && c.token == resolvedToken {
		return
	}
	c.baseURL = resolvedURL
	c.token = resolvedToken
	c.authenticatedID = ""
	c.storageKey = ""
	c.choiceCache = &schemaCache{}
}

// SaveCredentials writes the config.json.
func (c *Client) SaveCredentials(baseURL, token string) error {
	c.SetCredentials(baseURL, token)

	cfg, err := config.LoadLocalConfig()
	if err != nil {
		return err
	}
	cfg.URL = baseURL
	cfg.Token = token
	found := false
	for i := range cfg.Servers {
		if strings.EqualFold(strings.TrimRight(resolveEnvValue(cfg.Servers[i].URL), "/"), strings.TrimRight(resolveEnvValue(baseURL), "/")) &&
			resolveEnvValue(cfg.Servers[i].Token) == resolveEnvValue(token) {
			cfg.Servers[i].Token = token
			found = true
			break
		}
	}
	if !found {
		cfg.Servers = append(cfg.Servers, config.ServerConfig{URL: baseURL, Token: token})
	}
	return config.SaveConfig(cfg)
}

// parseEnvFile reads an env file and returns all key-value pairs.
func parseEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	envMap := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		key = strings.TrimPrefix(key, "export ")
		key = strings.TrimSpace(key)
		val := strings.TrimSpace(parts[1])
		// Remove surrounding quotes
		val = strings.Trim(val, "'\"")
		envMap[key] = val
	}

	return envMap, nil
}

// resolveEnvValue resolves only explicit environment references. An app-owned
// private env file may supply values; the current working directory never does.
func resolveEnvValue(val string) string {
	if !strings.HasPrefix(val, "$") {
		return val
	}
	envName := strings.TrimPrefix(val, "$")
	if value := os.Getenv(envName); value != "" {
		return value
	}
	path, err := config.ConfigPath()
	if err != nil {
		return ""
	}
	values, err := parseEnvFile(filepath.Join(filepath.Dir(path), ".env"))
	if err == nil {
		return values[envName]
	}
	return ""
}
