package ui

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type sessionLocation struct {
	Version     int    `json:"version"`
	Server      string `json:"server"`
	Screen      State  `json:"screen"`
	Data        string `json:"data,omitempty"`
	HomeSection int    `json:"home_section,omitempty"`
}

// stateDirectory resolves persistent state for the terminal client.
func stateDirectory() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base != "" && !filepath.IsAbs(base) {
		return "", errors.New("XDG_STATE_HOME must be an absolute path")
	}
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "vela", "tui"), nil
}

// Sessions are isolated by server without exposing its URL in filenames.
func serverSessionPath(server string) (string, error) {
	base, err := stateDirectory()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(normalizeURL(server)))
	return filepath.Join(base, "sessions", fmt.Sprintf("%x.json", digest)), nil
}

func resumableScreen(screen State) bool {
	switch screen {
	case stateDashboard, stateProjects, stateBoards, stateIssues, stateDetail, stateArticles, stateArticleDetail:
		return true
	}
	return false
}

func readSession(server string) *sessionLocation {
	path, err := serverSessionPath(server)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var session sessionLocation
	if json.Unmarshal(data, &session) != nil || session.Version != 1 ||
		!resumableScreen(session.Screen) || normalizeURL(session.Server) != normalizeURL(server) {
		return nil
	}
	if (session.Screen == stateDetail || session.Screen == stateArticleDetail) && session.Data == "" {
		return nil
	}
	return &session
}

func writeSession(session sessionLocation) error {
	if session.Server == "" || !resumableScreen(session.Screen) {
		return errors.New("invalid session destination")
	}
	path, err := serverSessionPath(session.Server)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".session-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if err = f.Chmod(0600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (m AppModel) persistLocation() {
	if !resumableScreen(m.state) || m.client == nil {
		return
	}
	_ = writeSession(sessionLocation{Version: 1, Server: m.client.AccountStorageKey(), Screen: m.state, Data: m.stateData, HomeSection: int(m.dashboard.active)})
}
