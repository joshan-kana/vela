package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbletea"
)

func TestFormDescriptionArrowKeysKeepContent(t *testing.T) {
	m := newFormModel(nil, nil)
	m.width = 120
	m.loading = false
	m.focusIndex = fieldDescription
	m.focusCurrent()

	// A long description whose every line is identical so any rendered content
	// line matches the substring (blank/end-of-buffer padding lines do not).
	line := "A very long line of description text that wraps around the textarea."
	desc := strings.TrimSuffix(strings.Repeat(line+"\n", 30), "\n")
	m.descTextArea.SetValue(desc)

	// Render pass: applies the target width to the rendering copy.
	m.View()

	// Press down arrow a few times.
	for i := 0; i < 5; i++ {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}

	// The stored value must never change.
	if got := m.descTextArea.Value(); got != desc {
		t.Fatalf("description content was lost after arrow navigation\n got: %q\nwant: %q", got, desc)
	}

	// The rendered view must still show actual description content rather than
	// blank end-of-buffer padding.
	view := m.View()
	if !strings.Contains(view, line) {
		t.Log(view)
		t.Fatal("description not rendered after arrow navigation (viewport lost content)")
	}
}

func TestEditFormLoadsTheIssueProjectSchema(t *testing.T) {
	m := newFormModel(nil, nil)
	m.width = 86
	m.height = 30
	m.setupForm("edit:DEMO-7")
	m, _ = m.Update(projectsLoadedMsg{generation: m.generation, projects: []ytcli.Project{{ShortName: "ALPHA"}, {ShortName: "BETA"}}})
	if m.projectFieldsSeen["ALPHA"] {
		t.Fatal("requested an unrelated project's schema before loading issue")
	}
	issue := &ytcli.Issue{IDReadable: "DEMO-7", Project: &ytcli.Project{ShortName: "BETA"}, Summary: "Edit fields", CustomFields: []ytcli.CustomField{
		{Name: "Workflow", Value: map[string]interface{}{"name": "Planned"}},
		{Name: "Assignee", Value: map[string]interface{}{"login": "taylor17", "fullName": "Taylor Example"}},
	}}
	var cmd tea.Cmd
	m, cmd = m.Update(formDataLoadedMsg{generation: m.generation, issueKey: m.editKey, issue: issue})
	if cmd == nil || m.getSelectedProjectCode() != "BETA" {
		t.Fatal("did not request schema for actual issue project")
	}
	fields := []ytcli.ChoiceField{{Name: "Workflow", IssueType: "StateIssueCustomField", Options: []string{"Planned", "Done"}}, {Name: "Tags", IssueType: "MultiEnumIssueCustomField", Multi: true, Options: []string{"Frontend", "Backend"}}}
	m, _ = m.Update(projectFieldsLoadedMsg{generation: m.generation, project: "BETA", fields: fields})
	if !m.isFieldAvailable(fieldChoices) || m.isFieldAvailable(fieldType) || m.isFieldAvailable(fieldPriority) {
		t.Fatal("form offered nonexistent fields or hid real project choices")
	}
	if !m.choiceSelected["Workflow"]["Planned"] {
		t.Fatal("existing workflow value not restored")
	}
	if got := m.assigneeInput.Value(); got != "taylor17" {
		t.Fatalf("assignee should use login, got %q", got)
	}
}
