package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
	"strings"
	"testing"
)

// Find a click target by its actual rendered position in the application,
// including the centered modal and the parent's horizontal padding.
func sortControlClick(t *testing.T, app AppModel, label string) tea.MouseMsg {
	t.Helper()
	for y, line := range strings.Split(stripAnsi(app.View()), "\n") {
		if at := strings.Index(line, label); at >= 0 {
			return leftClick(ansi.StringWidth(line[:at])+1, y)
		}
	}
	t.Fatalf("sort control %q not rendered", label)
	return tea.MouseMsg{}
}

func TestIssueSortingFitsTerminalAndRespectsNavigationBindings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		cfg := &config.Config{Keybindings: map[string][]string{"navigation.down": {"ctrl+e"}}}
		if err := validateActionBindings(cfg.Keybindings); err != nil {
			t.Fatal(err)
		}
		app := NewAppModel("")
		app.cfg = cfg
		app.state = stateIssues
		app.issues = newIssuesModel(nil, cfg)
		resized, _ := app.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		model := resized.(AppModel)
		model.issues.loading = false
		model.issues.sortMode = true
		model.issues.sortColCursor = 0
		model.issues.sortActiveSection = 0
		view := model.View()
		if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
			t.Fatalf("%dx%d: sort overflows: %dx%d\n%s", size[0], size[1], lipgloss.Width(view), lipgloss.Height(view), view)
		}
		next, _ := model.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
		model = next.(AppModel)
		if model.issues.sortColCursor != 1 {
			t.Errorf("%dx%d: remapped Down did not select second field", size[0], size[1])
		}
		if hint := configuredActionHint(cfg, "navigation.down"); !strings.Contains(stripAnsi(model.issues.sortDialogView()), hint) {
			t.Errorf("%dx%d: sort view lacks remapped %s hint", size[0], size[1], hint)
		}
		next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
		if next.(AppModel).issues.sortColCursor != 1 {
			t.Errorf("%dx%d: replaced default Down still moves", size[0], size[1])
		}
		model = next.(AppModel)
		model.issues.sortActiveSection = 0
		model.issues.sortColCursor = 0
		next, _ = model.handleMouse(sortControlClick(t, model, "○ Summary"))
		model = next.(AppModel)
		if model.issues.sortColCursor != 1 {
			t.Errorf("%dx%d: click did not select second column", size[0], size[1])
		}
		next, _ = model.handleMouse(sortControlClick(t, model, "○ Descending"))
		model = next.(AppModel)
		if model.issues.sortDirCursor != 1 || model.issues.sortActiveSection != 1 {
			t.Errorf("%dx%d: click did not choose descending direction", size[0], size[1])
		}
	}
}

func TestIssueSortHelpShowsConfiguredControls(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"navigation.down": {"ctrl+e"}}}
	m := NewAppModel("")
	m.cfg = cfg
	m.state = stateIssues
	m.issues = newIssuesModel(nil, cfg)
	m.issues.sortMode = true
	scopes := m.helpScopes()
	if !strings.Contains(strings.Join(scopes, ","), "navigation") || !m.actionAvailable("navigation.down") {
		t.Fatalf("sort dialog hides navigation controls: %v", scopes)
	}
}
