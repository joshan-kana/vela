package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestSavedSearchLongUnicodeNameFitsActualTerminalCells(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, width := range []int{45, 80, 120} {
		m := NewAppModel("")
		m.width, m.height = width, 24
		m.savedShow = true
		m.savedFilter = textinput.New()
		m.savedCursor = 1
		m.savedSearches = []ytcli.SavedSearch{{Name: strings.Repeat("中文", 24), Query: "project: A"}, {Name: "Other", Query: "project: B"}}
		if got := lipgloss.Width(m.renderSavedSearches()); got > width {
			t.Errorf("%d-cell terminal got %d-cell popup", width, got)
		}
	}
}

func TestTruncateStringUsesRenderedCellWidth(t *testing.T) {
	for _, text := range []string{"abcdefghijklmnopqrstuvwxyz", strings.Repeat("中文", 24), "a👨‍👩‍👧‍👦b", "Café 東京"} {
		for _, width := range []int{1, 2, 3, 10, 20} {
			if got := truncateString(text, width); lipgloss.Width(got) > width {
				t.Errorf("width %d, content %q: got %q (%d cells)", width, text, got, lipgloss.Width(got))
			}
		}
	}
}

func TestSavedSearchPointerTargetsStayAlignedWithWideNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		m := NewAppModel("")
		m.state = stateDashboard
		m.width, m.height = size[0], size[1]
		m.savedShow = true
		m.savedFilter = textinput.New()
		m.savedCursor = 1
		m.savedSearches = []ytcli.SavedSearch{
			{Name: strings.Repeat("中文", 24), Query: "project: A"},
			{Name: "Second", Query: "project: B"},
		}
		popup := m.renderSavedSearches()
		x, y := modalClickPosition(m.width, m.height, popup, renderedModalLabelRow(t, popup, "中文"))
		next, cmd := m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if m.savedCursor != 0 || !m.savedShow || cmd != nil {
			t.Fatalf("%dx%d click selected the wrong row or activated a search", size[0], size[1])
		}
	}
}
