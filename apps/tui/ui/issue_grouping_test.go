package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestIssueGroupingUsesDynamicFieldAndCollapsibleHeader(t *testing.T) {
	m := newIssuesModel(nil, nil)
	m.width = 120
	m.height = 32
	m.updateTableColumns()
	m.groupBy = "Impact"
	m.issues = []ytcli.Issue{
		{IDReadable: "EX-1", Summary: "First", CustomFields: []ytcli.CustomField{{Name: "Impact", Value: map[string]any{"name": "Major"}}}},
		{IDReadable: "EX-2", Summary: "Second", CustomFields: []ytcli.CustomField{{Name: "Impact", Value: map[string]any{"name": "Minor"}}}},
		{IDReadable: "EX-3", Summary: "Third", CustomFields: []ytcli.CustomField{{Name: "Impact", Value: map[string]any{"name": "Major"}}}},
	}
	m.updateTableRows()
	if len(m.rowGroups) != 5 || len(m.table.Rows()) != 5 {
		t.Fatalf("expected 2 group headers and 3 items, got %d rows", len(m.table.Rows()))
	}
	if m.rowGroups[0] != "Major" {
		t.Fatalf("group order wrong: %+v", m.rowGroups)
	}
	m.loading = false
	m.table.SetCursor(0)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("group header Enter wrongly navigated to issue")
	}
	m = next
	if !m.groupCollapsed["Major"] || len(m.table.Rows()) != 3 {
		t.Fatalf("group did not collapse: %+v", m.groupCollapsed)
	}
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	if cmd != nil || next.groupCollapsed["Major"] {
		t.Fatal("Space didn't expand group")
	}
	if len(next.table.Rows()) != 5 {
		t.Fatal("expanded issues not restored")
	}
}

func TestIssueGroupingRestoredPerView(t *testing.T) {
	m := newIssuesModel(nil, nil)
	m.projectCode = "EX"
	m.baseQuery = ""
	m.groupBy = "Impact"
	m.groupCollapsed = map[string]bool{"Major": true}
	m.rememberViewState()
	m.groupBy = ""
	m.groupCollapsed = nil
	if !m.restoreViewState("EX", "") {
		t.Fatal("view not stored")
	}
	if m.groupBy != "Impact" || !m.groupCollapsed["Major"] {
		t.Fatal("grouping not restored")
	}
}
