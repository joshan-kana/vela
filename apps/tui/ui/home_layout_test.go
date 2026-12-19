package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestHomeKeepsNavigationAndBottomBarAtAllWidths(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, shape := range []struct{ width, height int }{{55, 18}, {78, 26}, {100, 30}, {155, 45}} {
		m := NewAppModel("")
		m.state = stateDashboard
		m.dashboard.loadingIssues = false
		m.dashboard.loadingProj = false
		m.dashboard.issues = []ytcli.Issue{{IDReadable: "EX-1", Summary: "Test a responsive workspace"}}
		m.dashboard.searches = []ytcli.SavedSearch{{Name: "All items", Query: "project: EX"}}
		m.dashboard.projects = []ytcli.Project{{ShortName: "EX", Name: "Example"}}
		m.width = shape.width
		m.height = shape.height
		m.dashboard.width = shape.width
		m.dashboard.height = shape.height - 5
		var lastHeight int
		for i := 0; i < 3; i++ {
			v := m.View()
			for _, label := range []string{"Work (1)", "Views (1)", "Projects (1)"} {
				if !strings.Contains(v, label) {
					t.Fatalf("%dx%d section %d: missing %q", shape.width, shape.height, i, label)
				}
			}
			height := lipgloss.Height(v)
			if height != shape.height {
				t.Fatalf("%dx%d section %d rendered %d rows", shape.width, shape.height, i, height)
			}
			if lastHeight != 0 && height != lastHeight {
				t.Fatalf("changing Home section shifted footer")
			}
			if count := strings.Count(stripAnsi(v), "Tab Sections"); count != 1 {
				t.Fatalf("%dx%d: expected one context footer, found %d", shape.width, shape.height, count)
			}
			lastHeight = height
			next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
			m = next.(AppModel)
		}
	}
}
