package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueEditorUsesWidthWithoutOverflow(t *testing.T) {
	for _, size := range [][2]int{{50, 18}, {78, 26}, {110, 31}, {166, 40}} {
		m := newFormModel(nil, nil)
		m.width, m.height = size[0], size[1]
		m.setupForm("EX")
		m.loading = false
		m.projects = []ytcli.Project{{ShortName: "EX", Name: "Example project"}}
		m.projectFieldsSeen = map[string]bool{"EX": true}
		m.projectChoices = map[string][]ytcli.ChoiceField{"EX": {
			{Name: "Workflow", ValueType: "state[1]", IssueType: "StateIssueCustomField", Options: []string{"Backlog", "Review"}},
			{Name: "Area", ValueType: "enum[*]", IssueType: "MultiEnumIssueCustomField", Options: []string{"Frontend", "Backend"}},
		}}
		m.prepareChoiceFields(nil)
		m.summaryInput.SetValue("A project with real fields")
		m.descTextArea.SetValue(strings.Repeat("Long description text for editing.\n", 8))
		m.focusIndex = fieldChoices
		view := m.View()
		if got := lipgloss.Width(view); got > m.width {
			t.Errorf("%dx%d: editor width overflowed to %d", m.width, m.height, got)
		}
		if got := lipgloss.Height(view); got > m.height {
			t.Errorf("%dx%d: editor height overflowed to %d", m.width, m.height, got)
		}
		if !strings.Contains(view, "Workflow") || !strings.Contains(view, "Description") {
			t.Errorf("%dx%d: editor omitted essential fields", m.width, m.height)
		}
		if m.wideFormLayout() && !strings.Contains(view, "Project fields") {
			t.Errorf("%dx%d: wide editor does not display side rail", m.width, m.height)
		}
	}
}
