package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestChoicePickerIsKeyboardAccessible(t *testing.T) {
	m := newFormModel(nil, nil)
	m.width = 82
	m.height = 19
	m.initialProjectCode = "demo"
	m.projectChoices = map[string][]ytcli.ChoiceField{"demo": {{Name: "Workflow", IssueType: "StateIssueCustomField", Options: []string{"Queued", "Approved"}}, {Name: "Tags", IssueType: "MultiEnumIssueCustomField", Multi: true, Options: []string{"Frontend", "Backend"}}}}
	m.choiceSelected = map[string]map[string]bool{"Workflow": {}, "Tags": {}}
	m.choiceOriginal = map[string]map[string]bool{"Workflow": {}, "Tags": {}}
	m.projectFieldsSeen = map[string]bool{"demo": true}
	m.focusIndex = fieldChoices
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = model
	if !m.choiceOpen {
		t.Fatal("enter did not open choice picker")
	}
	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = model
	if !m.choiceSelected["Workflow"]["Queued"] {
		t.Fatal("enter did not choose workflow option")
	}
	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = model
	if m.choiceOpen {
		t.Fatal("escape did not close picker")
	}
}

func TestEditingUnavailableChoicesNeverClearsUnchangedValues(t *testing.T) {
	for _, test := range []struct {
		name      string
		multi     bool
		original  any
		available []string
		old       string
	}{
		{"archived single", false, map[string]any{"name": "Archived"}, []string{"New", "Open"}, "Archived"},
		{"removed user", false, map[string]any{"login": "former-user"}, []string{"new-user"}, "former-user"},
		{"archived multi", true, []any{map[string]any{"name": "Old"}, map[string]any{"name": "Current"}}, []string{"Current", "New"}, "Old"},
	} {
		t.Run(test.name, func(t *testing.T) {
			kind := "SingleEnumIssueCustomField"
			if test.multi {
				kind = "MultiEnumIssueCustomField"
			}
			field := ytcli.ChoiceField{Name: "Selection", IssueType: kind, ValueType: "enum[1]", Multi: test.multi, Options: test.available}
			issue := &ytcli.Issue{CustomFields: []ytcli.CustomField{{Name: field.Name, Type: kind, Value: test.original}}}
			m := newFormModel(nil, nil)
			m.width, m.height = 80, 24
			m.isEdit = true
			m.initialProjectCode = "EX"
			m.projectChoices = map[string][]ytcli.ChoiceField{"EX": {field}}
			m.prepareChoiceFields(issue)
			if !strings.Contains(m.renderChoiceFields(68), test.old) {
				t.Fatalf("existing unavailable selection %q is hidden in edit form", test.old)
			}
			pending, err := m.validatedChoiceFields()
			if err != nil || len(pending) != 0 {
				t.Fatalf("untouched unavailable value would be overwritten: %+v, %v", pending, err)
			}
			m.openChoicePicker()
			found := false
			for index, value := range m.filteredChoiceOptions() {
				if value == test.old {
					found = true
					m.choiceCursor = index
					break
				}
			}
			if !found || !strings.Contains(stripAnsi(m.renderChoicePicker()), "unavailable") {
				t.Fatal("previously selected unavailable value cannot be deliberately changed")
			}
			if test.multi {
				m.activateChoicePicker(true)
				pending, err = m.validatedChoiceFields()
				if err != nil || len(pending) != 1 || len(pending[0].Values) != 1 || pending[0].Values[0] != "Current" {
					t.Fatalf("deliberately clearing an unavailable multi-value failed: %+v, %v", pending, err)
				}
			}
		})
	}
}
