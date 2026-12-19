package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/github"
	"github.com/joshan-kana/vela/apps/tui/statefile"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestQuickActionExclusiveAcrossIndependentTerminals(t *testing.T) {
	if os.Getenv("VELA_ACTION_CHILD") == "1" {
		fmt.Println("ready")
		var signal string
		if _, err := fmt.Fscan(os.Stdin, &signal); err != nil || signal != "go" {
			t.Fatalf("could not start competing action: %v", err)
		}
		client := ytcli.NewClient()
		client.SetCredentials(os.Getenv("VELA_MOCK_URL"), "account-token")
		action := config.ActionConfig{Name: "Note", Commands: []config.ActionCommand{{Type: "comment", Value: "one submission"}}}
		if err := executeAction(client, "CASE-8", action); err != nil &&
			!errors.Is(err, statefile.ErrBusy) && !strings.Contains(err.Error(), "unfinished quick action") {
			t.Fatal(err)
		}
		fmt.Println("done")
		return
	}

	dir := t.TempDir()
	var posts atomic.Int32
	sent := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		posts.Add(1)
		select {
		case sent <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	defer releaseOnce.Do(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	type processEvent struct {
		child int
		line  string
	}
	events := make(chan processEvent, 8)
	children := make([]*exec.Cmd, 2)
	inputs := make([]io.WriteCloser, 2)
	waited := make([]bool, 2)
	defer func() {
		cancel()
		for i, child := range children {
			if child != nil && !waited[i] {
				_ = child.Wait()
			}
		}
	}()
	for i := range children {
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestQuickActionExclusiveAcrossIndependentTerminals$")
		child.Env = append(os.Environ(), "VELA_ACTION_CHILD=1", "VELA_MOCK_URL="+server.URL,
			"XDG_STATE_HOME="+dir, "XDG_CONFIG_HOME="+dir)
		stdout, err := child.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		input, err := child.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		children[i] = child
		inputs[i] = input
		go func(index int) {
			scanner := bufio.NewScanner(stdout)
			for scanner.Scan() {
				line := scanner.Text()
				if line == "ready" || line == "done" {
					events <- processEvent{child: index, line: line}
				}
			}
		}(i)
	}

	ready := make(map[int]bool)
	for len(ready) < len(children) {
		select {
		case event := <-events:
			if event.line != "ready" || ready[event.child] {
				t.Fatalf("unexpected child readiness: %+v", event)
			}
			ready[event.child] = true
		case <-ctx.Done():
			t.Fatalf("competing terminals were not ready: %v", ctx.Err())
		}
	}
	for _, input := range inputs {
		if _, err := io.WriteString(input, "go\n"); err != nil {
			t.Fatal(err)
		}
		if err := input.Close(); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-sent:
	case <-ctx.Done():
		t.Fatalf("no action reached YouTrack: %v", ctx.Err())
	}
	// The losing process must finish before the winning request is acknowledged.
	select {
	case event := <-events:
		if event.line != "done" {
			t.Fatalf("unexpected competing action result: %+v", event)
		}
	case <-ctx.Done():
		t.Fatalf("second terminal never rejected the concurrent write: %v", ctx.Err())
	}
	releaseOnce.Do(func() { close(release) })
	select {
	case event := <-events:
		if event.line != "done" {
			t.Fatalf("unexpected winning action result: %+v", event)
		}
	case <-ctx.Done():
		t.Fatalf("winning terminal never completed: %v", ctx.Err())
	}
	for i, child := range children {
		if err := child.Wait(); err != nil {
			t.Fatalf("terminal %d failed: %v", i, err)
		}
		waited[i] = true
	}
	if got := posts.Load(); got != 1 {
		t.Fatalf("two terminal processes sent %d writes for one action", got)
	}
}

func TestQuickRecoveryRequiresExactExecutionIdentity(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://youtrack.example.test", "account")
	initial := quickActionAttempt{Version: 1, AttemptID: "first", Name: "Same", Unknown: true, Commands: []config.ActionCommand{{Type: "comment", Value: "same"}}}
	if err := writeQuickAction(client, "CASE-8", &initial); err != nil {
		t.Fatal(err)
	}
	if err := clearQuickAction(client, "CASE-8", &initial); err != nil {
		t.Fatal(err)
	}
	newer := initial
	newer.AttemptID = "second"
	if err := writeQuickAction(client, "CASE-8", &newer); err != nil {
		t.Fatal(err)
	}
	if err := resolveQuickAction(client, "CASE-8", "discard", initial); err == nil {
		t.Fatal("stale recovery cleared a different execution with the same payload")
	}
	saved, exists, err := readQuickAction(client, "CASE-8")
	if err != nil || !exists || saved.AttemptID != "second" {
		t.Fatalf("newer action was lost: %+v %v %v", saved, exists, err)
	}
}

func TestGitHubDraftRejectsStaleEditorsAndPreservesUncertainOutcome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	ref := github.Ref{Owner: "example", Repo: "repo", Number: 31}
	first := newGithubModel()
	first.account, first.ref = "reviewer", ref
	first.draft.Body = "Unconfirmed approval"
	first.uncertain = "review"
	if err := first.saveDraft(); err != nil {
		t.Fatal(err)
	}

	second := newGithubModel()
	second.account, second.ref = "reviewer", ref
	second.pull = &github.Pull{Number: 31, Head: github.Head{SHA: "abc"}}
	if err := second.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	first.draft.Body = "First terminal's subsequent change"
	if err := first.saveDraft(); err != nil {
		t.Fatal(err)
	}
	second.draft.Body = "Stale second terminal"
	second.uncertain = ""
	if err := second.saveDraft(); err == nil {
		t.Fatal("stale GitHub editor overwrote the unknown write outcome")
	}

	restored := newGithubModel()
	restored.account, restored.ref = "reviewer", ref
	restored.pull = &github.Pull{Number: 31, Head: github.Head{SHA: "abc"}}
	if err := restored.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	if restored.uncertain != "review" || restored.draft.Body != first.draft.Body {
		t.Fatalf("GitHub recovery was lost: uncertain=%q body=%q", restored.uncertain, restored.draft.Body)
	}
}

func TestCommentDraftRejectsStaleEditorAndRetainsUnknownOutcome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	server, target := "https://youtrack.test#account", "CASE-6:"
	var firstRev string
	first := commentDraft{Version: 1, Text: "first text", Uncertain: false}
	if err := saveDraftVersion(server, "comment", target, first, &firstRev); err != nil {
		t.Fatal(err)
	}
	var old commentDraft
	_, oldRev, err := loadDraftVersion(server, "comment", target, &old)
	if err != nil {
		t.Fatal(err)
	}
	first.Uncertain = true
	if err := saveDraftVersion(server, "comment", target, first, &firstRev); err != nil {
		t.Fatal(err)
	}
	old.Text = "stale text"
	if err := saveDraftVersion(server, "comment", target, old, &oldRev); err == nil {
		t.Fatal("stale editor erased a comment's unknown outcome")
	}
	var recovered commentDraft
	if _, _, err := loadDraftVersion(server, "comment", target, &recovered); err != nil {
		t.Fatal(err)
	}
	if !recovered.Uncertain || recovered.Text != "first text" {
		t.Fatalf("lost comment recovery: %+v", recovered)
	}
}

func TestWorkEntryCannotOverlapOrClearANewerAttempt(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://youtrack.test", "account")
	var firstID string
	if err := persistWorkIntent(client, "CASE-4", workIntent{Minutes: 30, Comment: "first"}, &firstID); err != nil {
		t.Fatal(err)
	}
	if err := persistWorkIntent(client, "CASE-4", workIntent{Minutes: 90, Comment: "second"}); err == nil {
		t.Fatal("second time entry replaced the first unconfirmed entry")
	}
	if err := clearWorkIntent(client, "CASE-4", "wrong execution"); err == nil {
		t.Fatal("incorrect completion cleared a time entry")
	}
	if err := clearWorkIntent(client, "CASE-4", firstID); err != nil {
		t.Fatal(err)
	}
	var nextID string
	if err := persistWorkIntent(client, "CASE-4", workIntent{Minutes: 90, Comment: "second"}, &nextID); err != nil {
		t.Fatal(err)
	}
	if err := clearWorkIntent(client, "CASE-4", firstID); err == nil {
		t.Fatal("late completion cleared the newer time entry")
	}
	saved, exists, err := readWorkIntent(client, "CASE-4")
	if err != nil || !exists || saved.AttemptID != nextID {
		t.Fatalf("new work entry lost: %+v %v %v", saved, exists, err)
	}
}

func TestAttachmentIntentCannotOverlapOrClearANewerAttempt(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	server, target := "https://youtrack.test#account", "CASE-12"
	first := attachmentIntent{Version: 1, AttemptID: "upload-one", Filename: "same.png"}
	if err := saveDraftOnlyIfAbsent(server, "attachment-attempt", target, first); err != nil {
		t.Fatal(err)
	}
	if err := saveDraftOnlyIfAbsent(server, "attachment-attempt", target, first); err == nil {
		t.Fatal("overlapping attachment POST had no guard")
	}
	client := ytcli.NewClient()
	client.SetCredentials("https://youtrack.test", "account")
	// Use the actual account key to test the same canonical identity.
	account := client.AccountStorageKey()
	if err := saveDraftOnlyIfAbsent(account, "attachment-attempt", target, first); err != nil {
		t.Fatal(err)
	}
	if err := clearAttachmentIntent(client, target, "wrong-upload"); err == nil {
		t.Fatal("wrong upload cleared marker")
	}
	if err := clearAttachmentIntent(client, target, "upload-one"); err != nil {
		t.Fatal(err)
	}
	next := first
	next.AttemptID = "upload-two"
	if err := saveDraftOnlyIfAbsent(account, "attachment-attempt", target, next); err != nil {
		t.Fatal(err)
	}
	if err := clearAttachmentIntent(client, target, "upload-one"); err == nil {
		t.Fatal("old acknowledgement cleared next upload")
	}
}

func TestRecoveryDisplaysPendingOperationAtCompactSize(t *testing.T) {
	model := AppModel{width: 45, height: 16, cfg: &config.Config{}, quickRecovery: &quickRecoveryState{
		issue: "CASE-5", attempt: quickActionAttempt{Version: 1, AttemptID: "x", Unknown: true, Name: "Reminder",
			Commands: []config.ActionCommand{{Type: "comment", Value: "The deployment is blocked"}}},
	}}
	view := stripAnsi(model.renderQuickRecovery())
	if !strings.Contains(view, "Value: The deployment") {
		t.Fatalf("recovery does not identify the operation to verify: %q", view)
	}
}

func TestCommentIntentIsPersistedBeforeAnyPost(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "commenter")
	model := newDetailModel(client, &config.Config{})
	model.issue = &ytcli.Issue{IDReadable: "TEST-1"}
	model.issueKey = "TEST-1"
	model.mode = modeCommentInput
	model.loading = false
	model.openCommentDraft("")
	if model.commentDraftUnavailable {
		t.Fatalf("draft unavailable: %s", model.commentDraftWarning)
	}
	model.commentInput.SetValue("Write must be recoverable")
	next, cmd := model.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil || !next.loading {
		t.Fatalf("comment submission not queued: %v", next.err)
	}
	if posts.Load() != 0 {
		t.Fatal("network request sent before intent inspection")
	}
	var intent commentDraft
	exists, err := loadDraft(next.commentDraftServer, "comment", next.commentDraftTarget, &intent)
	if err != nil || !exists || !intent.Uncertain || intent.Text != "Write must be recoverable" {
		t.Fatalf("comment was not recoverable before network call: %+v, %v, %v", intent, exists, err)
	}
	result := cmd().(detailActionFinishedMsg)
	if result.err != nil || posts.Load() != 1 {
		t.Fatalf("comment request failed unexpectedly: %+v %d", result, posts.Load())
	}
}

func TestCreateIntentIsPersistedBeforeAnyPost(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("{\"idReadable\":\"TEST-20\"}"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "creator")
	form := newFormModel(client, nil)
	_ = form.setupForm("TEST")
	form.projects = []ytcli.Project{{ID: "0-1", ShortName: "TEST"}}
	form.projectIndex = 0
	form.projectFieldsSeen["TEST"] = true
	form.summaryInput.SetValue("Crash-safe new issue")
	next, cmd := form.submitForm()
	if cmd == nil || !next.loading {
		t.Fatalf("creation was not queued: %v", next.err)
	}
	if posts.Load() != 0 {
		t.Fatal("issue was created before durable recovery intent")
	}
	var intent issueFormDraft
	exists, err := loadDraft(next.draftServer, "issue", next.draftTarget, &intent)
	if err != nil || !exists || !intent.Uncertain || intent.Summary != "Crash-safe new issue" {
		t.Fatalf("issue create was not recoverable before network: %+v %v %v", intent, exists, err)
	}
}

func TestCommentCannotSubmitWithoutDurableRecoveryStorage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", file)
	client := ytcli.NewClient()
	client.SetCredentials("https://example.youtrack.test", "commenter")
	model := newDetailModel(client, nil)
	model.issue = &ytcli.Issue{IDReadable: "TEST-9"}
	model.issueKey = "TEST-9"
	model.mode = modeCommentInput
	model.loading = false
	model.openCommentDraft("")
	model.commentInput.SetValue("must not be sent")
	next, cmd := model.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || !next.errPopupShow {
		t.Fatal("comment submission queued without recoverable storage")
	}
}

func TestCompactSortBackClickable(t *testing.T) {
	cfg := &config.Config{SortColumn: "Summary", SortDirection: "asc"}
	model := AppModel{state: stateIssues, cfg: cfg, width: 45, height: 16}
	model.issues = newIssuesModel(nil, cfg)
	model.issues.width, model.issues.height = 41, 13
	model.issues.loading = false
	model.issues.sortMode = true
	next, _ := model.handleMouse(sortControlClick(t, model, " Back"))
	if next.(AppModel).issues.sortMode {
		t.Fatal("Back control is not clickable in the compact centered dialog")
	}
}
