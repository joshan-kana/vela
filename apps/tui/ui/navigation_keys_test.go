package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"testing"
)

func TestNavigationOverridesRespectInputMode(t *testing.T) {
	m := AppModel{cfg: &config.Config{Keybindings: map[string][]string{"navigation.down": {"J"}}}, state: stateDashboard}
	pressed := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")}
	if got := m.navigationKey(pressed); got.Type != tea.KeyDown {
		t.Fatalf("configured key not mapped, got %q", got.String())
	}
	m.state = stateForm
	if got := m.navigationKey(pressed); got.String() != pressed.String() {
		t.Fatal("typing key stolen by navigation")
	}
}

func TestHalfPageNavigationNeverSubmits(t *testing.T) {
	m := AppModel{cfg: &config.Config{}, state: stateDashboard}
	for _, tc := range []struct {
		input    string
		expected tea.KeyType
	}{{"ctrl+d", tea.KeyPgDown}, {"ctrl+u", tea.KeyPgUp}} {
		key := tea.KeyMsg{Type: tea.KeyCtrlD}
		if tc.input == "ctrl+u" {
			key.Type = tea.KeyCtrlU
		}
		if got := m.navigationKey(key); got.Type != tc.expected {
			t.Errorf("%s mapped to %v instead of page movement", tc.input, got.Type)
		}
	}
}
