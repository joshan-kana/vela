package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestDetailFullViewHasLiveBindingAndHelp(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.cfg = &config.Config{Keybindings: map[string][]string{"detail-actions.fullView": {"ctrl+t"}}}
	m.state = stateDetail
	m.detail.cfg = m.cfg
	m.detail.mode = modeActionSelect
	m.detail.issue = &ytcli.Issue{IDReadable: "DEMO-1"}
	m.detail.loading = false
	m.detail.width, m.detail.height = 76, 21
	m.detail.actionCursor = 0
	popup := m.detail.actionMenu().popup
	if !strings.Contains(stripAnsi(popup), "[Ctrl+T] Toggle Full View") {
		t.Fatal("menu did not display effective Full View binding")
	}
	help := ""
	for _, entry := range m.helpEntries() {
		help += entry.key + " " + entry.meaning + "\n"
	}
	if !strings.Contains(help, "Ctrl+T Toggle Full View") {
		t.Fatalf("Full View missing from contextual Help: %s", help)
	}
	next, _ := m.detail.updateIssueActionMode(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}}, nil)
	if next.fullView {
		t.Fatal("obsolete shortcut still activates Full View")
	}
	next, _ = m.detail.updateIssueActionMode(tea.KeyMsg{Type: tea.KeyCtrlT}, nil)
	if !next.fullView || next.mode != modeNormal {
		t.Fatal("remapped Full View shortcut did not execute")
	}
}
