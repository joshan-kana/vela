package ui

import (
	"github.com/joshan-kana/vela/apps/tui/github"
	"strings"
	"testing"
	"unicode"
)

func TestUntrustedGitHubDataNeverEmitsTerminalControlSequences(t *testing.T) {
	malicious := "Visible\x1b]52;c;SECRET\x07\x1b[31m\x1b[?25l\tOther\rText"
	if got := githubLine(malicious); strings.ContainsRune(got, '\x1b') || strings.ContainsRune(got, '\a') || strings.Contains(got, "[?25l") {
		t.Fatalf("raw terminal command survived sanitization: %q", got)
	}
	model := newGithubModel()
	model.width, model.height = 80, 24
	model.ref = github.Ref{Owner: "some", Repo: "repo", Number: 19}
	model.pull = &github.Pull{Title: malicious, Body: malicious, State: "open", Head: github.Head{SHA: "head"}}
	model.account = "fixture"
	model.pane = reviewConversation
	model.conversations = []github.Conversation{{Body: malicious, User: github.User{Login: "fixture"}}}
	rendered := model.view(func(id string) string { return "?" })
	if strings.Contains(rendered, "\x1b]52") || strings.Contains(rendered, "\x1b[?25l") {
		t.Fatalf("untrusted OSC or terminal control survived UI rendering: %q", rendered)
	}
	for _, r := range githubLine(malicious) {
		if unicode.IsControl(r) {
			t.Fatalf("unescaped control character: %U", r)
		}
	}
}
