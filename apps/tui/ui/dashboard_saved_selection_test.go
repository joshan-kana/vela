package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestDashboardSavedViewsAreNavigable(t *testing.T) {
	m := newDashboardModel(nil, nil)
	m.loadingIssues = false
	m.loadingProj = false
	m.searches = []ytcli.SavedSearch{{ID: "1", Name: "First", Query: "for: me"}, {ID: "2", Name: "Second", Query: "project: DEMO"}}
	m.active = panelIssues
	var cmd tea.Cmd
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if cmd != nil || m.active != panelSaved {
		t.Fatal("Tab didn't focus saved views")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.savedCursor != 1 {
		t.Fatalf("down failed in saved views: %d", m.savedCursor)
	}
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter didn't open saved view")
	}
	next, ok := cmd().(pushStateMsg)
	if !ok || next.state != stateIssues || next.data != "query:project: DEMO" {
		t.Fatalf("wrong saved query destination: %+v", next)
	}
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if cmd == nil {
		t.Fatal("new issue action missing")
	}
	created, ok := cmd().(pushStateMsg)
	if !ok || created.state != stateForm || created.data != "" {
		t.Fatalf("new issue from saved view inherited irrelevant project: %+v", created)
	}
}
