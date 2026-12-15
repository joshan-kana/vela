package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func quickModalClick(t *testing.T, m AppModel, target string) (AppModel, tea.Cmd) {
	t.Helper()
	popup := m.renderQuickRecovery()
	rows := strings.Split(stripAnsi(popup), "\n")
	index := -1
	for i, line := range rows {
		if strings.Contains(line, target) {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("no %q pointer target in recovery popup: %q", target, stripAnsi(popup))
	}
	left := max(0, (m.width-lipgloss.Width(popup))/2)
	top := max(0, (m.height-lipgloss.Height(popup))/2)
	next, cmd := m.handleMouse(leftClick(left+8, top+index))
	return next.(AppModel), cmd
}

func TestQuickRecoveryPointerSelectionAndConfirmation(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "test")
	checkpoint := quickActionAttempt{Version: 1, Name: "Sample",
		Commands: []config.ActionCommand{{Type: "comment", Value: "first"}}, Unknown: true}
	if err := writeQuickAction(client, "CASE-9", &checkpoint); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		app := NewAppModel("")
		app.width, app.height = size[0], size[1]
		app.state = stateIssues
		app.client = client
		app.cfg = &config.Config{Keybindings: map[string][]string{"quick-recovery.applied": {"alt+a"}}}
		app.quickRecovery = &quickRecoveryState{issue: "CASE-9", attempt: checkpoint}
		view := app.View()
		if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
			t.Fatalf("%dx%d recovery overflows %dx%d", size[0], size[1], lipgloss.Width(view), lipgloss.Height(view))
		}
		if !strings.Contains(stripAnsi(view), "Alt+A Verified applied: skip") {
			t.Fatalf("pointer action label uses stale key in %dx%d view", size[0], size[1])
		}
		next, _ := quickModalClick(t, app, "Verified applied: skip")
		if next.quickRecovery == nil || next.quickRecovery.decision != "applied" {
			t.Fatalf("%dx%d pointer cannot select a remapped recovery action", size[0], size[1])
		}
		next, cmd := quickModalClick(t, next, " Confirm")
		if cmd == nil || !next.quickRecovery.busy {
			t.Fatalf("%dx%d pointer confirmation did not dispatch recover", size[0], size[1])
		}
		if result := cmd().(quickRecoveryFinishedMsg); result.err != nil {
			t.Fatal(result.err)
		}
		if _, exists, err := readQuickAction(client, "CASE-9"); err != nil || exists {
			t.Fatalf("verified successful step not cleared: %t %v", exists, err)
		}
		checkpoint.revision = ""
		if err := writeQuickAction(client, "CASE-9", &checkpoint); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSortPointerSaveUsesSamePersistedPreferencesAsKeyboard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}} {
		cfg, err := config.LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		cfg.SortColumn, cfg.SortDirection = "Summary", "asc"
		app := AppModel{width: size[0], height: size[1], state: stateIssues, cfg: cfg}
		app.issues = newIssuesModel(nil, cfg)
		app.issues.width = size[0] - 4
		app.issues.height = size[1] - 3
		app.issues.loading = false
		app.issues.sortMode = true
		app.issues.tempSortCol = "Summary"
		app.issues.tempSortDir = "asc"
		next, _ := app.handleMouse(sortControlClick(t, app, "○ Descending"))
		app = next.(AppModel)
		if app.issues.tempSortDir != "desc" {
			t.Fatal("click did not choose descending")
		}
		next, _ = app.handleMouse(sortControlClick(t, app, " Save"))
		app = next.(AppModel)
		if app.issues.sortMode || cfg.SortDirection != "desc" {
			t.Fatalf("%dx%d pointer did not persist sort: %q", size[0], size[1], cfg.SortDirection)
		}
	}
}
