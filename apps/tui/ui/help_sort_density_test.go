package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestCompactHelpShowsMultipleActionsWithCompleteCloseHint(t *testing.T) {
	app := AppModel{state: stateDashboard, width: 45, height: 16,
		cfg: &config.Config{Keybindings: map[string][]string{"global.help": {"ctrl+y"}}}}
	app.dashboard = newDashboardModel(nil, app.cfg)
	app.dashboard.width, app.dashboard.height = 41, 13
	app.openHelp()
	popup := stripAnsi(app.renderHelpPopup())
	if lipgloss.Width(app.renderHelpPopup()) > app.width || lipgloss.Height(app.renderHelpPopup()) > app.height {
		t.Fatal("compact Help overflowed its terminal")
	}
	if !strings.Contains(popup, "Ctrl+Y Close") {
		t.Fatal("compact Help hides remapped close shortcut")
	}
	if !strings.Contains(popup, "Filter shortcuts") {
		t.Fatal("Help lost its searchable entry point")
	}
	if !strings.Contains(popup, "1–5 of") {
		t.Fatalf("compact Help is still needlessly sparse: %q", popup)
	}
	for _, line := range strings.Split(popup, "\n") {
		if ansi.StringWidth(line) > app.width {
			t.Fatal("Help wrapped past terminal width")
		}
	}
}

func TestSortDialogKeepsFooterInsideItsBorder(t *testing.T) {
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		cfg := &config.Config{}
		model := newIssuesModel(nil, cfg)
		model.width, model.height = size[0]-4, size[1]-3
		model.sortMode = true
		popup := stripAnsi(model.sortDialogView())
		lines := strings.Split(popup, "\n")
		if lipgloss.Height(model.sortDialogView()) > model.height {
			t.Fatal("sort modal exceeds its child viewport")
		}
		if !strings.Contains(popup, "Enter Save") || !strings.Contains(popup, "Esc Back") {
			t.Fatal("Sort did not retain essential controls")
		}
		if !strings.HasPrefix(lines[len(lines)-1], "╰") {
			t.Fatal("sort hints are outside the border")
		}
	}
}

func TestCompactHelpPreservesEveryRemappedBindingAfterScrolling(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"global.jump": {"ctrl+p", "alt+z", "alt+x", "alt+v"},
	}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatalf("invalid remapping fixture: %v", err)
	}
	app := AppModel{state: stateDashboard, width: 45, height: 16, cfg: cfg}
	app.dashboard = newDashboardModel(nil, cfg)
	app.dashboard.width, app.dashboard.height = 41, 13
	app.openHelp()
	var captured strings.Builder
	for offset := 0; offset <= app.helpScrollMax(); offset++ {
		app.helpScroll = offset
		view := stripAnsi(app.renderHelpPopup())
		captured.WriteString(view)
		captured.WriteRune('\n')
		if lipgloss.Width(app.renderHelpPopup()) > app.width ||
			lipgloss.Height(app.renderHelpPopup()) > app.height {
			t.Fatalf("compact Help overflowed at scroll offset %d", offset)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > app.width {
				t.Fatalf("overflow at offset %d: %s", offset, line)
			}
		}
	}
	all := captured.String()
	for _, binding := range []string{"Ctrl+P", "Alt+Z", "Alt+X", "Alt+V"} {
		if !strings.Contains(all, binding) {
			t.Fatalf("valid assigned binding %q never becomes readable", binding)
		}
	}
	if strings.Contains(all, "Alt+…") {
		t.Fatal("compact Help still truncates a binding")
	}
}
