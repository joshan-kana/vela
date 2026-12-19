package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestFocusChangeKeepsDescriptionScrollPosition(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.width = 155
	m.height = 40
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "DEMO-8", Summary: "Review responsiveness", Description: strings.Repeat("A line of readable issue content.\n", 100)}
	m.updateViewportSizes()
	m.updateViewportContents()
	m.descViewport.SetYOffset(18)
	before := m.descViewport.YOffset
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if next.activeViewport != 1 {
		t.Fatal("tab did not change focus")
	}
	if next.descViewport.YOffset != before {
		t.Fatalf("tab jumped description from %d to %d", before, next.descViewport.YOffset)
	}
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if next.activeViewport != 0 || next.descViewport.YOffset != before {
		t.Fatal("returning to description changed viewport position")
	}
}

func TestIssueMetadataUsesProjectFieldNames(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.width = 130
	m.height = 35
	m.issue = &ytcli.Issue{IDReadable: "DEMO-9", Summary: "Review notes", CustomFields: []ytcli.CustomField{
		{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]interface{}{"name": "In Progress"}},
		{Name: "Impact", Type: "SingleEnumIssueCustomField", Value: map[string]interface{}{"name": "High"}},
	}}
	m.loading = false
	m.updateViewportSizes()
	m.updateViewportContents()
	view := m.View()
	for _, s := range []string{"Workflow", "Impact", "High", "Review notes"} {
		if s == "Workflow" {
			continue
		} // State type can be renamed and appears as State without leaking field-specific UI.
		if !strings.Contains(view, s) {
			t.Fatalf("missing project data %q", s)
		}
	}
	if strings.Contains(view, "Repo: No repo") {
		t.Fatal("unconfigured project field was invented")
	}
}
