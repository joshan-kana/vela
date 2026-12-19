package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/github"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestModalHelpHidesUnreachableActions(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"global.help": {"ctrl+y"}, "global.jump": {"ctrl+t"},
	}}
	m := AppModel{state: stateDetail, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.issue = &ytcli.Issue{IDReadable: "OTHER-4"}
	m.detail.openFieldInspector()
	for _, entry := range m.helpEntries() {
		if entry.meaning == "Jump to issue, project, or view" {
			t.Fatal("Help advertises global Jump while focused field modal blocks it")
		}
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow {
		t.Fatal("modified Help must remain available inside a modal")
	}
}

func TestGitHubComposerHelpOmitsOtherActions(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"global.help": {"ctrl+y"}}}
	m := AppModel{state: stateGitHub, cfg: cfg}
	m.github.ref = github.Ref{Owner: "independent", Repo: "library", Number: 9}
	m.github.pull = &github.Pull{State: "open", Head: github.Head{SHA: "sha"}, User: github.User{Login: "author"}}
	m.github.account = "reviewer"
	m.github.composer = reviewGeneralComposer
	for _, entry := range m.helpEntries() {
		if entry.meaning == "Approve pull request" || entry.meaning == "Merge pull request with confirmation" {
			t.Fatalf("GitHub composer Help advertises unreachable action: %s", entry.meaning)
		}
	}
}

func TestCompactFooterMeasuresActualBoundKeys(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"detail.field": {"z"}, "detail.comment": {"x"}, "global.help": {"ctrl+y"},
	}}
	for _, width := range []int{45, 65, 80, 120} {
		m := AppModel{state: stateDetail, width: width, cfg: cfg, detail: newDetailModel(nil, cfg)}
		m.detail.issue = &ytcli.Issue{IDReadable: "EX-3"}
		m.detail.loading = false
		footer := stripAnsi(m.footerHelp())
		if ansi.StringWidth(footer) > width-4 {
			t.Errorf("footer overflows width %d: %q (%d cells)", width, footer, ansi.StringWidth(footer))
		}
		if strings.HasSuffix(footer, "· ") || strings.HasSuffix(footer, "·") {
			t.Errorf("footer at width %d ends in dangling separator: %q", width, footer)
		}
		if !strings.Contains(footer, "Ctrl+Y Help") {
			t.Errorf("footer at width %d lost configured Help: %q", width, footer)
		}
	}
}
