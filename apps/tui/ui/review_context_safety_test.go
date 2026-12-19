package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func TestReplyDraftStaysWithOriginalThreadAcrossRestart(t *testing.T) {
	m := followupGithubModel(t)
	m.threads = []github.Thread{{ID: "thread-A", Comments: github.ThreadComments{Nodes: []github.ThreadComment{{ID: "a"}}}},
		{ID: "thread-B", Comments: github.ThreadComments{Nodes: []github.ThreadComment{{ID: "b"}}}}}
	m.inThread = true
	m.threadIndex = 0
	m.beginComposer(reviewReplyComposer, "")
	m.editor.SetValue("This reply concerns only thread A")
	if err := m.saveDraft(); err != nil {
		t.Fatal(err)
	}
	m.composer = reviewNoComposer
	m.activeComposerTarget = ""
	m.threadIndex = 1
	m.beginComposer(reviewReplyComposer, "")
	if strings.Contains(m.editor.Value(), "thread A") {
		t.Fatal("thread A reply was inserted in B")
	}
	m.editor.SetValue("Different thread B draft")
	if err := m.saveDraft(); err != nil {
		t.Fatal(err)
	}
	recovered := newGithubModel()
	recovered.ref, recovered.account, recovered.pull = m.ref, m.account, m.pull
	recovered.threads = m.threads
	if err := recovered.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	recovered.inThread = true
	recovered.threadIndex = 0
	recovered.beginComposer(reviewReplyComposer, "")
	if recovered.editor.Value() != "This reply concerns only thread A" {
		t.Fatalf("thread A draft lost: %q", recovered.editor.Value())
	}
	recovered.threadIndex = 1
	recovered.beginComposer(reviewReplyComposer, "")
	if recovered.editor.Value() != "Different thread B draft" {
		t.Fatalf("thread B draft lost: %q", recovered.editor.Value())
	}
}

func TestInlineDraftStaysWithOriginalFileAndLine(t *testing.T) {
	m := followupGithubModel(t)
	m.files = []github.File{{Filename: "src/a.go"}, {Filename: "src/b.go"}}
	m.fileIndex = 0
	m.draft.Line = 14
	m.draft.Side = "LEFT"
	m.beginComposer(reviewInlineComposer, "")
	m.editor.SetValue("Unfinished comment about old line 14")
	if err := m.saveDraft(); err != nil {
		t.Fatal(err)
	}
	m.composer = reviewNoComposer
	m.activeComposerTarget = ""
	m.fileIndex = 1
	m.draft.Line = 22
	m.draft.Side = "RIGHT"
	m.beginComposer(reviewInlineComposer, "")
	if m.editor.Value() != "" {
		t.Fatalf("wrong file inherited text: %q", m.editor.Value())
	}
	m.fileIndex = 0
	m.draft.Line = 14
	m.draft.Side = "LEFT"
	m.beginComposer(reviewInlineComposer, "")
	if m.editor.Value() != "Unfinished comment about old line 14" {
		t.Fatalf("original text not restored: %q", m.editor.Value())
	}
	m.pull.Head.SHA = "different-head"
	m.beginComposer(reviewInlineComposer, "")
	if m.editor.Value() != "" {
		t.Fatal("stale source comment restored after head changed")
	}
}

func TestOwnPRDoesNotOfferApprovalOrChangesRequest(t *testing.T) {
	m := followupGithubModel(t)
	m.pull.User.Login = "INDEPENDENT-REVIEWER"
	for _, id := range []string{"github.approve", "github.requestChanges"} {
		if m.actionAvailable(id) {
			t.Fatalf("%s offered to PR author", id)
		}
		next, _ := m.performAction(id)
		if next.composer != reviewNoComposer {
			t.Fatalf("%s opened in own PR", id)
		}
	}
	if !m.actionAvailable("github.submitReview") {
		t.Fatal("ordinary author comment unavailable")
	}
	m.account = "another-reviewer"
	if !m.actionAvailable("github.approve") {
		t.Fatal("separate authenticated reviewer cannot approve")
	}
}

func TestCompactOverviewAndEmptyListsNeverAdvertiseDeadEnter(t *testing.T) {
	m := followupGithubModel(t)
	m.width = 41
	for _, pane := range []reviewPane{reviewOverview, reviewConversation, reviewChecks, reviewCommits} {
		m.pane = pane
		text := stripAnsi(m.footerHelp(func(id string) string { return id }))
		if strings.Contains(text, "Enter Open") {
			t.Fatalf("empty/non-openable pane %v advertises Enter: %q", pane, text)
		}
	}
	m.pane = reviewCommits
	m.commits = []github.Commit{{SHA: "abcdef012345"}}
	if !strings.Contains(stripAnsi(m.footerHelp(func(string) string { return "" })), "Enter Open") {
		t.Fatal("nonempty commits list loses Enter hint")
	}
}

func TestBrowserOpenReportsProcessFailureBothWorkspaces(t *testing.T) {
	executable := "xdg-open"
	if runtime.GOOS == "darwin" {
		executable = "open"
	}
	dir := t.TempDir()
	path := filepath.Join(dir, executable)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 61\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	m := followupGithubModel(t)
	cmd := m.openExternalURL("https://github.com/example/repo/actions/runs/1")
	if cmd == nil {
		t.Fatal("valid HTTPS URL rejected")
	}
	if msg := cmd().(githubExternalResultMsg); msg.err == nil {
		t.Fatal("GitHub reported failed browser invocation as success")
	}
	// YouTrack supports user-defined browser commands; it must check their exit status too.
	cmd = openBrowserCmd(detailRequest{key: "ONE-1", version: 2}, path, "https://example.org/issue/ONE-1")
	if msg := cmd().(browserFinishedMsg); msg.err == nil {
		t.Fatal("YouTrack reported failed browser invocation as success")
	}
}

func TestSwitchingFromReplyComposerKeepsOriginalDraft(t *testing.T) {
	m := followupGithubModel(t)
	m.threads = []github.Thread{{ID: "one"}}
	m.inThread = true
	m.beginComposer(reviewReplyComposer, "")
	m.editor.SetValue("Keep this")
	next, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyEsc})
	if next.composer != reviewNoComposer {
		t.Fatal("Esc did not leave reply composer")
	}
	next.beginComposer(reviewReplyComposer, "")
	if next.editor.Value() != "Keep this" {
		t.Fatal("Esc dropped recoverable reply")
	}
}
