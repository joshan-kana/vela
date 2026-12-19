package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"testing"
)

func TestFormEscKeepsUnsavedInputUntilConfirmed(t *testing.T) {
	m := newFormModel(nil, nil)
	m.width = 85
	m.height = 27
	m.summaryInput.SetValue("Draft summary")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil {
		t.Fatal("draft disappeared before confirmation")
	}
	if !updated.discardPrompt || updated.summaryInput.Value() != "Draft summary" {
		t.Fatal("form draft not preserved")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if updated.discardPrompt || updated.summaryInput.Value() != "Draft summary" {
		t.Fatal("cancelling discard lost input")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})
	_, cmd = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd == nil {
		t.Fatal("confirmed discard did not navigate back")
	}
	if _, ok := cmd().(popStateMsg); !ok {
		t.Fatal("confirmed discard did not send back navigation")
	}
}
