package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestSuccessfulFormSubmissionInvalidatesDetailCache(t *testing.T) {
	m := AppModel{state: stateForm, form: newFormModel(nil, nil), detailCache: map[string]detailSnapshot{
		"DEMO-9": {data: detailDataMsg{issue: &ytcli.Issue{IDReadable: "DEMO-9", Summary: "Old"}}, retrieved: time.Now()},
	}}
	result, _ := m.Update(formSubmittedMsg{issueID: "DEMO-9"})
	if _, ok := result.(AppModel).detailCache["DEMO-9"]; ok {
		t.Fatal("stale detail would reopen after edit")
	}
}

func TestSavedSearchPopupFitsCompactTerminals(t *testing.T) {
	for _, size := range []struct{ w, h int }{{60, 20}, {80, 24}} {
		m := AppModel{width: size.w, height: size.h, savedFilter: textinput.New(), savedSearches: []ytcli.SavedSearch{
			{Name: "Release blockers", Query: "#Unresolved"}, {Name: "Next week", Query: "due date: next week"},
		}}
		view := m.renderSavedSearches()
		if got := lipgloss.Width(view); got > size.w {
			t.Errorf("%dx%d popup width %d overflows", size.w, size.h, got)
		}
		if got := lipgloss.Height(view); got > size.h {
			t.Errorf("%dx%d popup height %d overflows", size.w, size.h, got)
		}
		m.savedShow = true
		m.state = stateDashboard
		m.dashboard = newDashboardModel(nil, nil)
		m.dashboard.width = size.w
		m.dashboard.height = size.h - 5
		full := m.View()
		if lipgloss.Height(full) != size.h || lipgloss.Width(full) != size.w || !strings.Contains(full, "Saved searches") {
			t.Errorf("%dx%d saved search view does not fit terminal viewport", size.w, size.h)
		}
	}
}
