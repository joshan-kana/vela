package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ConfigPath resolves the application's runtime configuration, honoring XDG_CONFIG_HOME.
func ConfigPath() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base != "" && !filepath.IsAbs(base) {
		return "", errors.New("XDG_CONFIG_HOME must be an absolute path")
	}
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "vela", "tui", "config.json"), nil
}

// writePrivateConfig atomically installs private settings without truncating a live file.
func writePrivateConfig(path string, content []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if stat, err := os.Lstat(path); err == nil && stat.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to overwrite symlinked config %q", path)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	temp, err := os.CreateTemp(dir, ".vela-*.json")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(temp.Name())
		}
	}()
	if err = temp.Chmod(0600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err = temp.Write(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err = temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

// ReadCredentials reads only the authentication fields. Optional preferences
// cannot prevent a saved account from being used, but malformed JSON and
// invalid credential types still fail rather than silently replacing secrets.
func ReadCredentials() (string, string, error) {
	path, err := ConfigPath()
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// Retain first-launch creation of the private default preferences.
		if _, err := loadConfig(); err != nil {
			return "", "", err
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", "", err
	}
	var credentials struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &credentials); err != nil {
		return "", "", err
	}
	return credentials.URL, credentials.Token, nil
}

// ParseKeybindings extracts just the runtime shortcut overrides.
func ParseKeybindings(data []byte) (map[string][]string, error) {
	var settings struct {
		Keybindings map[string][]string `json:"keybindings"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, err
	}
	return settings.Keybindings, nil
}

// ReadKeybindings reads shortcut settings without replacing mutable application state.
func ReadKeybindings() (map[string][]string, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	managedPath, err := ManagedPath()
	if err != nil {
		return nil, err
	}
	managed, err := os.ReadFile(managedPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return ParseEffectiveKeybindings(data, managed)
}

// ThemePath resolves an optional user-managed palette alongside preferences.
func ThemePath() (string, error) {
	path, err := ConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "theme.json"), nil
}
