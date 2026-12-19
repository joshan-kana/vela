package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/github"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func leftClick(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
}

func TestDashboardMouseSelectsAndOpensOnlyVisibleRows(t *testing.T) {
	cfg := &config.Config{}
	m := AppModel{state: stateDashboard, width: 120, height: 35, cfg: cfg, dashboard: newDashboardModel(nil, cfg)}
	m.dashboard.width = 116
	m.dashboard.height = 32
	m.dashboard.issues = []ytcli.Issue{{IDReadable: "EX-1"}, {IDReadable: "EX-2"}}
	y := mouseYForLabel(m.dashboard.View(), "EX-2")
	result, _ := m.handleMouse(leftClick(29, y))
	m = result.(AppModel)
	if m.dashboard.issueCursor != 1 {
		t.Fatalf("click did not select second row: %d", m.dashboard.issueCursor)
	}
	result, cmd := m.handleMouse(leftClick(29, y))
	if cmd == nil {
		t.Fatal("clicking selected row should navigate")
	}
	m = result.(AppModel)
	result, _ = m.handleMouse(leftClick(2, 34))
	if result.(AppModel).dashboard.issueCursor != 1 {
		t.Fatal("footer click changed underlying issue selection")
	}
}

func TestDetailTabClicksRespectKeyboardOwnership(t *testing.T) {
	cfg := &config.Config{}
	m := AppModel{state: stateDetail, width: 80, height: 24, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.width = 76
	m.detail.height = 21
	m.detail.issue = &ytcli.Issue{IDReadable: "EX-5"}
	m.detail.loading = false
	// Click the second tab after the compact issue heading.
	next, _ := m.handleMouse(leftClick(20, 4))
	if next.(AppModel).detail.activeViewport != 1 {
		t.Fatal("Activity tab click did not select its pane")
	}
	m = next.(AppModel)
	m.detail.openFieldInspector()
	next, _ = m.handleMouse(leftClick(8, 4))
	if next.(AppModel).detail.mode != modeFieldList || next.(AppModel).detail.activeViewport != 1 {
		t.Fatal("underlying issue received a modal click")
	}
}

func TestGitHubMouseUsesVisibleTabsWithoutMutatingReview(t *testing.T) {
	m := AppModel{state: stateGitHub, width: 80, height: 24, cfg: &config.Config{}}
	m.github = newGithubModel()
	m.github.width = 76
	m.github.height = 21
	m.github.ref = github.Ref{Owner: "fixture", Repo: "source", Number: 6}
	m.github.pull = &github.Pull{State: "open"}
	next, _ := m.handleMouse(leftClick(21, 2))
	if next.(AppModel).github.pane != reviewFiles {
		t.Fatal("Files tab click did not open Files pane")
	}
	m = next.(AppModel)
	m.github.confirm = "merge"
	next, _ = m.handleMouse(leftClick(3, 2))
	if next.(AppModel).github.pane != reviewFiles {
		t.Fatal("click escaped GitHub confirmation")
	}
}

func TestMouseSelectsGitHubReviewRowsWithoutChangingHiddenRecords(t *testing.T) {
	m := AppModel{state: stateGitHub, width: 80, height: 24, cfg: &config.Config{}}
	m.github = newGithubModel()
	m.github.width, m.github.height = 76, 21
	m.github.ref = github.Ref{Owner: "fixture", Repo: "source", Number: 6}
	m.github.pull = &github.Pull{State: "open"}
	m.github.pane = reviewFiles
	m.github.files = []github.File{{Filename: "one.go", Patch: "@@ -1 +1 @@\n-old\n+new"}, {Filename: "two.go", Patch: "@@ -2 +2 @@\n-before\n+after"}}
	m.github.loaded["files"] = true
	next, _ := m.handleMouse(leftClick(12, 6))
	m = next.(AppModel)
	if m.github.selected != 1 || m.github.inDiff {
		t.Fatalf("click did not select the second visible file: selected=%d inDiff=%t", m.github.selected, m.github.inDiff)
	}
	next, _ = m.handleMouse(leftClick(12, 6))
	m = next.(AppModel)
	if !m.github.inDiff || m.github.fileIndex != 1 {
		t.Fatalf("clicking selected file did not open its diff: selected=%d file=%d", m.github.selected, m.github.fileIndex)
	}
	next, _ = m.handleMouse(leftClick(12, 22))
	if next.(AppModel).github.fileIndex != 1 {
		t.Fatal("click beyond loaded content changed the selected review file")
	}
}

func mouseYForLabel(view, label string) int {
	for index, line := range strings.Split(stripAnsi(view), "\n") {
		if strings.Contains(line, label) {
			return index
		}
	}
	return -1
}

func TestMouseProjectsSelectAndNavigateUsingRenderedRows(t *testing.T) {
	cfg := &config.Config{}
	m := AppModel{state: stateProjects, width: 80, height: 24, cfg: cfg}
	m.projects = newProjectsModel(nil)
	m.projects.width, m.projects.height = 76, 21
	m.projects.loading = false
	m.projects.projects = []ytcli.Project{{ID: "alpha", ShortName: "FIRST", Name: "First"}, {ID: "beta", ShortName: "SECOND", Name: "Second"}}
	m.projects.rebuildRows()
	y := mouseYForLabel(m.projects.View(), "SECOND")
	if y < 0 {
		t.Fatal("test row wasn't rendered")
	}
	result, _ := m.handleMouse(leftClick(6, y))
	m = result.(AppModel)
	if m.projects.table.Cursor() != 1 {
		t.Fatalf("clicked the wrong project: cursor=%d", m.projects.table.Cursor())
	}
	_, cmd := m.handleMouse(leftClick(6, y))
	if cmd == nil {
		t.Fatal("second click did not open the selected project")
	}
	msg := cmd()
	if target, ok := msg.(pushStateMsg); !ok || target.state != stateIssues || target.data != "SECOND" {
		t.Fatalf("opened wrong project: %#v", msg)
	}
}

func TestMouseIssueListSelectAndOpenOnlyRenderedIssue(t *testing.T) {
	cfg := &config.Config{Fields: []string{"ID", "Summary"}, PageSize: 20, MaxIssues: 100}
	m := AppModel{state: stateIssues, width: 80, height: 24, cfg: cfg}
	m.issues = newIssuesModel(nil, cfg)
	m.issues.width, m.issues.height = 76, 21
	m.issues.loading = false
	m.issues.issues = []ytcli.Issue{{IDReadable: "CASE-101", Summary: "First"}, {IDReadable: "CASE-202", Summary: "Second"}}
	m.issues.updateTableColumns()
	m.issues.updateTableRows()
	y := mouseYForLabel(m.issues.View(), "CASE-202")
	if y < 0 {
		t.Fatal("test issue wasn't rendered")
	}
	result, _ := m.handleMouse(leftClick(6, y))
	m = result.(AppModel)
	if m.issues.table.Cursor() != 1 {
		t.Fatalf("clicked the wrong issue: cursor=%d", m.issues.table.Cursor())
	}
	_, cmd := m.handleMouse(leftClick(6, y))
	if cmd == nil {
		t.Fatal("second click did not open selected issue")
	}
	msg := cmd()
	if target, ok := msg.(pushStateMsg); !ok || target.state != stateDetail || target.data != "CASE-202" {
		t.Fatalf("opened wrong issue: %#v", msg)
	}
}

func TestCompactDashboardMouseUsesVisibleIssueRows(t *testing.T) {
	cfg := &config.Config{}
	m := AppModel{state: stateDashboard, width: 45, height: 16, cfg: cfg, dashboard: newDashboardModel(nil, cfg)}
	m.dashboard.width, m.dashboard.height = 41, 13
	m.dashboard.issues = []ytcli.Issue{{IDReadable: "FIRST-1", Summary: "First"}, {IDReadable: "SECOND-2", Summary: "Second"}}
	y := mouseYForLabel(m.dashboard.View(), "SECOND-2")
	if y < 0 {
		t.Fatal("second issue is not visible")
	}
	next, _ := m.handleMouse(leftClick(9, y))
	if next.(AppModel).dashboard.issueCursor != 1 {
		t.Fatalf("click did not select compact issue: %d", next.(AppModel).dashboard.issueCursor)
	}
	_, cmd := next.(AppModel).handleMouse(leftClick(9, y))
	if cmd == nil {
		t.Fatal("second click did not open compact issue")
	}
	if msg, ok := cmd().(pushStateMsg); !ok || msg.data != "SECOND-2" {
		t.Fatalf("incorrect compact navigation: %#v", msg)
	}
}

func TestPointerWheelWorksWithRemappedOrDisabledNavigation(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"navigation.down": {}, "navigation.up": {"ctrl+w"}}}
	m := AppModel{state: stateDashboard, width: 80, height: 24, cfg: cfg, dashboard: newDashboardModel(nil, cfg)}
	m.dashboard.width, m.dashboard.height = 76, 21
	m.dashboard.issues = []ytcli.Issue{{IDReadable: "CASE-1"}, {IDReadable: "CASE-2"}}
	next, _ := m.handleMouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress, X: 10, Y: 10})
	if next.(AppModel).dashboard.issueCursor != 1 {
		t.Fatalf("wheel unexpectedly uses disabled keyboard binding: cursor=%d", next.(AppModel).dashboard.issueCursor)
	}
	m = next.(AppModel)
	m.helpShow = true
	m.helpScroll = 2
	next, _ = m.handleMouse(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress, X: 10, Y: 10})
	if next.(AppModel).helpScroll != 0 || next.(AppModel).dashboard.issueCursor != 1 {
		t.Fatal("wheel leaked from Help into dashboard")
	}
}

func TestWelcomePointerFocusAndSavedServerSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}} {
		app := NewAppModel("")
		updated, _ := app.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app = updated.(AppModel)
		if app.state != stateWelcome {
			t.Fatal("welcome is not visible")
		}
		find := func(label string) (int, int) {
			t.Helper()
			for row, line := range strings.Split(stripAnsi(app.View()), "\n") {
				if at := strings.Index(line, label); at >= 0 {
					return row, at
				}
			}
			t.Fatalf("%dx%d welcome omitted %s", size[0], size[1], label)
			return 0, 0
		}
		y, x := find("API Token:")
		updated, _ = app.handleMouse(leftClick(x+2, y))
		app = updated.(AppModel)
		if app.welcome.focusIndex != 1 {
			t.Fatal("clicking the token field did not focus it")
		}
		y, x = find("Base URL:")
		updated, _ = app.handleMouse(leftClick(x+2, y))
		app = updated.(AppModel)
		if app.welcome.focusIndex != 0 {
			t.Fatal("clicking the URL field did not return focus")
		}
		loginHint := "[Enter] Login"
		if size[0] >= 80 && size[1] >= 24 {
			loginHint = "[Enter] Save & Login"
		}
		y, x = find(loginHint)
		updated, command := app.handleMouse(leftClick(x+2, y))
		app = updated.(AppModel)
		if command != nil || app.welcome.err == nil {
			t.Fatal("clicking Login without credentials bypassed form validation")
		}
	}

	app := NewAppModel("")
	updated, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	app = updated.(AppModel)
	app.welcome.servers = []config.ServerConfig{{Name: "FIRST", URL: "https://first.example.test"}, {Name: "SECOND", URL: "https://second.example.test"}}
	app.welcome.selectingServer = true
	app.welcome.configErr = fmt.Errorf("invalid action")
	y, x := -1, -1
	for row, line := range strings.Split(stripAnsi(app.View()), "\n") {
		if at := strings.Index(line, "SECOND"); at >= 0 {
			y, x = row, at
			break
		}
	}
	if y < 0 {
		t.Fatal("second server not visible with configuration warning")
	}
	updated, command := app.handleMouse(leftClick(x, y))
	app = updated.(AppModel)
	if app.welcome.selectedServerIndex != 1 || command != nil {
		t.Fatal("clicking another server must select it without connecting")
	}
	updated, command = app.handleMouse(leftClick(x, y))
	app = updated.(AppModel)
	if !app.welcome.checking || command == nil {
		t.Fatal("clicking the selected server did not trigger the existing authentication path")
	}
}

func TestWelcomeServerPickerScrollWheel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	app.width, app.height = 80, 24
	app.welcome.width, app.welcome.height = 80, 24
	app.welcome.selectingServer = true
	app.welcome.servers = []config.ServerConfig{{Name: "One"}, {Name: "Two"}, {Name: "Three"}, {Name: "Four"}}
	next, _ := app.handleMouse(tea.MouseMsg{X: 20, Y: 12, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if next.(AppModel).welcome.selectedServerIndex != 3 {
		t.Fatal("mouse wheel did not scroll saved server selection")
	}
}

func TestWelcomeLoginClickOnlyActivatesRenderedControl(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		app := NewAppModel("")
		next, _ := app.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app = next.(AppModel)
		app.welcome.checking = false
		app.welcome.selectingServer = false
		app.welcome.urlInput.SetValue("https://fixture.example.test")
		app.welcome.tokenInput.SetValue("fixture-token")
		label := "[Enter] Save & Login"
		if size[0] < 80 || size[1] < 24 {
			label = "[Enter] Login"
		}
		y, start := -1, -1
		for row, line := range strings.Split(stripAnsi(app.View()), "\n") {
			if index := strings.Index(line, label); index >= 0 {
				y, start = row, lipgloss.Width(line[:index])
				break
			}
		}
		if y < 0 {
			t.Fatalf("%dx%d login control not visible", size[0], size[1])
		}
		// A click on the same row but outside the label must never submit.
		for _, x := range []int{2, size[0] - 3} {
			if x >= start && x < start+lipgloss.Width(label) {
				continue
			}
			updated, cmd := app.handleMouse(leftClick(x, y))
			app = updated.(AppModel)
			if cmd != nil || app.welcome.checking || app.welcome.err != nil {
				t.Fatalf("%dx%d blank click at x=%d caused login", size[0], size[1], x)
			}
		}
		updated, cmd := app.handleMouse(leftClick(start+2, y))
		app = updated.(AppModel)
		if cmd == nil || !app.welcome.checking {
			t.Fatalf("%dx%d click on login control did not submit", size[0], size[1])
		}
	}
}
