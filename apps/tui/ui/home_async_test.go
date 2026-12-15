package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestDashboardSectionsLoadIndependently(t *testing.T) {
	m := newDashboardModel(nil, nil)
	m.width = 78
	m.height = 25
	m, _ = m.Update(dashboardSavedMsg{generation: 0, searches: []ytcli.SavedSearch{{Name: "Assigned"}}})
	if m.loadingSaved {
		t.Fatal("saved section still pending")
	}
	if !m.loadingIssues || !m.loadingProj {
		t.Fatal("other requests incorrectly marked ready")
	}
	if len(m.searches) != 1 {
		t.Fatal("saved data not presented")
	}
	m.generation = 2
	m, _ = m.Update(dashboardSavedMsg{generation: 1, searches: nil})
	if len(m.searches) != 1 {
		t.Fatal("stale reload cleared saved views")
	}
}
