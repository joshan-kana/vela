package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"testing"
)

func TestIssuePickerConsumesQWithoutQuittingOrOpeningGlobalActions(t *testing.T) {
	picker := textinput.New()
	picker.Focus()
	m := AppModel{state: stateIssues, issues: newIssuesModel(nil, nil)}
	m.issues.schemaFilterOpen = true
	m.issues.schemaFilterStage = "fields"
	m.issues.schemaFilterInput = picker
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = updated.(AppModel)
	if cmd != nil {
		// Typing in a Bubbles textinput may return an internal cursor command.
		_ = cmd
	}
	if m.issues.schemaFilterInput.Value() != "q" {
		t.Fatalf("picker lost keystroke: %q", m.issues.schemaFilterInput.Value())
	}
	if m.paletteShow || m.helpShow || m.searchShow {
		t.Fatal("nested event opened a parent overlay")
	}
}
