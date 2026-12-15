package ui

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/fsnotify/fsnotify"
	"github.com/joshan-kana/vela/apps/tui/config"
)

// A new watch compares the current file before waiting. Edits between
// successive subscriptions cannot silently leave the active bindings stale.
func watchKeybindings(previous [32]byte, newWatcher func() (*fsnotify.Watcher, error)) tea.Cmd {
	return func() tea.Msg {
		path, err := config.ConfigPath()
		if err != nil {
			return bindingsReloadMsg{err: err}
		}
		watcher, err := newWatcher()
		if err != nil {
			return bindingsReloadMsg{err: err}
		}
		defer func() { _ = watcher.Close() }()
		if err := watcher.Add(filepath.Dir(path)); err != nil {
			return bindingsReloadMsg{err: err}
		}
		current := readKeybindingRevision(path)
		if current.revision != previous {
			return current
		}
		return awaitKeybindingEvent(path, watcher, previous)
	}
}

func readKeybindingRevision(path string) bindingsReloadMsg {
	data, err := os.ReadFile(path)
	if err != nil {
		return bindingsReloadMsg{revision: sha256.Sum256([]byte(err.Error())), err: err}
	}
	managedPath, err := config.ManagedPath()
	if err != nil {
		return bindingsReloadMsg{err: err}
	}
	managedData, err := os.ReadFile(managedPath)
	if err != nil && !os.IsNotExist(err) {
		return bindingsReloadMsg{err: err}
	}
	// A present but empty managed file is invalid, not the same revision as
	// an absent file. Include presence as well as content in the digest.
	present := byte(0)
	if err == nil {
		present = 1
	}
	revision := sha256.Sum256(append(append(data, present), managedData...))
	keys, err := config.ParseEffectiveKeybindings(data, managedData)
	return bindingsReloadMsg{revision: revision, keys: keys, err: err}
}

func awaitKeybindingEvent(path string, watcher *fsnotify.Watcher, previous [32]byte) bindingsReloadMsg {
	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return bindingsReloadMsg{err: errors.New("keybinding watcher stopped")}
			}
			managedPath, err := config.ManagedPath()
			if err != nil {
				return bindingsReloadMsg{err: err}
			}
			if filepath.Clean(event.Name) != filepath.Clean(path) && filepath.Clean(event.Name) != filepath.Clean(managedPath) ||
				event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			current := readKeybindingRevision(path)
			if current.revision != previous {
				return current
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return bindingsReloadMsg{err: errors.New("keybinding watcher stopped")}
			}
			return bindingsReloadMsg{err: err}
		}
	}
}
