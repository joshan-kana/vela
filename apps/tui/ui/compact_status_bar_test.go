package ui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/github"
	"strings"
	"testing"
)

func TestCompactStatusBarDoesNotWrapWhenRouteAndStatusAreLong(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.width = 45
	m.height = 16
	m.state = stateGitHub
	m.stateData = "test-org/extremely-long-repository-name#123456"
	m.github = newGithubModel()
	m.github.width = 41
	m.github.height = 13
	m.github.ref = github.Ref{Owner: "test-org", Repo: "extremely-long-repository-name", Number: 123456}
	m.status = "Keybindings updated"
	view := m.View()
	if lipgloss.Height(view) > m.height {
		t.Fatalf("status wrapped a compact terminal into %d rows, expected %d", lipgloss.Height(view), m.height)
	}
	for i, row := range strings.Split(view, "\n") {
		if cells := ansi.StringWidth(row); cells > m.width {
			t.Errorf("row %d is %d cells wide, terminal width %d", i, cells, m.width)
		}
	}
}

func TestCompactGitHubDraftFooterDoesNotCutActionLabels(t *testing.T) {
	m := newGithubModel()
	m.width = 41
	m.pane = reviewDraft
	m.draft.Scratch = map[string]string{
		"inline:head:src/other.go:RIGHT:1": "Unsent",
	}
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "head"}}
	hint := func(id string) string {
		switch id {
		case "github.draft.remove":
			return "z"
		case "github.draft.jump":
			return "Ctrl+T"
		case "global.help":
			return "?"
		}
		return ""
	}
	footer := stripAnsi(m.footerHelp(hint))
	if !strings.Contains(footer, "z Discard") || !strings.Contains(footer, "Ctrl+T Source") {
		t.Fatalf("compact footer hid or cut its dynamic actions: %q", footer)
	}
	if ansi.StringWidth(footer) > m.width {
		t.Fatalf("compact footer overflows %d columns: %s", m.width, footer)
	}
}

func TestDashboardFooterKeepsCompleteHelpHintAtCompactAndWideSizes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, width := range []int{45, 80, 120} {
		m := NewAppModel("")
		m.width = width
		m.height = 36
		m.state = stateDashboard
		m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
		hint := m.actionHint("global.help") + " Help"
		view := stripAnsi(m.View())
		if !strings.Contains(view, hint) {
			t.Errorf("width %d clipped contextual help hint %q in rendered view", width, hint)
		}
	}
}

func TestCompactGitHubFooterPreservesHelpAndOpenAfterRemap(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.width, m.height = 45, 16
	m.state = stateGitHub
	m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
	m.github = newGithubModel()
	m.github.width, m.github.height = 41, 13
	m.github.ref = github.Ref{Owner: "fixture", Repo: "repo", Number: 1}
	m.github.pull = &github.Pull{State: "open"}
	m.github.pane = reviewChecks
	m.github.checks = []github.Check{{Name: "CI", HTMLURL: "https://github.com/fixture/repo/actions/runs/1"}}
	view := stripAnsi(m.View())
	for _, hint := range []string{"Enter Open", "Ctrl+Y Help", "Esc"} {
		if !strings.Contains(view, hint) {
			t.Fatalf("required compact footer hint %q not visible: %q", hint, view)
		}
	}
	for _, line := range strings.Split(m.View(), "\n") {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("rendered line exceeds terminal width: %q", line)
		}
	}
}
