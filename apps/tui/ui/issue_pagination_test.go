package ui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssuePagesRemainInteractiveAndRejectOldGenerations(t *testing.T) {
	m := newIssuesModel(nil, &config.Config{PageSize: 20, MaxIssues: 100})
	m.width = 110
	m.height = 32
	m.projectCode = "DEMO"
	m.loading = true
	m.generation = 2
	var page []ytcli.Issue
	for i := 0; i < 20; i++ {
		page = append(page, ytcli.Issue{IDReadable: fmt.Sprintf("DEMO-%d", i+1), Summary: "Example"})
	}
	next, cmd := m.Update(issuesDataMsg{projectCode: "DEMO", generation: 2, issues: page})
	m = next
	if cmd != nil || m.loading || m.loadedAll || len(m.visibleIssueIDs) != 20 {
		t.Fatalf("first page incorrectly blocks navigation: %+v", m)
	}
	m.table.SetCursor(18)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next
	if cmd == nil || !m.loadingPage {
		t.Fatal("moving to final loaded rows must request next page")
	}
	if len(m.issues) != 20 {
		t.Fatal("loading another page discarded existing rows")
	}
	m.generation = 3
	m, cmd = m.Update(issuesDataMsg{projectCode: "DEMO", generation: 2, skip: 20, issues: page})
	if cmd != nil || len(m.issues) != 20 {
		t.Fatal("stale page response changed newer view")
	}
}
