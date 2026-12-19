package ui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestCompactStatusBarDoesNotWrapWhenRouteAndStatusAreLong(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.width = 45
	m.height = 16
	m.state = stateIssues
	m.stateData = "extremely-long-project-identifier-with-enough-text-to-truncate"
	m.status = "Keybindings updated"
	view := m.View()
	if lipgloss.Height(view) > m.height {
		t.Fatalf("status wrapped a compact terminal into %d rows, expected %d", lipgloss.Height(view), m.height)
	}
	for i, row := range strings.Split(view, "\n") {
		if cells := ansi.StringWidth(row); cells > m.width {
			t.Errorf("row %d is %d cells wide, terminal width %d", i, cells, m.width)
		}
	}
}

func TestDashboardFooterKeepsCompleteHelpHintAtCompactAndWideSizes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, width := range []int{45, 80, 120} {
		m := NewAppModel("")
		m.width = width
		m.height = 36
		m.state = stateDashboard
		m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
		hint := m.actionHint("global.help") + " Help"
		view := stripAnsi(m.View())
		if !strings.Contains(view, hint) {
			t.Errorf("width %d clipped contextual help hint %q in rendered view", width, hint)
		}
	}
}
