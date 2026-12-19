package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestCompactIssuesRetainIdentityAndSummary(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, width := range []int{42, 45, 80, 120} {
		cfg := &config.Config{Fields: []string{"ID", "Summary", "Project", "Updated"}}
		model := newIssuesModel(nil, cfg)
		model.width, model.height = width-4, 21
		model.issues = []ytcli.Issue{{IDReadable: "DEMO-42", Summary: "A meaningful description"}}
		model.updateTableColumns()
		model.updateTableRows()
		columns := model.table.Columns()
		if len(columns) < 2 || columns[0].Title != "ID" || columns[1].Title != "Summary" {
			t.Fatalf("%d columns buried the summary: %+v", width, columns)
		}
		if columns[1].Width < 12 {
			t.Fatalf("%d summary has too little useful space: %+v", width, columns)
		}
		if len(model.table.Rows()[0]) != len(columns) {
			t.Fatalf("%d visible columns and data diverged", width)
		}
		if width >= 120 && len(columns) < 3 {
			t.Fatalf("%d wide layout discarded useful metadata: %+v", width, columns)
		}
	}
}

func TestAllQuickActionSurfacesShareMeasuredPointerGeometry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		actions := make([]config.ActionConfig, 25)
		keys := config.QuickActionShortcutKeys()
		for i := range actions {
			actions[i] = config.ActionConfig{
				Name:     fmt.Sprintf("Action %02d with a long identifying name and options that must never wrap into another action row", i+1),
				Shortcut: keys[i],
				Commands: []config.ActionCommand{{Type: "comment", Value: fmt.Sprintf("ACTION %02d", i+1)}},
			}
		}
		cfg := &config.Config{Actions: config.ActionsMap{"DEMO": actions}}
		client := ytcli.NewClient()
		for _, surface := range []string{"home", "issues", "detail"} {
			t.Run(fmt.Sprintf("%s-%dx%d", surface, size[0], size[1]), func(t *testing.T) {
				app := NewAppModel("")
				app.state, app.width, app.height, app.cfg, app.client = stateDashboard, size[0], size[1], cfg, client
				app.dashboard = newDashboardModel(client, cfg)
				app.issues = newIssuesModel(client, cfg)
				app.detail = newDetailModel(client, cfg)
				app.resizeChildModels()
				issue := ytcli.Issue{IDReadable: "DEMO-1", Summary: "Click safety", Project: &ytcli.Project{ShortName: "DEMO"}}
				var menu quickActionMenu
				switch surface {
				case "home":
					app.dashboard.loadingIssues = false
					app.dashboard.issues = []ytcli.Issue{issue}
					app.dashboard.actionMode = true
					menu = app.dashboard.actionMenu()
				case "issues":
					app.state = stateIssues
					app.issues.loading = false
					app.issues.issues = []ytcli.Issue{issue}
					app.issues.updateTableRows()
					app.issues.table.SetCursor(0)
					app.issues.actionMode = true
					menu = app.issues.actionMenu()
				case "detail":
					app.state = stateDetail
					app.detail.loading = false
					app.detail.issue = &issue
					app.detail.issueKey = issue.IDReadable
					app.detail.mode = modeActionSelect
					menu = app.detail.actionMenu()
				}
				if lipgloss.Height(menu.popup) > size[1]-3 || !strings.Contains(stripAnsi(app.View()), "Close") {
					t.Fatalf("menu exceeds available terminal rows or lacks closing hint: %s", stripAnsi(app.View()))
				}
				rowStart := selectedPopupRowStart(menu.popup, 0, menu.first)
				if rowStart < 0 {
					t.Fatal("the selected row is not visible")
				}
				childH := size[1] - 3
				childW := size[0] - 4
				x := 2 + max(0, (childW-lipgloss.Width(menu.popup))/2) + 5
				y := max(0, (childH-lipgloss.Height(menu.popup))/2) + rowStart + 1
				next, cmd := app.handleMouse(leftClick(x, y))
				app = next.(AppModel)
				if cmd != nil {
					t.Fatal("first click dispatched instead of selecting another action")
				}
				var selected int
				switch surface {
				case "home":
					selected = app.dashboard.actionCursor
				case "issues":
					selected = app.issues.actionCursor
				case "detail":
					selected = app.detail.actionCursor
				}
				if selected != 1 {
					t.Fatalf("clicked wrong row: %d", selected)
				}
				next, cmd = app.handleMouse(leftClick(x, y))
				app = next.(AppModel)
				if cmd == nil {
					t.Fatal("second click did not dispatch the selected action")
				}
				// Do not invoke the command: all writes remain synthetic.
				if surface == "home" && app.dashboard.loadingText != "Running action..." ||
					surface == "issues" && app.issues.loadingText != "Running action..." ||
					surface == "detail" && app.detail.loadingText != "Running action..." {
					t.Fatal("second click did not enter the pending write state")
				}
			})
		}
	}
}

func TestPopulatedJumpPickerFitsPhysicalTerminalRows(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDashboard
	for i := 0; i < 40; i++ {
		app.dashboard.issues = append(app.dashboard.issues, ytcli.Issue{IDReadable: fmt.Sprintf("DEMO-%d", i+1), Summary: "A specific meaningful issue"})
	}
	app.openPalette(paletteJump)
	for _, size := range [][2]int{{42, 13}, {45, 16}, {80, 24}} {
		app.width, app.height = size[0], size[1]
		popup := app.renderPalette()
		if lipgloss.Height(popup) > size[1] || lipgloss.Width(popup) > size[0] {
			t.Fatalf("%dx%d populated Jump picker overflows: %dx%d", size[0], size[1], lipgloss.Width(popup), lipgloss.Height(popup))
		}
		if !strings.Contains(stripAnsi(popup), "Esc Back") {
			t.Fatalf("%dx%d picker lost its closing action", size[0], size[1])
		}
	}
}

func TestFormContextualHelpAndPointerFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		app := NewAppModel("")
		app.state, app.width, app.height = stateForm, size[0], size[1]
		app.resizeChildModels()
		app.form.loading = false
		app.form.focusIndex = fieldSummary
		app.form.focusCurrent()
		hints := stripAnsi(app.footerHelp())
		if strings.Contains(hints, "? Help") || !strings.Contains(hints, "Ctrl+Y Help") ||
			!strings.Contains(hints, "Esc Back") {
			t.Fatalf("%dx%d misleading form footer: %s", size[0], size[1], hints)
		}
		entries := app.helpEntries()
		help := ""
		for _, entry := range entries {
			help += entry.key + " " + entry.meaning + "\n"
		}
		for _, expected := range []string{"Ctrl+Y", "Submit form", "Tab / Shift+Tab", "Esc"} {
			if !strings.Contains(help, expected) {
				t.Fatalf("%dx%d Help omitted %s: %s", size[0], size[1], expected, help)
			}
		}
		// Match the actual screen row, accounting for app horizontal padding.
		descriptionY := mouseYForLabel(app.form.View(), "Description")
		if descriptionY < 0 {
			t.Fatal("form did not render Description")
		}
		next, _ := app.handleMouse(leftClick(6, descriptionY))
		app = next.(AppModel)
		if app.form.focusIndex != fieldDescription {
			t.Fatalf("%dx%d Description click did not focus the field", size[0], size[1])
		}
		summaryY := mouseYForLabel(app.form.View(), "Summary")
		next, _ = app.handleMouse(leftClick(6, summaryY))
		app = next.(AppModel)
		if app.form.focusIndex != fieldSummary {
			t.Fatalf("%dx%d Summary click did not restore focus", size[0], size[1])
		}
		footerY := size[1] - 3
		var footerLine string
		lines := strings.Split(stripAnsi(app.View()), "\n")
		if footerY < len(lines) {
			footerLine = lines[footerY]
		}
		at := strings.Index(footerLine, "Ctrl+Y Help")
		if at < 0 {
			t.Fatalf("%dx%d clickable Help missing: %q", size[0], size[1], footerLine)
		}
		x := ansi.StringWidth(footerLine[:at]) + 2
		next, _ = app.handleMouse(leftClick(x, footerY))
		app = next.(AppModel)
		if !app.helpShow {
			t.Fatalf("%dx%d pointer Help did not open contextual Help", size[0], size[1])
		}
	}
}

func TestFormPointerEditsAndFooterUseExistingValidation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		app := NewAppModel("")
		app.state, app.width, app.height = stateForm, size[0], size[1]
		app.resizeChildModels()
		app.form.loading = false
		app.form.focusIndex = fieldSummary
		app.form.focusCurrent()
		var x, y int
		found := false
		for i, row := range strings.Split(stripAnsi(app.form.View()), "\n") {
			if at := strings.Index(row, "Assignee"); at >= 0 {
				x, y = 2+ansi.StringWidth(row[:at])+2, i
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%dx%d Assignee not visible", size[0], size[1])
		}
		next, _ := app.handleMouse(leftClick(x, y))
		app = next.(AppModel)
		if app.form.focusIndex != fieldAssignee {
			t.Fatalf("%dx%d clicked Assignee but focus stayed at %v", size[0], size[1], app.form.focusIndex)
		}
		row := size[1] - 3
		footer := strings.Split(stripAnsi(app.View()), "\n")[row]
		at := strings.Index(footer, " Save")
		if at < 0 {
			t.Fatalf("%dx%d Save control absent", size[0], size[1])
		}
		next, cmd := app.handleMouse(leftClick(ansi.StringWidth(footer[:at])+2, row))
		app = next.(AppModel)
		if cmd != nil || !app.form.errPopupShow || app.form.err == nil ||
			!strings.Contains(app.form.err.Error(), "required") {
			t.Fatalf("%dx%d click Save bypassed required form validation", size[0], size[1])
		}

		app.form.errPopupShow = false
		app.form.err = nil
		app.form.summaryInput.SetValue("Unsubmitted change")
		footer = strings.Split(stripAnsi(app.View()), "\n")[row]
		at = strings.Index(footer, "Esc Back")
		if at < 0 {
			t.Fatal("Back control absent")
		}
		next, cmd = app.handleMouse(leftClick(ansi.StringWidth(footer[:at])+2, row))
		app = next.(AppModel)
		if cmd != nil || !app.form.discardPrompt {
			t.Fatalf("%dx%d Back clicked without protecting unsaved draft", size[0], size[1])
		}
	}
}

func TestQuickActionHelpUsesTheSameMenuBindingsOnEveryScreen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := &config.Config{Keybindings: map[string][]string{"dashboard-actions.open": {"ctrl+e"}}}
	for _, state := range []State{stateDashboard, stateIssues, stateDetail} {
		app := NewAppModel("")
		app.cfg = cfg
		app.dashboard.cfg, app.issues.cfg, app.detail.cfg = cfg, cfg, cfg
		app.state = state
		switch state {
		case stateDashboard:
			app.dashboard.actionMode = true
			app.dashboard.issues = []ytcli.Issue{{IDReadable: "DEMO-1"}}
			app.dashboard.loadingIssues = false
		case stateIssues:
			app.issues.actionMode = true
			app.issues.loading = false
		case stateDetail:
			app.detail.mode = modeActionSelect
			app.detail.loading = false
		}
		cfg.Actions = config.ActionsMap{"default": {{
			Name: "Review", Shortcut: "x",
			Commands: []config.ActionCommand{{Type: "comment", Value: "example"}},
		}}}
		help := ""
		for _, entry := range app.helpEntries() {
			help += entry.key + " " + entry.meaning + "\n"
		}
		if !strings.Contains(help, "Ctrl+E") || !strings.Contains(help, "Run selected quick action") {
			t.Fatalf("%s menu Help missing real remapped Run binding: %s", state, help)
		}
		if state == stateDetail && !strings.Contains(help, "Close") {
			t.Fatalf("%s action Help missing close binding: %s", state, help)
		}
	}
}

func TestQuickActionKeyboardKeepsLastSelectionVisibleAcrossScreens(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	keys := config.QuickActionShortcutKeys()
	actions := make([]config.ActionConfig, 25)
	for i := range actions {
		actions[i] = config.ActionConfig{
			Name: fmt.Sprintf("Action %02d", i+1), Shortcut: keys[i],
			Commands: []config.ActionCommand{{Type: "comment", Value: "example"}},
		}
	}
	cfg := &config.Config{Actions: config.ActionsMap{"DEMO": actions}}
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		for _, surface := range []string{"home", "issues", "detail"} {
			app := NewAppModel("")
			app.width, app.height, app.cfg = size[0], size[1], cfg
			app.dashboard = newDashboardModel(nil, cfg)
			app.issues = newIssuesModel(nil, cfg)
			app.detail = newDetailModel(nil, cfg)
			app.resizeChildModels()
			app.state = stateDashboard
			issue := ytcli.Issue{IDReadable: "DEMO-1", Project: &ytcli.Project{ShortName: "DEMO"}}
			switch surface {
			case "home":
				app.dashboard.issues = []ytcli.Issue{issue}
				app.dashboard.loadingIssues, app.dashboard.loadingProj, app.dashboard.loadingSaved = false, false, false
				app.dashboard.actionMode = true
			case "issues":
				app.state = stateIssues
				app.issues.issues = []ytcli.Issue{issue}
				app.issues.loading = false
				app.issues.updateTableRows()
				app.issues.table.SetCursor(0)
				app.issues.actionMode = true
			case "detail":
				app.state = stateDetail
				app.detail.issue = &issue
				app.detail.loading = false
				app.detail.mode = modeActionSelect
			}
			last := len(actions) - 1
			if surface == "detail" {
				last++ // The final entry toggles Full View.
			}
			for i := 0; i < last; i++ {
				next, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
				app = next.(AppModel)
			}
			var menu quickActionMenu
			switch surface {
			case "home":
				menu = app.dashboard.actionMenu()
			case "issues":
				menu = app.issues.actionMenu()
			case "detail":
				menu = app.detail.actionMenu()
			}
			if lipgloss.Height(menu.popup) > size[1]-3 ||
				!strings.Contains(stripAnsi(menu.popup), "Close") ||
				selectedPopupRowStart(menu.popup, last, menu.first) < 0 ||
				!strings.Contains(stripAnsi(menu.popup), map[bool]string{false: "Action 25", true: "Toggle Full View"}[surface == "detail"]) {
				t.Fatalf("%s %dx%d lost the final keyboard-selected action: %s",
					surface, size[0], size[1], stripAnsi(menu.popup))
			}
		}
	}
}
