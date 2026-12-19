package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestApplicationFrameAndPaletteFitTerminal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{42, 13}, {55, 18}, {82, 25}, {125, 36}} {
		m := NewAppModel("")
		m.state = stateDetail
		m.stateData = "EX-1"
		m.detail.issue = &ytcli.Issue{IDReadable: "EX-1", Summary: "Example", Description: "A concise description"}
		m.detail.issueKey = "EX-1"
		m.detail.loading = false
		next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = next.(AppModel)
		view := m.View()
		if width, height := lipgloss.Width(view), lipgloss.Height(view); width > size[0] || height > size[1] {
			t.Errorf("%dx%d app overflow: %dx%d", size[0], size[1], width, height)
		}
		if strings.Contains(view, "◆ YouTrack ◆") {
			t.Error("decorative app banner remains in content")
		}
		footer := strings.Split(view, "\n")
		if len(footer) < 3 || !strings.Contains(stripAnsi(footer[len(footer)-3]), "Esc Back") {
			t.Errorf("%dx%d footer is not anchored above the status bar: tail %q", size[0], size[1], footer[max(0, len(footer)-6):])
		}
		m.paletteShow = true
		m.paletteKind = paletteCommands
		popup := m.renderPalette()
		if width, height := lipgloss.Width(popup), lipgloss.Height(popup); width > size[0] || height > size[1]-1 {
			t.Errorf("%dx%d action palette overflow: %dx%d", size[0], size[1], width, height)
		}
		full := m.View()
		if width, height := lipgloss.Width(full), lipgloss.Height(full); width > size[0] || height > size[1] {
			t.Errorf("%dx%d overlay overflow: %dx%d", size[0], size[1], width, height)
		}
		if !strings.Contains(stripAnsi(full), "Esc Back") &&
			!strings.Contains(stripAnsi(full), "Esc Close") {
			t.Errorf("%dx%d popup lost its close affordance", size[0], size[1])
		}
		if strings.Contains(m.footerHelp(), "Esc Back") {
			t.Errorf("%dx%d palette exposed unrelated background footer shortcuts", size[0], size[1])
		}
	}
}
