package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

type matchedReplyRunner struct{}

func (matchedReplyRunner) Run(_ context.Context, body []byte, args ...string) ([]byte, error) {
	if len(args) >= 2 && args[0] == "auth" && args[1] == "token" {
		return []byte("fixture-token"), nil
	}
	for _, arg := range args {
		if arg == "user" {
			return []byte(`{"login":"independent-reviewer"}`), nil
		}
		if strings.Contains(arg, "/comments") {
			if !strings.Contains(string(body), `"in_reply_to":20`) {
				return nil, fmt.Errorf("unverified reply target: %s", body)
			}
			return []byte(`{"id":88,"in_reply_to_id":20}`), nil
		}
	}
	return nil, fmt.Errorf("unexpected request: %v", args)
}

func followupGithubModel(t *testing.T) githubModel {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := newGithubModel()
	m.client = &github.Client{Runner: matchedReplyRunner{}}
	m.ref = github.Ref{Owner: "independent", Repo: "code", Number: 42}
	m.account = "independent-reviewer"
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "head"}}
	return m
}

func TestReplyUsesTheVerifiedCommentEvenWhenItIsNotFirst(t *testing.T) {
	m := followupGithubModel(t)
	m.inThread = true
	m.threadIndex = 0
	m.loaded["review-comments"] = true
	m.threads = []github.Thread{{ID: "thread", Path: "code.go", Comments: github.ThreadComments{Nodes: []github.ThreadComment{
		{ID: "MISSING-FROM-REST"}, {ID: "VALID-NODE"},
	}}}}
	m.reviewComments = []github.Comment{{NodeID: "VALID-NODE", ID: 20}}
	next, _ := m.performAction("github.thread.reply")
	if next.composer != reviewReplyComposer {
		t.Fatalf("valid reply rejected: %v", next.err)
	}
	m = next
	m.editor.SetValue("My response")
	result := m.requestMutation("reply")().(githubMutationMsg)
	if result.err != nil {
		t.Fatal(result.err)
	}
}

func TestUnconfirmedReplyCanBeAcknowledgedWithComposerStillOpen(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("https://github.com/independent/code/pull/42")
	m.state = stateGitHub
	m.github.account = "independent-reviewer"
	m.github.pull = &github.Pull{State: "open", Head: github.Head{SHA: "head"}}
	m.github.uncertain = "reply"
	m.github.composer = reviewReplyComposer
	m.github.editor.SetValue("Draft response preserved")
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	updated := next.(AppModel)
	if updated.github.confirm != "verify-outcome" || updated.github.editor.Value() != "Draft response preserved" {
		t.Fatalf("acknowledgement inaccessible without discarding reply: confirm=%s, text=%q", updated.github.confirm, updated.github.editor.Value())
	}
	next, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	updated = next.(AppModel)
	if updated.github.uncertain != "" || updated.github.composer != reviewReplyComposer {
		t.Fatalf("acknowledging after external inspection lost the composer: uncertain=%q, composer=%d", updated.github.uncertain, updated.github.composer)
	}
}

func TestExplicitGitHubRejectionDoesNotLockNextOperation(t *testing.T) {
	m := followupGithubModel(t)
	next, _ := m.update(githubMutationMsg{generation: m.generation, ref: m.ref, kind: "merge",
		err: &github.RejectedError{Err: errors.New("HTTP 422 unmergeable")}})
	if next.uncertain != "" || next.draft.Uncertain != "" {
		t.Fatalf("definite rejection treated as lost acknowledgement: %q", next.uncertain)
	}
	next, _ = m.update(githubMutationMsg{generation: m.generation, ref: m.ref, kind: "merge",
		err: errors.New("connection reset before acknowledgement")})
	if next.uncertain != "merge" {
		t.Fatal("ambiguous write was not blocked")
	}
	restored := newGithubModel()
	restored.ref = m.ref
	restored.account = m.account
	restored.pull = m.pull
	if err := restored.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	if restored.uncertain != "merge" {
		t.Fatal("ambiguous write did not remain blocked after restart")
	}
}

func TestLeftContextThreadJumpRestoresOriginalConversation(t *testing.T) {
	m := followupGithubModel(t)
	m.pane = reviewThreads
	m.inThread = true
	m.threadIndex = 0
	m.selected = 0
	m.filterQuery = "code"
	line := 48
	m.threads = []github.Thread{{ID: "thread", Path: "src/new.go", Line: &line, DiffSide: "LEFT"}}
	m.files = []github.File{{Filename: "src/new.go", Patch: "@@ -48,3 +48,3 @@\n unchanged\n-kept-old\n+kept-new"}}
	m.loaded["files"] = true
	_ = m.openThreadSource()
	if !m.inDiff || m.diff[m.selected].oldNumber != 48 {
		t.Fatalf("valid LEFT-side context thread lost: %v", m.err)
	}
	after, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyEsc})
	if after.pane != reviewThreads || !after.inThread || after.threadIndex != 0 || after.filterQuery != "code" {
		t.Fatalf("return from source lost conversation: pane=%d inThread=%v filter=%q", after.pane, after.inThread, after.filterQuery)
	}
}

func TestClosedPRDoesNotAdvertiseImpossibleReviewActions(t *testing.T) {
	m := followupGithubModel(t)
	m.pull.State = "closed"
	app := AppModel{state: stateGitHub, github: m, paletteKind: paletteCommands}
	for _, entry := range app.paletteItems() {
		if entry.actionID == "github.approve" || entry.actionID == "github.merge" ||
			entry.actionID == "github.toggleDraft" || entry.actionID == "github.requestChanges" {
			t.Fatalf("closed PR advertises invalid operation: %s", entry.actionID)
		}
	}
}

func TestCommitAndCheckLinksAllowOnlyHttps(t *testing.T) {
	m := followupGithubModel(t)
	for _, u := range []string{"javascript:alert(1)", "file:///etc/passwd", "https://example.com:99/bad", "https://bad.test/user\nmore"} {
		m.err = nil
		if cmd := m.openExternalURL(u); cmd != nil || m.err == nil {
			t.Fatalf("unsafe check link was accepted: %q", u)
		}
	}
	if cmd := m.openExternalURL("https://github.com/independent/code/actions/runs/23"); cmd == nil {
		t.Fatalf("valid CI check link rejected: %v", m.err)
	}
}

func TestGitHubEnterOpensSelectedCommitAndCheckLink(t *testing.T) {
	m := followupGithubModel(t)
	m.pane = reviewCommits
	m.commits = []github.Commit{{SHA: "1234567890123456789012345678901234567890"}}
	_, cmd := m.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("loaded commit Enter did nothing")
	}
	m.pane = reviewChecks
	m.checks = []github.Check{{Name: "test job", HTMLURL: "https://github.com/independent/code/actions/runs/9"}}
	_, cmd = m.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("loaded CI result Enter did nothing")
	}
	m.checks[0].HTMLURL = "javascript:alert(1)"
	next, cmd := m.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || next.err == nil {
		t.Fatal("unsafe check URL was passed to the browser")
	}
}

func TestCompactGitHubFooterRetainsEnterAndBack(t *testing.T) {
	m := followupGithubModel(t)
	m.width = 45
	m.pane = reviewChecks
	m.checks = []github.Check{{Name: "CI", HTMLURL: "https://github.com/example/repo/actions/runs/5"}}
	rendered := stripAnsi(m.footerHelp(func(id string) string {
		return map[string]string{
			"github.find": "/", "global.help": "?",
		}[id]
	}))
	for _, label := range []string{"Enter Open", "Esc"} {
		if !strings.Contains(rendered, label) {
			t.Errorf("compact checks footer hides %q: %q", label, rendered)
		}
	}
	if len([]rune(rendered)) > 40 {
		t.Errorf("compact checks footer cannot fit its own content: %q", rendered)
	}
}
