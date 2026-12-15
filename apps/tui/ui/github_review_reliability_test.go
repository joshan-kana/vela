package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func reviewFixture(t *testing.T) githubModel {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := newGithubModel()
	m.width, m.height = 80, 24
	_ = m.open("sample-org/another-repo#31")
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "current-head"}}
	m.inFlight = map[string]bool{}
	m.loading = ""
	m.account = "test-reviewer"
	return m
}

func TestGitHubUnknownWriteRequiresReconciliationAfterRefreshAndRestart(t *testing.T) {
	m := reviewFixture(t)
	m.draft = githubReviewDraft{Version: 1, HeadSHA: "current-head", Body: "Summary of findings", Pending: []github.InlineComment{{Path: "src/a.go", Line: 7, Side: "RIGHT", Body: "Explanation needed"}}}
	m.reviewEvent = "COMMENT"
	m.confirm = "review"
	next, mutation := m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	m = next
	if mutation == nil || !m.busy || m.uncertain != "review" {
		t.Fatalf("write not guarded before I/O: busy=%v uncertain=%q", m.busy, m.uncertain)
	}

	// The process can die before the GitHub API responds. Reload the same
	// persisted state without executing the outgoing network command.
	another := newGithubModel()
	ref := m.ref
	_ = another.open(ref.String())
	received, _ := another.update(githubLoadedMsg{generation: another.generation, ref: ref, kind: "pull", data: github.Pull{State: "open", Head: github.Head{SHA: "current-head"}}})
	another = received
	received, _ = another.update(githubLoadedMsg{generation: another.generation, ref: ref, kind: "user", data: github.User{Login: "test-reviewer"}})
	another = received
	if another.uncertain != "review" || len(another.draft.Pending) != 1 {
		t.Fatalf("unknown outcome or comment lost after restart: %q %+v", another.uncertain, another.draft)
	}
	next, mutation = another.performAction("github.submitReview")
	if mutation != nil || next.composer != reviewNoComposer || next.err == nil {
		t.Fatalf("review can be submitted again without acknowledgement: err=%v", next.err)
	}
	// A cancelled acknowledgement does not clear the safety guard.
	next, _ = next.performAction("github.verifyOutcome")
	if next.confirm != "verify-outcome" {
		t.Fatal("missing explicit inspection confirmation")
	}
	next, _ = next.updateKey(tea.KeyMsg{Type: tea.KeyEsc})
	if next.uncertain == "" {
		t.Fatal("cancelling inspection incorrectly enables a retry")
	}
	next, _ = next.performAction("github.verifyOutcome")
	next, _ = next.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if next.uncertain != "" || len(next.draft.Pending) != 1 {
		t.Fatal("acknowledgement did not unlock or discarded unsent work")
	}

	// The pending operation is private to the authenticated GitHub account.
	otherAccount := newGithubModel()
	_ = otherAccount.open(ref.String())
	otherAccount.pull = &github.Pull{State: "open", Head: github.Head{SHA: "current-head"}}
	otherAccount.account = "another-reviewer"
	if err := otherAccount.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	if otherAccount.uncertain != "" || len(otherAccount.draft.Pending) != 0 {
		t.Fatal("cross-account GitHub review draft leaked")
	}
}

func TestGitHubFailedAcknowledgementRetainsWriteGuardAndDraft(t *testing.T) {
	m := reviewFixture(t)
	m.draft = githubReviewDraft{Version: 1, HeadSHA: "current-head", Body: "A detailed review"}
	m.uncertain = "review"
	if err := m.saveDraft(); err != nil {
		t.Fatal(err)
	}
	next, _ := m.update(githubMutationMsg{generation: m.generation, ref: m.ref, kind: "review", err: errors.New("connection reset")})
	if next.uncertain != "review" {
		t.Fatal("unconfirmed write silently unblocked")
	}
	_ = next.open(next.ref.String())
	next.pull = &github.Pull{State: "open", Head: github.Head{SHA: "current-head"}}
	next.account = "test-reviewer"
	if err := next.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	if next.uncertain != "review" {
		t.Fatal("refresh lost unresolved mutation")
	}
	if !strings.Contains(next.status, "unconfirmed") {
		t.Fatalf("unclear unresolved state: %q", next.status)
	}
}

func TestGitHubRequestsAreCoalescedAndLoadingBelongsToVisiblePane(t *testing.T) {
	m := reviewFixture(t)
	first := m.showPane(reviewFiles)
	second := m.showPane(reviewFiles)
	if first == nil || second != nil || m.requestSequence["files"] != 1 {
		t.Fatalf("repeated view spawned duplicate requests: count=%d", m.requestSequence["files"])
	}
	_ = m.showPane(reviewChecks)
	if m.loading != "checks" {
		t.Fatalf("wrong loading pane: %q", m.loading)
	}
	next, _ := m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", sequence: m.requestSequence["files"], kind: "files", data: []github.File{}})
	m = next
	if m.loading != "checks" {
		t.Fatalf("stale pane response cleared current spinner: %q", m.loading)
	}
	next, _ = m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", sequence: m.requestSequence["checks"], kind: "checks", data: []github.Check{}})
	m = next
	if m.loading != "checks" {
		t.Fatalf("pending commit-status request was forgotten: %q", m.loading)
	}
	next, _ = m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", sequence: m.requestSequence["statuses"], kind: "statuses", data: []github.Check{}})
	m = next
	if m.loading != "" {
		t.Fatalf("all requests complete but spinner remains: %q", m.loading)
	}
	_ = m.showPane(reviewFiles)
	if m.loading != "" {
		t.Fatal("cached file list displayed loading")
	}
}

func TestGitHubThreadSourceNavigationResolvesExactDiffLocation(t *testing.T) {
	m := reviewFixture(t)
	position := 42
	m.pane = reviewThreads
	m.inThread = true
	m.threadIndex = 0
	m.threads = []github.Thread{{ID: "thread-id", Path: "src/feature.go", Line: &position}}
	command := m.openThreadSource()
	if command == nil || m.pendingJump == nil {
		t.Fatal("thread source request never started")
	}
	response, _ := m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", sequence: m.requestSequence["files"], kind: "files", data: []github.File{{Filename: "src/feature.go", Patch: "@@ -40,2 +40,3 @@\n context\n+updated\n still here"}}})
	m = response
	if !m.inDiff || m.inThread || m.pane != reviewFiles || m.fileIndex != 0 || m.diff[m.selected].number != 42 {
		t.Fatalf("did not navigate to exact source line: pane=%d selected=%d diff=%+v", m.pane, m.selected, m.diff)
	}
	m.inDiff = false
	m.inThread = true
	m.pane = reviewThreads
	m.threads[0].IsOutdated = true
	if m.actionAvailable("github.thread.openDiff") {
		t.Fatal("outdated source was offered as current")
	}
}

func TestGitHubSignInWorksFromEmptyPromptWithoutStealingText(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/sample-org/another-repo/pull/31")
	_ = app.github.open("")
	app.state = stateGitHub
	next, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	app = next.(AppModel)
	if cmd == nil {
		t.Fatal("Ctrl+L did not launch GitHub CLI authentication")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	app = next.(AppModel)
	if app.github.prompt.Value() != "L" {
		t.Fatalf("sign-in consumed a character from the pull reference input: %q", app.github.prompt.Value())
	}
}

func TestGitHubNoPhantomEmptyDraftAndSafeSourceText(t *testing.T) {
	m := reviewFixture(t)
	if err := m.saveDraft(); err != nil {
		t.Fatal(err)
	}
	if err := m.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	if m.status != "" {
		t.Fatalf("empty draft incorrectly announced as restored: %q", m.status)
	}
	s := githubText("source\u202e hidden \u2066override\u2069")
	for _, r := range s {
		if r == '\u202e' || r == '\u2066' || r == '\u2069' {
			t.Fatalf("Unicode directional control passed into terminal: %q", s)
		}
	}
}

// Independently fetched sections may contain useful partial data. Report
// failures alongside it instead of replacing them with false empty states.
func TestGitHubPartialCheckAndThreadFailuresRemainVisible(t *testing.T) {
	for _, scenario := range []struct {
		pane           reviewPane
		failedKind     string
		successfulKind string
		successfulData any
	}{
		{reviewChecks, "statuses", "checks", []github.Check{{Name: "CI/build", Conclusion: "success"}}},
		{reviewThreads, "review-comments", "threads", []github.Thread{{ID: "thread-1", Path: "src/new.go"}}},
		{reviewConversation, "reviews", "conversation", []github.Conversation{{Body: "One note"}}},
	} {
		t.Run(scenario.failedKind, func(t *testing.T) {
			m := reviewFixture(t)
			_ = m.showPane(scenario.pane)
			next, _ := m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", kind: scenario.failedKind, sequence: m.requestSequence[scenario.failedKind], err: errors.New("missing required GitHub permission")})
			m = next
			if m.err == nil {
				t.Fatal("initial fetch failure disappeared")
			}
			next, _ = m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", kind: scenario.successfulKind, sequence: m.requestSequence[scenario.successfulKind], data: scenario.successfulData})
			m = next
			if m.err == nil || !strings.Contains(m.err.Error(), scenario.failedKind) {
				t.Fatalf("successful sibling masked missing data: %+v", m.err)
			}
			if m.loading != "" {
				t.Fatalf("spinner never stopped after responses: %q", m.loading)
			}
		})
	}
}

func TestThreadSourceLoadingCancelNeverTeleportsToDiff(t *testing.T) {
	m := reviewFixture(t)
	line := 13
	m.pane = reviewThreads
	m.inThread = true
	m.threads = []github.Thread{{ID: "thread-9", Path: "src/fixture.go", Line: &line}}
	command := m.openThreadSource()
	if command == nil || m.pendingJump == nil {
		t.Fatal("thread source load missing")
	}
	m, _ = m.updateKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.pendingJump != nil {
		t.Fatal("cancelled thread navigation remains armed")
	}
	next, _ := m.update(githubLoadedMsg{generation: m.generation, ref: m.ref, head: "current-head", kind: "files", sequence: m.requestSequence["files"], data: []github.File{{Filename: "src/fixture.go", Patch: "@@ -13 +13 @@\n-old\n+replacement"}}})
	m = next
	if m.inDiff || m.pane != reviewThreads {
		t.Fatal("late source result teleported user after Esc")
	}
}
