package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestMouseWheelKeepsWorkingWhenModalShortcutsChange(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"saved.next": {"ctrl+x"}, "picker.next": {"ctrl+v"}, "field-picker.next": {"ctrl+g"}}}
	m := AppModel{cfg: cfg, state: stateDashboard, width: 80, height: 24, savedShow: true, savedFilter: textinput.New(),
		savedSearches: []ytcli.SavedSearch{{Name: "First", Query: "A"}, {Name: "Second", Query: "B"}}}
	m.scrollWithPointer(tea.KeyDown)
	if m.savedCursor != 1 {
		t.Fatalf("wheel ignored after key remap: %d", m.savedCursor)
	}
}

func TestPointerWheelUsesFocusedModalAfterShortcutReplacement(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"saved.previous": {"ctrl+k"}, "saved.next": {"ctrl+x"},
		"picker.previous": {"ctrl+p"}, "picker.next": {"ctrl+v"},
		"field-picker.previous": {"ctrl+n"}, "field-picker.next": {"ctrl+g"},
	}}
	wheel := func(m AppModel, button tea.MouseButton) AppModel {
		next, _ := m.handleMouse(tea.MouseMsg{X: 15, Y: 9, Button: button, Action: tea.MouseActionPress})
		return next.(AppModel)
	}
	m := AppModel{cfg: cfg, state: stateDashboard, width: 80, height: 24, savedShow: true, savedFilter: textinput.New(), savedSearches: []ytcli.SavedSearch{{Name: "One"}, {Name: "Two"}, {Name: "Three"}}}
	m = wheel(m, tea.MouseButtonWheelDown)
	if m.savedCursor != 2 || !m.savedShow {
		t.Fatalf("wheel did not scroll saved chooser: %d", m.savedCursor)
	}
	m = wheel(m, tea.MouseButtonWheelUp)
	if m.savedCursor != 0 {
		t.Fatalf("reverse wheel did not scroll chooser: %d", m.savedCursor)
	}
	m.savedShow = false
	m.searchShow = true
	m.searchInput = textinput.New()
	m.searchResults = []ytcli.Issue{{IDReadable: "X-1"}, {IDReadable: "X-2"}, {IDReadable: "X-3"}}
	m = wheel(m, tea.MouseButtonWheelDown)
	if m.searchCursor != 2 || !m.searchShow {
		t.Fatalf("global search did not keep wheel: %d", m.searchCursor)
	}
	m.searchShow = false
	m.state = stateDetail
	m.detail = newDetailModel(nil, cfg)
	m.detail.projectFields = []ytcli.ChoiceField{{Name: "One"}, {Name: "Two"}, {Name: "Three"}}
	m.detail.mode = modeFieldList
	m = wheel(m, tea.MouseButtonWheelDown)
	if m.detail.fieldCursor != 2 || m.detail.mode != modeFieldList {
		t.Fatalf("field picker lost pointer scrolling: %d", m.detail.fieldCursor)
	}
}
