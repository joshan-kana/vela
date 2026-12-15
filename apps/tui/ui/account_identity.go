package ui

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/statefile"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

type directIssueAuthMsg struct {
	issueKey string
	err      error
}

// Opening an issue by argument must verify its principal before loading
// account-scoped drafts, so a renewed token uses the same private state.
func authenticateDirectIssue(client *ytcli.Client, issueKey string) tea.Cmd {
	return func() tea.Msg {
		ok, err := client.CheckAuth()
		if err == nil && !ok {
			err = errors.New("authenticate with YouTrack before opening the issue")
		}
		if err == nil {
			err = bindAuthenticatedAccount(client)
		}
		return directIssueAuthMsg{issueKey: issueKey, err: err}
	}
}

type accountStorageAlias struct {
	Version    int    `json:"version"`
	StorageKey string `json:"storage_key"`
}

// bindAuthenticatedAccount keeps an account's original private state namespace
// when its YouTrack API token changes. Only the authenticated principal may
// select an existing namespace; a different user on the same server cannot.
func bindAuthenticatedAccount(client *ytcli.Client) error {
	if client == nil || client.AuthenticatedAccountID() == "" {
		return errors.New("cannot identify the authenticated YouTrack user")
	}
	server := strings.TrimRight(strings.ToLower(client.GetConfiguredBaseURL()), "/")
	if server == "" {
		return errors.New("cannot identify the authenticated YouTrack server")
	}
	base, err := stateDirectory()
	if err != nil {
		return err
	}
	dir := filepath.Join(base, "accounts")
	principal := sha256.Sum256([]byte(server + "\x00" + client.AuthenticatedAccountID()))
	path := filepath.Join(dir, fmt.Sprintf("%x.json", principal))
	legacy := client.AccountStorageKey()
	return statefile.WithLock(path, false, func() error {
		alias := accountStorageAlias{Version: 1, StorageKey: legacy}
		info, err := os.Lstat(path)
		switch {
		case err == nil:
			if !info.Mode().IsRegular() {
				return fmt.Errorf("refusing non-regular account identity record %q", path)
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			if err := json.Unmarshal(data, &alias); err != nil {
				return err
			}
		case !os.IsNotExist(err):
			return err
		default:
			if err := writeAccountStorageAlias(dir, path, alias); err != nil {
				return err
			}
		}
		if alias.Version != 1 || !strings.HasPrefix(alias.StorageKey, server+"#account-") ||
			len(alias.StorageKey) != len(server+"#account-")+32 {
			return errors.New("invalid account storage identity record")
		}
		return client.BindAccountStorageKey(alias.StorageKey)
	})
}

func writeAccountStorageAlias(dir, path string, alias accountStorageAlias) error {
	data, err := json.Marshal(alias)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".account-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
