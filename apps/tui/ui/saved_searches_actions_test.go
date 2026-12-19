package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestSavedSearchModalUsesCurrentActionsAndRetainsHelpFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDashboard
	m.width, m.height = 80, 24
	m.cfg.Keybindings = map[string][]string{"saved.open": {"ctrl+e"}, "saved.cancel": {"ctrl+t"}, "global.help": {"ctrl+y"}}
	if err := validateActionBindings(m.cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m.savedShow = true
	m.savedSearches = []ytcli.SavedSearch{{ID: "v", Name: "Project view", Query: "project: FIX"}}
	m.savedLoading = false
	m.savedLoaded = true
	m.savedFilter = textinput.New()
	m.savedFilter.Focus()
	if got := stripAnsi(m.renderSavedSearches()); !strings.Contains(got, "Ctrl+E Open") || !strings.Contains(got, "Ctrl+T Close") {
		t.Fatalf("modal advertises obsolete keys: %q", got)
	}
	found := false
	for _, entry := range m.helpEntries() {
		if entry.meaning == "Open selected saved search" && entry.key == "Ctrl+E" {
			found = true
		}
	}
	if !found {
		t.Fatal("Help does not include active saved-search commands")
	}
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = result.(AppModel)
	if !m.savedShow {
		t.Fatal("released Enter opened saved view")
	}
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = result.(AppModel)
	if !m.helpShow || !m.savedShow {
		t.Fatal("remapped Help unavailable while filtering saved views")
	}
	if view := stripAnsi(m.View()); !strings.Contains(view, "Keyboard shortcuts") || strings.Contains(view, "Saved searches") {
		t.Fatalf("Help rendered behind active saved view: %q", view)
	}
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = result.(AppModel)
	if m.helpShow || !m.savedShow {
		t.Fatal("Help dismissal leaked Esc into saved search modal")
	}
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = result.(AppModel)
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = result.(AppModel)
	if m.helpShow || !m.savedShow {
		t.Fatal("remapped Help could not toggle closed without closing saved view")
	}
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = result.(AppModel)
	if m.savedShow || m.state != stateIssues || m.stateData != "query:project: FIX" {
		t.Fatalf("remapped Open failed: saved=%t state=%s data=%q", m.savedShow, m.state, m.stateData)
	}
}

func TestHelpOverlayRetainsCommandPaletteAndConsumesEscape(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDashboard
	m.width, m.height = 80, 24
	m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
	_ = m.openPalette(paletteCommands)
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = result.(AppModel)
	if !m.helpShow || !m.paletteShow {
		t.Fatal("Help did not open over command palette")
	}
	if !strings.Contains(stripAnsi(m.View()), "Keyboard shortcuts") {
		t.Fatal("Help is obscured by command palette")
	}
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = result.(AppModel)
	if m.helpShow || !m.paletteShow {
		t.Fatal("Help Escape leaked into underlying command palette")
	}
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = result.(AppModel)
	if m.paletteShow {
		t.Fatal("palette did not close after Help was dismissed")
	}
}
