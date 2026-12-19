package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestLinkPickerStaysInsideSmallAndLargeTerminals(t *testing.T) {
	for _, size := range [][2]int{{42, 13}, {52, 17}, {74, 23}, {130, 38}} {
		width, height := size[0], size[1]
		m := newDetailModel(nil, nil)
		m.width = width
		m.height = height
		m.loading = false
		m.issue = &ytcli.Issue{IDReadable: "DEMO-5", Summary: "Issue with a title"}
		m.updateViewportSizes()
		m.updateViewportContents()
		m.mode = modeLinkIssueSearch
		m.linkSearch.SetValue("5")
		for i := range 100 {
			m.linkTargets = append(m.linkTargets, ytcli.Issue{IDReadable: fmt.Sprintf("DEMO-%d", i+100), Summary: strings.Repeat("Long Unicode 例 name ", 4)})
		}
		view := m.View()
		if actual := lipgloss.Height(view); actual > height {
			t.Errorf("%dx%d: popup overflowed height %d", width, height, actual)
		}
		if actual := lipgloss.Width(view); actual > width {
			t.Errorf("%dx%d: popup overflowed width %d", width, height, actual)
		}
		if !strings.Contains(stripAnsi(view), "Esc Back") {
			t.Errorf("%dx%d: popup help was clipped: %q", width, height, stripAnsi(view))
		}
	}
}

func TestTrackTimeCanBeCompletedInCompactTerminal(t *testing.T) {
	for _, size := range [][2]int{{41, 13}, {76, 24}, {120, 36}} {
		m := newDetailModel(nil, nil)
		m.width, m.height = size[0], size[1]
		m.loading = false
		m.issue = &ytcli.Issue{IDReadable: "DEMO-5", Summary: "A task"}
		m.updateViewportSizes()
		m.updateViewportContents()
		m.mode = modeTrackTime
		m.trackTimeDateInput.SetValue("2026-01-23")
		m.trackTimeDurationInput.SetValue("1h")
		for focus := 0; focus < 4; focus++ {
			m.trackTimeActiveField = focus
			view := m.View()
			if got := lipgloss.Width(view); got > m.width {
				t.Errorf("%dx%d focus %d: width %d", m.width, m.height, focus, got)
			}
			if got := lipgloss.Height(view); got > m.height {
				t.Errorf("%dx%d focus %d: height %d", m.width, m.height, focus, got)
			}
			for _, label := range []string{"Date", "Time", "Work Type", "Comment", "Ctrl"} {
				if !strings.Contains(stripAnsi(view), label) {
					t.Errorf("%dx%d focus %d: missing %s; view: %q", m.width, m.height, focus, label, stripAnsi(view))
				}
			}
		}
		m.trackTimeTypes = []ytcli.WorkItemType{
			{ID: "6", Name: "Research"},
			{ID: "17", Name: "Planning"},
		}
		m.trackTimeActiveField = 2
		m.openWorkTypePicker()
		if !strings.Contains(stripAnsi(m.footerHelp()), "Choose work type") {
			t.Error("nested picker footer does not describe its current controls")
		}
		picker := m.View()
		if !strings.Contains(stripAnsi(picker), "Choose work type") {
			t.Errorf("%dx%d: nested work type picker is hidden behind compact dialog", size[0], size[1])
		}
		if got := lipgloss.Width(picker); got > m.width {
			t.Errorf("%dx%d: nested picker width %d", size[0], size[1], got)
		}
		if got := lipgloss.Height(picker); got > m.height {
			t.Errorf("%dx%d: nested picker height %d", size[0], size[1], got)
		}
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if next.trackTypePickerOpen || next.mode != modeTrackTime {
			t.Errorf("%dx%d: Esc escaped beyond nested picker", size[0], size[1])
		}
	}
}

func TestTrackTimeTerminalFrameNeverWraps(t *testing.T) {
	for _, size := range [][2]int{{42, 13}, {76, 26}, {102, 35}} {
		w, h := size[0], size[1]
		t.Setenv("HOME", t.TempDir())
		app := NewAppModel("")
		app.state = stateDetail
		app.stateData = "DEMO-5"
		app.detail.issueKey = "DEMO-5"
		app.detail.issue = &ytcli.Issue{IDReadable: "DEMO-5", Summary: "Example"}
		app.detail.loading = false
		next, _ := app.Update(tea.WindowSizeMsg{Width: w, Height: h})
		app = next.(AppModel)
		app.detail.updateViewportContents()
		app.detail.mode = modeTrackTime
		for focus := 0; focus < 4; focus++ {
			app.detail.trackTimeActiveField = focus
			// The terminal auto-wraps a row that reaches its final cell even
			// when the library reports that the geometry technically fits.
			if app.detail.width < 72 || app.detail.height < 26 {
				for index, line := range strings.Split(app.detail.View(), "\n") {
					if length := ansi.StringWidth(line); length >= app.detail.width {
						t.Errorf("%dx%d focus %d: compact view fills last column on row %d", w, h, focus, index)
					}
				}
			}
			result := app.View()
			if got := lipgloss.Height(result); got > h {
				t.Errorf("%dx%d focus %d: generated %d terminal rows", w, h, focus, got)
			}
			for index, line := range strings.Split(result, "\n") {
				if length := ansi.StringWidth(line); length > w {
					t.Errorf("%dx%d focus %d: line %d is %d cells wide: %q", w, h, focus, index, length, ansi.Strip(line))
				}
			}
		}
	}
}
