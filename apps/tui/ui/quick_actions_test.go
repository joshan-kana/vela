package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func quickActionFixture(t *testing.T, server string, commands ...config.ActionCommand) (*ytcli.Client, config.ActionConfig) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials(server, "fixture-account")
	return client, config.ActionConfig{Name: "Batch", Shortcut: "z", Commands: commands}
}

func TestQuickActionsRejectSecondKeypressWhileFirstRequestRuns(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	client, action := quickActionFixture(t, srv.URL, config.ActionCommand{Type: "comment", Value: "once"})
	cfg := &config.Config{Actions: config.ActionsMap{"default": {action}}}
	m := newIssuesModel(client, cfg)
	m.loading = false
	m.actionMode = true
	m.visibleIssueIDs = []string{"ABC-2"}
	m.table.SetRows([]table.Row{{"ABC-2"}})
	m.table.SetCursor(0)
	next, first := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if first == nil {
		t.Fatal("initial click lost")
	}
	_, second := next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if second != nil {
		second()
		t.Fatal("second Enter queued a duplicate command")
	}
	if result := first().(actionFinishedMsg); result.err != nil {
		t.Fatal(result.err)
	}
	if posts.Load() != 1 {
		t.Fatalf("expected exactly 1 POST, received %d", posts.Load())
	}
	_, exists, err := readQuickAction(client, "ABC-2")
	if err != nil || exists {
		t.Fatalf("successful action left checkpoint: %t %v", exists, err)
	}
}

func TestQuickActionUnknownResultBlocksAutomaticRetryAfterRestart(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		c, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = c.Close()
	}))
	defer srv.Close()
	client, action := quickActionFixture(t, srv.URL, config.ActionCommand{Type: "comment", Value: "important"})
	if err := executeAction(client, "ABC-2", action); err == nil {
		t.Fatal("lost acknowledgement accepted as success")
	}
	attempt, exists, err := readQuickAction(client, "ABC-2")
	if err != nil || !exists || !attempt.Unknown || attempt.Next != 0 {
		t.Fatalf("missing uncertain checkpoint: %+v %t %v", attempt, exists, err)
	}
	restored := ytcli.NewClient()
	restored.SetCredentials(srv.URL, "fixture-account")
	if err := executeAction(restored, "ABC-2", action); err == nil {
		t.Fatal("restarted action silently retried unknown request")
	}
	if posts.Load() != 1 {
		t.Fatalf("duplicate POST after restart: %d", posts.Load())
	}
	if err := resolveQuickAction(restored, "ABC-2", "applied", attempt); err != nil {
		t.Fatal(err)
	}
	_, exists, err = readQuickAction(restored, "ABC-2")
	if err != nil || exists {
		t.Fatalf("finished recovery not removed: %t %v", exists, err)
	}
	if posts.Load() != 1 {
		t.Fatalf("skipping verified applied command sent duplicate: %d", posts.Load())
	}
}

func TestQuickActionPartiallyRejectedBatchDoesNotReplayCompletedSteps(t *testing.T) {
	var mu sync.Mutex
	counts := map[string]int{}
	rejectSecond := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		counts[body.Text]++
		if body.Text == "two" && rejectSecond {
			rejectSecond = false
			http.Error(w, "definitely rejected", 400)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	client, action := quickActionFixture(t, srv.URL,
		config.ActionCommand{Type: "comment", Value: "one"},
		config.ActionCommand{Type: "comment", Value: "two"},
		config.ActionCommand{Type: "comment", Value: "three"},
	)
	if err := executeAction(client, "ABC-2", action); err == nil {
		t.Fatal("batch should have failed at step two")
	}
	attempt, exists, err := readQuickAction(client, "ABC-2")
	if err != nil || !exists || attempt.Next != 1 || attempt.Unknown {
		t.Fatalf("expected definitely rejected step 2 after step 1: %+v %t %v", attempt, exists, err)
	}
	if err := executeAction(client, "ABC-2", action); err == nil {
		t.Fatal("fresh batch must be blocked while recovery remains")
	}
	if err := resolveQuickAction(client, "ABC-2", "retry", attempt); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if counts["one"] != 1 || counts["two"] != 2 || counts["three"] != 1 {
		t.Fatalf("partial batch replayed completed commands or lost remaining ones: %v", counts)
	}
	_, exists, err = readQuickAction(client, "ABC-2")
	if err != nil || exists {
		t.Fatalf("successful resume left checkpoint %t %v", exists, err)
	}
}

func TestQuickRecoveryModalIsAccessibleFromAllIssueSurfaces(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "test")
	checkpoint := quickActionAttempt{Version: 1, Name: "Review", Commands: []config.ActionCommand{{Type: "comment", Value: "note"}}, Unknown: true}
	if err := writeQuickAction(client, "ABC-2", &checkpoint); err != nil {
		t.Fatal(err)
	}
	for _, surface := range []State{stateIssues, stateDashboard, stateDetail} {
		app := NewAppModel("")
		app.client = client
		app.cfg = &config.Config{}
		app.state = surface
		app.width, app.height = 80, 24
		switch surface {
		case stateIssues:
			app.issues = newIssuesModel(client, app.cfg)
			app.issues.loading = false
			app.issues.visibleIssueIDs = []string{"ABC-2"}
			app.issues.table.SetRows([]table.Row{{"ABC-2"}})
			app.issues.table.SetCursor(0)
		case stateDashboard:
			app.dashboard = newDashboardModel(client, app.cfg)
			app.dashboard.active = panelIssues
			app.dashboard.loadingIssues = false
			app.dashboard.issues = []ytcli.Issue{{IDReadable: "ABC-2"}}
		case stateDetail:
			app.detail = newDetailModel(client, app.cfg)
			app.detail.issue = &ytcli.Issue{IDReadable: "ABC-2"}
			app.detail.issueKey = "ABC-2"
			app.detail.loading = false
		}
		id := map[State]string{stateIssues: "issues.actionRecover", stateDashboard: "dashboard.actionRecover", stateDetail: "detail.actionRecover"}[surface]
		if !app.actionAvailable(id) {
			t.Errorf("%s recovery action unavailable", surface)
		}
		app.performAction(id)
		if app.quickRecovery == nil {
			t.Fatalf("%s has no recovery modal", surface)
		}
		if !strings.Contains(stripAnsi(app.renderQuickRecovery()), "Outcome unknown") {
			t.Fatalf("%s hidden recovery reason", surface)
		}
		app.handleQuickRecoveryKey(tea.KeyMsg{Type: tea.KeyEsc})
		if app.quickRecovery != nil {
			t.Errorf("%s Esc did not close recovery", surface)
		}
	}
}

func TestQuickRecoveryNeedsExplicitConfirmationBeforeAnyResume(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "test")
	checkpoint := quickActionAttempt{Version: 1, Name: "Review", Commands: []config.ActionCommand{{Type: "comment", Value: "note"}}, Unknown: true}
	if err := writeQuickAction(client, "ABC-2", &checkpoint); err != nil {
		t.Fatal(err)
	}
	app := AppModel{client: client, cfg: &config.Config{}, state: stateIssues,
		quickRecovery: &quickRecoveryState{issue: "ABC-2", attempt: checkpoint}}
	if cmd := app.handleQuickRecoveryKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")}); cmd != nil {
		t.Fatal("retry started before confirmation")
	}
	if app.quickRecovery.decision != "retry" {
		t.Fatal("retry choice did not set confirmation")
	}
	if cmd := app.handleQuickRecoveryKey(tea.KeyMsg{Type: tea.KeyEsc}); cmd != nil || app.quickRecovery.decision != "" {
		t.Fatal("cancelling recovery confirmation did not preserve checkpoint")
	}
	if _, exists, err := readQuickAction(client, "ABC-2"); err != nil || !exists {
		t.Fatalf("cancel unexpectedly deleted checkpoint: %t %v", exists, err)
	}
}

func TestQuickRecoveryRejectsAStaleInspectedCheckpoint(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "account")
	first := quickActionAttempt{Version: 1, Name: "First",
		Commands: []config.ActionCommand{{Type: "comment", Value: "first"}, {Type: "comment", Value: "second"}},
		Next:     0, Unknown: true}
	if err := writeQuickAction(client, "CASE-8", &first); err != nil {
		t.Fatal(err)
	}
	newer := first
	newer.Next = 1
	newer.Unknown = false
	if err := writeQuickAction(client, "CASE-8", &newer); err != nil {
		t.Fatal(err)
	}
	if err := resolveQuickAction(client, "CASE-8", "applied", first); err == nil {
		t.Fatal("stale recovery skipped a step the user had not inspected")
	}
	saved, exists, err := readQuickAction(client, "CASE-8")
	if err != nil || !exists || saved.Next != 1 || saved.Unknown {
		t.Fatalf("stale recovery changed checkpoint: %+v %t %v", saved, exists, err)
	}
}

func TestInvalidQuickActionHasNoAmbiguousWriteMarker(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "account")
	err := executeAction(client, "CASE-8", config.ActionConfig{Name: "Unknown",
		Commands: []config.ActionCommand{{Type: "not-supported"}}})
	if err == nil {
		t.Fatal("unknown command accepted")
	}
	_, exists, loadErr := readQuickAction(client, "CASE-8")
	if loadErr != nil || exists {
		t.Fatalf("invalid action left a phantom checkpoint: %v %t", loadErr, exists)
	}
}

func TestRecoveryHelpOnlyOffersExecutableCommands(t *testing.T) {
	rec := quickActionAttempt{Version: 1, Name: "Review",
		Commands: []config.ActionCommand{{Type: "comment", Value: "text"}}, Unknown: true}
	model := AppModel{state: stateIssues, cfg: &config.Config{},
		quickRecovery: &quickRecoveryState{issue: "EX-1", attempt: rec}}
	if model.actionAvailable("quick-recovery.confirm") {
		t.Fatal("Help advertises Confirm without a pending recovery decision")
	}
	if !model.actionAvailable("quick-recovery.retry") || !model.actionAvailable("quick-recovery.cancel") {
		t.Fatal("Help hides choices that can execute")
	}
	model.quickRecovery.decision = "retry"
	if !model.actionAvailable("quick-recovery.confirm") ||
		model.actionAvailable("quick-recovery.retry") ||
		model.actionAvailable("quick-recovery.discard") {
		t.Fatal("Help offered inactive choices instead of pending confirmation")
	}
	model.quickRecovery.busy = true
	if model.actionAvailable("quick-recovery.confirm") || model.actionAvailable("quick-recovery.cancel") {
		t.Fatal("Help advertised actions during an in-flight recovery")
	}
}

func TestUnsupportedCustomFieldQuickActionCannotClaimUncertainWrite(t *testing.T) {
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write([]byte(`{"customFields":[{"name":"Tags","$type":"MultiEnumIssueCustomField","value":[]}]}`))
	}))
	defer server.Close()
	client, action := quickActionFixture(t, server.URL, config.ActionCommand{Type: "update_field", Field: "Tags", Value: "New"})
	if err := executeAction(client, "EX-12", action); err == nil {
		t.Fatal("unsupported field type was accepted")
	}
	checkpoint, exists, err := readQuickAction(client, "EX-12")
	if err != nil || !exists || checkpoint.Unknown || checkpoint.Next != 0 || posts.Load() != 0 {
		t.Fatalf("read-only preflight failure claimed an uncertain mutation: %+v exists=%v err=%v writes=%d", checkpoint, exists, err, posts.Load())
	}
	if err := resolveQuickAction(client, "EX-12", "discard", checkpoint); err != nil {
		t.Fatalf("unsupported quick action recovery cannot be safely discarded: %v", err)
	}
	if _, exists, err := readQuickAction(client, "EX-12"); err != nil || exists {
		t.Fatalf("discard left quick action recovery blocked: %v, exists=%v", err, exists)
	}
}
