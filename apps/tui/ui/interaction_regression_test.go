package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestLoginRestoresSizesToRecreatedScreenModels(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		m := NewAppModel("")
		next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = next.(AppModel)
		m.client.SetCredentials("https://example.youtrack.cloud", "dummy")
		next, _ = m.Update(switchStateMsg{state: stateDashboard})
		m = next.(AppModel)
		width, height := max(12, size[0]-4), max(3, size[1]-3)
		if m.dashboard.width != width || m.dashboard.height != height ||
			m.projects.width != width || m.boards.width != width ||
			m.issues.width != width || m.detail.width != width ||
			m.form.width != width || m.articles.width != width {
			t.Fatalf("%dx%d login recreated child models without terminal dimensions", size[0], size[1])
		}
	}
}

func TestFailedDashboardActionKeepsWorkspaceAndRecovery(t *testing.T) {
	m := newDashboardModel(ytcli.NewClient(), &config.Config{})
	m.width, m.height = 95, 30
	m.issues = []ytcli.Issue{{IDReadable: "DEMO-1", Summary: "Existing issue"}}
	m.projects = []ytcli.Project{{ShortName: "DEMO", Name: "Demo"}}
	m.loadingIssues, m.loadingProj, m.loadingSaved = true, true, false
	m.loadingText = "Running action..."
	next, _ := m.Update(dashboardActionFinishedMsg{generation: m.generation, issue: "DEMO-1", err: errors.New("server rejected update")})
	if next.err != nil || next.actionErr == nil || next.loadingIssues || next.loadingProj {
		t.Fatal("failed action affected workspace loading/error state")
	}
	view := stripAnsi(next.View())
	if !strings.Contains(view, "Existing issue") || !strings.Contains(view, "Quick action failed for DEMO-1: server rejected update") ||
		strings.Contains(view, "Could not load your workspace") {
		t.Fatalf("failed action replaced the working dashboard: %s", view)
	}
}

func TestSearchableHelpPreservesItsOwnerAndBindings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.width, m.height = 95, 30
	m.state = stateDetail
	m.detail.issue = &ytcli.Issue{IDReadable: "DEMO-1"}
	m.detail.loading = false
	m.cfg.Keybindings = map[string][]string{
		"global.help":   {"ctrl+y"},
		"detail.assign": {"z"},
	}
	m.openHelp()
	if !strings.Contains(stripAnsi(m.renderHelpPopup()), "Filter shortcuts") ||
		!strings.Contains(stripAnsi(m.renderHelpPopup()), "Ctrl+Y Close") {
		t.Fatal("Help did not advertise filtering and effective close binding")
	}
	if !strings.Contains(m.actionHints("navigation.previousSection"), "Shift+Tab") ||
		!strings.Contains(m.actionHints("navigation.up"), "k") {
		t.Fatal("full Help does not have alternate navigation bindings")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(AppModel)
	if !m.helpSearching {
		t.Fatal("/ did not focus Help filtering")
	}
	for _, ch := range "assign" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		m = next.(AppModel)
	}
	if m.helpFilter.Value() != "assign" {
		t.Fatal("search input lost typed text")
	}
	filtered := m.filteredHelpEntries()
	if len(filtered) != 1 || filtered[0].meaning != "Assign" || filtered[0].key != "z" {
		t.Fatalf("Help filtering ignored current action or remapped key: %v", filtered)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if !m.helpShow || m.helpSearching || m.helpFilter.Value() != "assign" {
		t.Fatal("first Escape did not return to filtered Help browsing")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || m.detail.mode != modeNormal {
		t.Fatal("second Escape leaked into the issue view")
	}
	m.openHelp()
	if m.helpFilter.Value() != "" {
		t.Fatal("Help reused an old filter across openings")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	if next.(AppModel).helpShow {
		t.Fatal("rebound Help key did not dismiss Help")
	}
}

func TestJumpResultsHavePairedTabNavigationWithoutStealingText(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state, m.width, m.height = stateDashboard, 90, 28
	m.savedSearches = []ytcli.SavedSearch{{Name: "Sample View", Query: "for: me"}, {Name: "Recent", Query: "#Unresolved"}}
	m.openPalette(paletteJump)
	if len(m.paletteItems()) < 2 {
		t.Fatal("Jump palette lacks enough choices to test navigation")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(AppModel)
	if m.paletteCursor != 1 {
		t.Fatal("Tab did not advance")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	m = next.(AppModel)
	if m.paletteCursor != 0 {
		t.Fatal("Shift+Tab did not reverse Tab")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(AppModel)
	if m.paletteInput.Value() != "j" {
		t.Fatal("Vim navigation stole typing from a searchable picker")
	}
}

func TestHomePreviewOnlyAdvertisesConfiguredQuickActions(t *testing.T) {
	m := newDashboardModel(nil, &config.Config{})
	m.active = panelIssues
	m.issues = []ytcli.Issue{{IDReadable: "DEMO-1", Summary: "Work"}}
	if strings.Contains(stripAnsi(strings.Join(m.previewLines(60), "\n")), "Space Actions") {
		t.Fatal("Home advertises an action menu that does not exist")
	}
	m.cfg.Actions = config.ActionsMap{"default": {{Name: "Review", Shortcut: "z", Commands: []config.ActionCommand{{Type: "comment", Value: "test"}}}}}
	if !strings.Contains(stripAnsi(strings.Join(m.previewLines(60), "\n")), "Space Actions") {
		t.Fatal("Home hid available quick actions")
	}
}

func TestHomeQuickActionMenuIsVisibleAndMouseActivatesSemanticAction(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := &config.Config{
		Keybindings: map[string][]string{"dashboard-actions.open": {"ctrl+e"}},
		Actions: config.ActionsMap{"default": {
			{Name: "First action", Shortcut: "z", Commands: []config.ActionCommand{{Type: "comment", Value: "first"}}},
			{Name: "Second action", Shortcut: "x", Commands: []config.ActionCommand{{Type: "comment", Value: "second"}}},
		}},
	}
	client := ytcli.NewClient()
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		app := NewAppModel("")
		app.state, app.width, app.height, app.cfg, app.client = stateDashboard, size[0], size[1], cfg, client
		app.dashboard = newDashboardModel(client, cfg)
		app.resizeChildModels()
		app.dashboard.loadingIssues = false
		app.dashboard.loadingProj = false
		app.dashboard.loadingSaved = false
		app.dashboard.issues = []ytcli.Issue{{IDReadable: "DEMO-1", Summary: "Example"}}
		app.dashboard.actionMode = true
		view := stripAnsi(app.View())
		if !strings.Contains(view, "Available actions") ||
			!strings.Contains(view, "First action") || !strings.Contains(view, "Second action") {
			t.Fatalf("%dx%d action menu was clipped: %s", size[0], size[1], view)
		}
		if strings.Contains(app.footerHelp(), "Sections") {
			t.Fatalf("%dx%d action menu leaked background footer", size[0], size[1])
		}
		if width, height := lipgloss.Width(app.View()), lipgloss.Height(app.View()); width > size[0] || height > size[1] {
			t.Fatalf("%dx%d action menu overflowed: %dx%d", size[0], size[1], width, height)
		}
		if size[0] == 45 {
			continue
		}
		popup := app.dashboard.actionPopup()
		x := 2 + max(0, (app.dashboard.width-lipgloss.Width(popup))/2) + 4
		y := max(0, (app.dashboard.height-lipgloss.Height(popup))/2) + 5
		next, cmd := app.handleMouse(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = next.(AppModel)
		if cmd != nil || app.dashboard.actionCursor != 1 {
			t.Fatalf("%dx%d first click did not select second action", size[0], size[1])
		}
		next, cmd = app.handleMouse(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = next.(AppModel)
		if cmd == nil || app.dashboard.loadingText != "Running action..." {
			t.Fatalf("%dx%d second click did not start selected action", size[0], size[1])
		}
	}
}

func TestJumpPaletteHintsFitAndReflectActualTabBindings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDashboard
	m.openPalette(paletteJump)
	for _, size := range [][2]int{{42, 13}, {55, 18}, {82, 25}, {125, 36}} {
		m.width, m.height = size[0], size[1]
		popup := stripAnsi(m.renderPalette())
		if w, h := lipgloss.Width(m.renderPalette()), lipgloss.Height(m.renderPalette()); w > size[0] || h > size[1] {
			t.Fatalf("%dx%d palette overflowed: %dx%d", size[0], size[1], w, h)
		}
		if !strings.Contains(popup, "Esc Back") {
			t.Fatalf("%dx%d palette lost closing hint: %q", size[0], size[1], popup)
		}
		if size[0] >= 82 && !strings.Contains(popup, "Tab/Shift+Tab Next/Prev") {
			t.Fatalf("%dx%d palette omitted paired result navigation: %q", size[0], size[1], popup)
		}
	}
	m.cfg.Keybindings = map[string][]string{
		"picker.previous": {"ctrl+p"},
		"picker.tab":      {},
		"picker.open":     {"ctrl+e"},
		"picker.cancel":   {"ctrl+t"},
	}
	m.width, m.height = 125, 36
	popup := stripAnsi(m.renderPalette())
	if strings.Contains(popup, "Shift+Tab") || strings.Contains(popup, "Tab Next") ||
		!strings.Contains(popup, "Ctrl+E Open") || !strings.Contains(popup, "Ctrl+T Back") {
		t.Fatalf("palette advertised released keys after remapping: %q", popup)
	}
}

func TestHelpFilterIsPointerAccessibleAndPreservesParentFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.width, m.height = 94, 31
	m.detail.mode = modeFieldList
	m.openHelp()
	popup := m.renderHelpPopup()
	top := max(0, (m.height-lipgloss.Height(popup))/2)
	var clickRow int = -1
	for row, line := range strings.Split(stripAnsi(popup), "\n") {
		if strings.Contains(line, "/ Filter shortcuts") {
			clickRow = top + row
			break
		}
	}
	if clickRow < 0 {
		t.Fatal("Help filter affordance not displayed")
	}
	next, _ := m.handleMouse(tea.MouseMsg{
		X: m.width / 2, Y: clickRow, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
	})
	m = next.(AppModel)
	if !m.helpSearching || !m.helpFilter.Focused() {
		t.Fatal("clicking the Help filter prompt did not focus its input")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("assign")})
	m = next.(AppModel)
	if m.helpFilter.Value() != "assign" {
		t.Fatal("pointer-focused Help filter did not accept typing")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || m.detail.mode != modeFieldList {
		t.Fatal("closing pointer-opened Help lost parent field editor")
	}
}

func TestDashboardActionMenuScrollableAndNeverDispatchesWrongPointerAction(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {100, 31}} {
		// Use keys that are valid in a real user configuration.
		keys := config.QuickActionShortcutKeys()
		actions := make([]config.ActionConfig, 25)
		for i := range actions {
			actions[i] = config.ActionConfig{
				Name:     fmt.Sprintf("Action %02d", i+1),
				Shortcut: keys[i],
				Commands: []config.ActionCommand{{Type: "comment", Value: fmt.Sprintf("ACTION %02d", i+1)}},
			}
		}
		actions[0].Name = "First action has an extremely long label that would otherwise wrap into several rendered rows and break hit testing"
		cfg := &config.Config{Actions: config.ActionsMap{"default": actions}}
		if err := config.ValidateActions(cfg.Actions); err != nil {
			t.Fatal(err)
		}
		client := ytcli.NewClient()
		app := NewAppModel("")
		app.state, app.width, app.height, app.cfg, app.client = stateDashboard, size[0], size[1], cfg, client
		app.dashboard = newDashboardModel(client, cfg)
		app.resizeChildModels()
		app.dashboard.loadingIssues, app.dashboard.loadingProj, app.dashboard.loadingSaved = false, false, false
		app.dashboard.issues = []ytcli.Issue{{IDReadable: "DEMO-1", Summary: "Review issue"}}
		app.dashboard.actionMode = true
		first := stripAnsi(app.View())
		if !strings.Contains(first, "Available actions") ||
			!strings.Contains(first, "Close") || strings.Contains(first, "Action 25") {
			t.Fatalf("%dx%d initial viewport not bounded or lacking close hint: %s", size[0], size[1], first)
		}
		if lipgloss.Height(app.dashboard.actionPopup()) > app.dashboard.height {
			t.Fatalf("%dx%d popup taller than its own allotted terminal region", size[0], size[1])
		}
		for i := 0; i < 24; i++ {
			next, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
			app = next.(AppModel)
		}
		last := stripAnsi(app.View())
		if app.dashboard.actionCursor != 24 || !strings.Contains(last, "Action 25") || !strings.Contains(last, "Close") {
			t.Fatalf("%dx%d selected last item was not in scrolling viewport: %s", size[0], size[1], last)
		}
		if app.dashboard.visibleActionStart() == 0 {
			t.Fatal("action viewport never scrolled")
		}
		// Return to the first two entries, with first item selected.
		app.dashboard.actionCursor, app.dashboard.actionScroll = 0, 0
		menu := app.dashboard.actionMenu()
		top := max(0, (app.dashboard.height-lipgloss.Height(menu.popup))/2)
		left := 2 + max(0, (app.dashboard.width-lipgloss.Width(menu.popup))/2) + 5
		// Click a logical row belonging to the first action, which is forced
		// to exactly one display row even when the label is very long.
		rowStart := selectedPopupRowStart(menu.popup, app.dashboard.actionCursor, menu.first)
		if rowStart < 0 {
			t.Fatal("selected action row could not be located in rendered popup")
		}
		y := top + rowStart
		app.dashboard.actionCursor = 1
		next, cmd := app.handleMouse(tea.MouseMsg{X: left, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = next.(AppModel)
		if cmd != nil || app.dashboard.actionCursor != 0 {
			t.Fatalf("%dx%d first click on long action did not select it safely", size[0], size[1])
		}
		next, cmd = app.handleMouse(tea.MouseMsg{X: left, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = next.(AppModel)
		if cmd == nil || app.dashboard.loadingText != "Running action..." || app.dashboard.actionIssue != "DEMO-1" {
			t.Fatalf("%dx%d second click did not activate the visually selected action", size[0], size[1])
		}
		next, cmd = app.handleMouse(tea.MouseMsg{X: left, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = next.(AppModel)
		if cmd != nil {
			t.Fatalf("%dx%d a repeated click submitted while an action was already running", size[0], size[1])
		}
	}
}

func TestDashboardActionErrorsRemainBoundToOriginatingIssue(t *testing.T) {
	cfg := &config.Config{}
	model := newDashboardModel(ytcli.NewClient(), cfg)
	model.width, model.height = 100, 31
	model.loadingIssues, model.loadingProj, model.loadingSaved = false, false, false
	model.issues = []ytcli.Issue{
		{IDReadable: "DEMO-1", Summary: "First"},
		{IDReadable: "DEMO-2", Summary: "Second"},
	}
	next, _ := model.Update(dashboardActionFinishedMsg{
		generation: model.generation, issue: "DEMO-1", err: errors.New("server rejected update"),
	})
	model = next
	if !strings.Contains(stripAnsi(model.View()), "failed for DEMO-1") {
		t.Fatal("error on original issue not visible")
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = next
	if model.issueCursor != 1 || strings.Contains(stripAnsi(model.View()), "Quick action failed") {
		t.Fatal("action error or recovery hint was attributed to a different issue")
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyUp})
	model = next
	if model.issueCursor != 0 || !strings.Contains(stripAnsi(model.View()), "failed for DEMO-1") {
		t.Fatal("returning to the originating issue lost the failure context")
	}
}

func TestRecoveredQuickActionClearsOnlyMatchingError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDashboard
	app.dashboard.actionIssue = "DEMO-1"
	app.dashboard.actionErr = errors.New("server rejected update")

	next, _ := app.Update(quickRecoveryFinishedMsg{issue: "DEMO-2", decision: "discard"})
	app = next.(AppModel)
	if app.dashboard.actionErr == nil || app.dashboard.actionIssue != "DEMO-1" {
		t.Fatal("recovery on unrelated issue erased the original failure")
	}

	next, _ = app.Update(quickRecoveryFinishedMsg{issue: "DEMO-1", decision: "discard"})
	app = next.(AppModel)
	if app.dashboard.actionErr != nil || app.dashboard.actionIssue != "" {
		t.Fatal("completed recovery left a stale issue failure in Home")
	}
}

func TestDashboardActionMenuMouseWheelScrollsOnlyItsOwnSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	actions := make([]config.ActionConfig, 25)
	for i, key := range config.QuickActionShortcutKeys()[:len(actions)] {
		actions[i] = config.ActionConfig{
			Name:     fmt.Sprintf("Menu entry %02d", i),
			Shortcut: key,
			Commands: []config.ActionCommand{{Type: "comment", Value: "synthetic"}},
		}
	}
	cfg := &config.Config{Actions: config.ActionsMap{"default": actions}}
	client := ytcli.NewClient()
	app := NewAppModel("")
	app.state, app.width, app.height, app.cfg, app.client = stateDashboard, 45, 16, cfg, client
	app.dashboard = newDashboardModel(client, cfg)
	app.resizeChildModels()
	app.dashboard.loadingIssues, app.dashboard.loadingProj, app.dashboard.loadingSaved = false, false, false
	app.dashboard.issues = []ytcli.Issue{{IDReadable: "DEMO-1"}}
	app.dashboard.actionMode = true
	next, _ := app.handleMouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Y: 5})
	app = next.(AppModel)
	next, _ = app.handleMouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Y: 5})
	app = next.(AppModel)
	if app.dashboard.actionCursor != 6 || app.dashboard.visibleActionStart() == 0 ||
		!strings.Contains(stripAnsi(app.View()), "Menu entry 06") {
		t.Fatal("mouse wheel did not scroll the active menu into view")
	}
	if app.dashboard.issueCursor != 0 {
		t.Fatal("menu scroll leaked into the underlying issue list")
	}
}
