package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestDefaultHelpAvailableInTextEditorWithoutStealingQuestionMark(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.width, m.height = 80, 24
	m.state = stateDetail
	m.detail.width, m.detail.height = 76, 21
	m.detail.loading = false
	m.detail.issue = &ytcli.Issue{IDReadable: "IND-1"}
	m.detail.projectFields = []ytcli.ChoiceField{{Name: "Priority", ValueType: "enum", Options: []string{"High"}}}
	m.detail.openFieldInspector()
	if got := m.contextualHelpHint(); got != "Ctrl+Y" {
		t.Fatalf("editor advertised unreachable Help: %q", got)
	}
	found := false
	for _, entry := range m.helpEntries() {
		if entry.meaning == "Contextual help" && entry.key == "Ctrl+Y" {
			found = true
		}
	}
	if !found {
		t.Fatal("focused editor did not explain its available Help shortcut")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	m = next.(AppModel)
	if m.helpShow || m.detail.fieldFilter.Value() != "?" {
		t.Fatal("ordinary question mark was stolen from the search editor")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow || !strings.Contains(stripAnsi(m.renderHelpPopup()), "Ctrl+Y") {
		t.Fatal("modified Help shortcut failed from the editor")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || m.detail.mode != modeFieldList || m.detail.fieldFilter.Value() != "?" {
		t.Fatal("Help Escape leaked into the focused field editor")
	}
}

func TestDefaultHelpAvailableFromGithubReviewComposer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateGitHub
	m.github.composer = reviewGeneralComposer
	if m.contextualHelpHint() != "Ctrl+Y" {
		t.Fatal("GitHub composer has no reachable Help shortcut")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow || m.github.composer != reviewGeneralComposer {
		t.Fatal("GitHub Help took over or dismissed the composer")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || m.github.composer != reviewGeneralComposer {
		t.Fatal("closing GitHub Help dismissed its composer")
	}
}
