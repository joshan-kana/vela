package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestCompactProjectFieldPickerExposesAllFieldsAndOverflow(t *testing.T) {
	for _, count := range []int{3, 7} {
		m := newDetailModel(nil, nil)
		m.width, m.height = 41, 13 // root terminal 45x16, accounting for the route bar
		m.loading = false
		m.issue = &ytcli.Issue{IDReadable: "FOO-8"}
		m.projectFields = []ytcli.ChoiceField{
			{Name: "Urgency", ValueType: "enum[1]", IssueType: "SingleEnumIssueCustomField", Options: []string{"High", "Low"}},
			{Name: "Workflow", ValueType: "state[1]", IssueType: "StateIssueCustomField", Options: []string{"Open", "Closed"}},
			{Name: "Work Kind", ValueType: "enum[*]", IssueType: "MultiEnumIssueCustomField", Multi: true, Options: []string{"Bug", "Feature"}},
		}
		for len(m.projectFields) < count {
			m.projectFields = append(m.projectFields, ytcli.ChoiceField{Name: "Field " + strings.Repeat("X", len(m.projectFields)+1), ValueType: "string"})
		}
		m.openFieldInspector()
		view := stripAnsi(m.renderFieldInspector())
		if !strings.Contains(view, "Work Kind") {
			t.Fatalf("%d fields: third field hidden in compact 45x16 mode: %s", count, view)
		}
		if count > 3 && !strings.Contains(view, "1–3 of 7 fields") {
			t.Fatalf("overflow count invisible: %s", view)
		}
		if rows := strings.Count(view, "\n") + 1; rows > 13 {
			t.Fatalf("compact field dialog exceeds available height: %d rows", rows)
		}
		for _, line := range strings.Split(view, "\n") {
			if width := ansi.StringWidth(line); width > 41 {
				t.Fatalf("field dialog line exceeds width: %d", width)
			}
		}
		if count > 3 {
			for i := 0; i < 6; i++ {
				m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
			}
			scrolled := stripAnsi(m.renderFieldInspector())
			if !strings.Contains(scrolled, "5–7 of 7 fields") {
				t.Fatalf("field picker failed to show a later page: %s", scrolled)
			}
		}
	}
}

func TestCompactMultiSelectChoicesShowPositionWithoutClipping(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.width, m.height = 41, 13
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "BAR-9"}
	m.projectFields = []ytcli.ChoiceField{{Name: "Category", ValueType: "enum[*]", Multi: true, IssueType: "MultiEnumIssueCustomField", Options: []string{"One", "Two", "Three", "Four", "Five", "Six"}}}
	m.openFieldInspector()
	m.chooseProjectField(m.projectFields[0])
	view := stripAnsi(m.renderFieldInspector())
	if !strings.Contains(view, "1–2 of 6 choices") {
		t.Fatalf("missing visible multi-select scroll indication: %s", view)
	}
	if rows := strings.Count(view, "\n") + 1; rows > 13 {
		t.Fatalf("multi-select picker exceeds height: %d", rows)
	}
}
