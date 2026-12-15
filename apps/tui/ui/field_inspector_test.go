package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestIssueFieldInspectorFindsProjectChoicesWithoutHardcodedNames(t *testing.T) {
	m := newDetailModel(ytcli.NewClient(), nil)
	m.width = 100
	m.height = 34
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "SAMPLE-4", Updated: 2026, CustomFields: []ytcli.CustomField{
		{Name: "Impact", Type: "SingleEnumIssueCustomField", Value: map[string]any{"name": "Low"}},
	}}
	m.projectFields = []ytcli.ChoiceField{
		{Name: "Impact", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]", Options: []string{"Low", "Medium", "High"}},
		{Name: "Workflow", IssueType: "StateIssueCustomField", ValueType: "state[1]", Options: []string{"Open", "Closed"}},
	}
	m.openFieldInspector()
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Impact")})
	if len(m.filteredProjectFields()) != 1 {
		t.Fatal("field search failed")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeFieldValue || m.editField.Name != "Impact" {
		t.Fatal("field selection did not open typed choices")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("High")})
	if len(m.filteredEditValues()) != 1 {
		t.Fatal("choice search failed")
	}
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !m.loading || m.editField.Name != "Impact" {
		t.Fatal("single choice was not saved through field-only update")
	}
}

func TestIssueFieldInspectorRejectsInvalidScalarWithoutWriting(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.width = 100
	m.height = 34
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "SAMPLE-4"}
	m.projectFields = []ytcli.ChoiceField{{Name: "Estimate", IssueType: "SimpleIssueCustomField", ValueType: "integer"}}
	m.openFieldInspector()
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeFieldText {
		t.Fatal("integer field did not open typed editor")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("notanumber")})
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.loading || !strings.Contains(m.fieldError, "whole number") {
		t.Fatal("invalid integer reached write path")
	}
}
