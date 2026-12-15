package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestInvalidQuickActionShortcutCannotSubmitWrongAction(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := &config.Config{
		Keybindings: map[string][]string{"dashboard-actions.open": {"x"}},
		Actions: config.ActionsMap{"default": {
			{Name: "Action X", Shortcut: "x", Commands: []config.ActionCommand{{Type: "comment", Value: "first"}}},
			{Name: "Action Y", Shortcut: "y", Commands: []config.ActionCommand{{Type: "comment", Value: "second"}}},
		}},
	}
	m := newDashboardModel(ytcli.NewClient(), cfg)
	m.loadingIssues, m.loadingProj, m.loadingSaved = false, false, false
	m.issues = []ytcli.Issue{{IDReadable: "DEMO-1"}}
	m.actionMode = true
	m.actionCursor = 1
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if cmd != nil || next.loadingText == "Running action..." || next.actionErr == nil {
		t.Fatal("a conflicting shortcut still dispatched an ambiguous write")
	}
	if !strings.Contains(next.actionErr.Error(), "dashboard-actions.open") {
		t.Fatalf("unsafe binding failed without an actionable error: %v", next.actionErr)
	}
}

func TestCombinedShortcutCollisionFailsClosedAtStartupAndOnReload(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Actions = config.ActionsMap{"default": {{
		Name: "Action X", Shortcut: "x",
		Commands: []config.ActionCommand{{Type: "comment", Value: "example"}},
	}}}
	cfg.Keybindings = map[string][]string{"dashboard-actions.open": {"x"}}
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("")
	if app.configurationError == "" || len(app.cfg.Actions) != 0 {
		t.Fatal("startup did not disable ambiguous quick actions")
	}

	cfg.Keybindings = map[string][]string{"dashboard-actions.open": {"ctrl+e"}}
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	app = NewAppModel("")
	if app.configurationError != "" || len(app.cfg.Actions) == 0 {
		t.Fatalf("valid configuration did not restore actions: %q", app.configurationError)
	}
	original := app.actionHint("dashboard-actions.open")
	next, _ := app.Update(bindingsReloadMsg{
		keys: map[string][]string{"dashboard-actions.open": {"x"}},
	})
	app = next.(AppModel)
	if app.configurationError == "" || app.actionHint("dashboard-actions.open") != original {
		t.Fatal("live reload replaced working keys with a conflicting shortcut")
	}
	next, _ = app.Update(bindingsReloadMsg{
		keys: map[string][]string{"dashboard-actions.open": {"ctrl+f"}},
	})
	app = next.(AppModel)
	if app.configurationError != "" || app.actionHint("dashboard-actions.open") != "Ctrl+F" {
		t.Fatal("corrected live remap did not take effect")
	}
}

func TestHelpWheelScrollDoesNotMoveUnderlyingQuickActionSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	app.state, app.width, app.height = stateDashboard, 80, 24
	app.cfg.Actions = config.ActionsMap{"default": {
		{Name: "Action X", Shortcut: "x", Commands: []config.ActionCommand{{Type: "comment", Value: "example"}}},
		{Name: "Action Y", Shortcut: "y", Commands: []config.ActionCommand{{Type: "comment", Value: "example"}}},
	}}
	app.dashboard.issues = []ytcli.Issue{{IDReadable: "DEMO-1"}}
	app.dashboard.loadingIssues = false
	app.dashboard.actionMode = true
	app.dashboard.actionCursor = 1
	app.openHelp()
	if len(app.filteredHelpEntries()) < 2 {
		t.Fatal("Help overlay did not offer enough scrollable actions")
	}
	next, _ := app.handleMouse(tea.MouseMsg{
		X: 40, Y: 12, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress,
	})
	app = next.(AppModel)
	if app.dashboard.actionCursor != 1 {
		t.Fatalf("Help mouse wheel changed the background action: help=%d action=%d",
			app.helpScroll, app.dashboard.actionCursor)
	}
	if app.helpScrollMax() > 0 && app.helpScroll == 0 {
		t.Fatal("scrollable Help ignored its own wheel")
	}
}
