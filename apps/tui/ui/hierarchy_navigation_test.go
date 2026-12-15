package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestIssueHierarchyVisibleAndParentNavigable(t *testing.T) {
	issue := &ytcli.Issue{
		IDReadable: "EX-18", Summary: "Child issue",
		Parent:   &ytcli.IssueLink{Issues: []ytcli.Issue{{IDReadable: "EX-2", Summary: "Parent task"}}},
		Subtasks: &ytcli.IssueLink{Issues: []ytcli.Issue{{IDReadable: "EX-19", Summary: "Nested task"}}},
	}
	m := newDetailModel(nil, nil)
	m.width = 120
	m.height = 38
	m.loading = false
	m.issue = issue
	m.updateViewportSizes()
	m.updateViewportContents()
	wide := m.propertiesRail(40, 37)
	if !strings.Contains(wide, "EX-2") || !strings.Contains(wide, "Subtasks") {
		t.Fatalf("hierarchy missing from issue rail: %q", stripAnsi(wide))
	}
	m.width = 55
	m.height = 19
	m.updateViewportSizes()
	m.updateViewportContents()
	compact := m.metadataView()
	if !strings.Contains(compact, "EX-2") || !strings.Contains(compact, "Subtasks") {
		t.Fatalf("hierarchy missing from compact header: %q", stripAnsi(compact))
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if cmd == nil {
		t.Fatal("parent shortcut missing")
	}
	route, ok := cmd().(pushStateMsg)
	if !ok || route.state != stateDetail || route.data != "EX-2" {
		t.Fatalf("wrong parent route: %+v", route)
	}
}
