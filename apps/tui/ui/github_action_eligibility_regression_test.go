package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func TestRuntimeGithubSignInRemapReachableFromEmptyPrompt(t *testing.T) {
	m := AppModel{state: stateGitHub, cfg: &config.Config{Keybindings: map[string][]string{"github.signIn": {"ctrl+y"}, "global.help": {"alt+h"}}}, github: newGithubModel()}
	m.github.account = ""
	if id := m.githubActionForKey("ctrl+y"); id != "github.signIn" {
		t.Fatalf("expected semantic sign in from mapped key, got %s", id)
	}
	if m.github.actionAvailable("github.signIn") != true {
		t.Fatal("sign in is not available")
	}
	if cmd := m.updateGitHubKey(tea.KeyMsg{Type: tea.KeyCtrlY}); cmd == nil {
		t.Fatal("custom sign in binding did not dispatch when no PR has been opened")
	}
	m.github.ref = github.Ref{Owner: "unrelated", Repo: "test", Number: 30}
}

func TestUnopenableChecksAndHunkHeadersDoNotAdvertiseActions(t *testing.T) {
	m := newGithubModel()
	m.ref = github.Ref{Owner: "independent", Repo: "library", Number: 11}
	m.account = "reviewer"
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "head"}, User: github.User{Login: "author"}}
	m.width = 80
	m.pane = reviewChecks
	m.checks = []github.Check{{Name: "No link", Status: "completed"}, {Name: "Good link", HTMLURL: "https://checks.example.org/first"}}
	hint := func(id string) string {
		if id == "github.diff.comment" {
			return "c"
		}
		return "["
	}
	if m.canOpenSelected() || strings.Contains(stripAnsi(m.footerHelp(hint)), "Enter Open") {
		t.Fatal("check without a safe URL was advertised as openable")
	}
	m.selected = 1
	if !m.canOpenSelected() {
		t.Fatal("valid URL check should be openable")
	}
	m.selected = 0
	m.pane = reviewFiles
	m.inDiff = true
	m.files = []github.File{{Filename: "code/main.go", Patch: "@@ -1 +1 @@\n-previous\n+current"}}
	m.diff = parsePatch(m.files[0].Patch)
	if m.actionAvailable("github.diff.comment") {
		t.Fatal("hunk header cannot be commented")
	}
	if strings.Contains(stripAnsi(m.footerHelp(hint)), "c Comment") {
		t.Fatal("diff footer advertises action on a hunk header")
	}
	m.selected = 1
	if !m.actionAvailable("github.diff.comment") || !strings.Contains(stripAnsi(m.footerHelp(hint)), "c Comment") {
		t.Fatal("valid diff line did not enable its comment action and hint")
	}
}
