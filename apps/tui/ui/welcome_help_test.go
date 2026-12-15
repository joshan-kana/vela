package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestWelcomeHelpPreservesFocusedConnectionFields(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.width, m.height = 94, 29
	m.welcome.width, m.welcome.height = m.width, m.height
	if strings.Contains(stripAnsi(m.View()), "YouTrack TUI") || !strings.Contains(stripAnsi(m.View()), "Welcome to Vela") {
		t.Fatal("welcome title uses the old product name")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	m = next.(AppModel)
	if m.helpShow || m.welcome.urlInput.Value() != "?" {
		t.Fatal("welcome stole ordinary question-mark text")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow || !m.actionAvailable("global.help") {
		t.Fatal("modified Help shortcut is not available during login")
	}
	if help := stripAnsi(m.View()); !strings.Contains(help, "Keyboard shortcuts") ||
		!strings.Contains(help, "Switch connection fields") {
		t.Fatalf("welcome Help popup is missing usable shortcuts: %s", help)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || !m.welcome.urlInput.Focused() || m.welcome.urlInput.Value() != "?" {
		t.Fatal("Help Escape leaked into the welcome editor")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(AppModel)
	if !m.welcome.tokenInput.Focused() {
		t.Fatal("welcome field navigation stopped working after Help")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow {
		t.Fatal("Help is unavailable from the focused token field")
	}
}

func TestWelcomeHelpFollowsSavedServerAndReboundKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.width, m.height = 94, 29
	m.welcome.width, m.welcome.height = m.width, m.height
	m.cfg.Keybindings = map[string][]string{"global.help": {"alt+h"}}
	m.welcome.servers = []config.ServerConfig{{URL: "https://example.youtrack.cloud"}}
	m.welcome.selectingServer = true
	if view := stripAnsi(m.View()); !strings.Contains(view, "Welcome to Vela") ||
		!strings.Contains(view, "Alt+H Help") {
		t.Fatal("saved server screen does not advertise its actual Help shortcut")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if m.helpShow {
		t.Fatal("old Help key remained bound after remapping")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h"), Alt: true})
	m = next.(AppModel)
	if !m.helpShow || !strings.Contains(stripAnsi(m.View()), "Choose a saved connection") {
		t.Fatal("saved-server Help does not follow the configured key")
	}
}
