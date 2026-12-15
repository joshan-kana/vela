package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestResizingIssueTableNeverRendersOldRowsAgainstNewColumns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.width = 140
	m.height = 38
	m.state = stateDetail
	m.issues.width = 140
	m.issues.height = 33
	m.issues.updateTableColumns()
	m.issues.issues = []ytcli.Issue{{IDReadable: "TEST-9", Summary: "Use all available columns"}}
	m.issues.updateTableRows()
	m.issues.table.SetHeight(20)
	if len(m.issues.visibleFields) < 3 {
		t.Fatal("fixture did not create a wide table")
	}
	for _, width := range []int{45, 155, 50, 120, 35, 180} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 25})
		m = next.(AppModel)
		if len(m.issues.table.Rows()) != 1 {
			t.Fatalf("width %d lost issue", width)
		}
		if len(m.issues.table.Rows()[0]) != len(m.issues.table.Columns()) {
			t.Fatalf("width %d: %d values for %d columns", width, len(m.issues.table.Rows()[0]), len(m.issues.table.Columns()))
		}
		if m.issues.table.Rows()[0][0] != "TEST-9" {
			t.Fatalf("width %d changed selected issue", width)
		}
	}
}

func TestLateDetailFromPreviousIssueIsIgnored(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.detail.issueKey = "TEST-2"
	m.stateData = "TEST-2"
	next, _ := m.Update(detailDataMsg{requestKey: "TEST-1", issue: &ytcli.Issue{IDReadable: "TEST-1"}})
	m = next.(AppModel)
	if m.detail.issue != nil {
		t.Fatal("stale issue replaced current navigation")
	}
}
