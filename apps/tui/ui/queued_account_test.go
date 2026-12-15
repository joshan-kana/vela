package ui

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestQueuedIssueActionWritesOnlyToAccountThatRequestedIt(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var aWrites, bWrites atomic.Int64
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues/EX-8/comments" || r.Header.Get("Authorization") != "Bearer account-a" {
			t.Errorf("unexpected account A request: %s %s auth=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		aWrites.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer a.Close()
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bWrites.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer b.Close()

	client := ytcli.NewClient()
	client.SetCredentials(a.URL, "account-a")
	action := config.ActionConfig{Name: "Comment", Commands: []config.ActionCommand{{Type: "comment", Value: "test"}}}
	cfg := &config.Config{Actions: config.ActionsMap{"default": {action}}}
	model := newIssuesModel(client, cfg)
	model.projectCode = "EX"
	model.actionMode = true
	model.loading = false
	model.visibleIssueIDs = []string{"EX-8"}
	model.width, model.height = 100, 30
	model.updateTableColumns()
	row := make(table.Row, len(model.visibleFields))
	row[0] = "EX-8"
	model.table.SetRows([]table.Row{row})
	model.table.SetCursor(0)

	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("action was not queued")
	}
	// The queue can execute after account selection has changed.
	client.SetCredentials(b.URL, "account-b")
	result, ok := cmd().(actionFinishedMsg)
	if !ok || result.err != nil {
		t.Fatalf("queued action failed: %#v", result)
	}
	if aWrites.Load() != 1 || bWrites.Load() != 0 {
		t.Fatalf("write crossed accounts: account A=%d, B=%d", aWrites.Load(), bWrites.Load())
	}
}

func TestQueuedProjectListNeverContactsNewAccount(t *testing.T) {
	var aReads, bReads atomic.Int64
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer account-a" {
			t.Errorf("account A received wrong bearer credentials")
		}
		aReads.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"A","name":"A","shortName":"a"}]`))
	}))
	defer a.Close()
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bReads.Add(1)
		_, _ = w.Write([]byte("[]"))
	}))
	defer b.Close()

	client := ytcli.NewClient()
	client.SetCredentials(a.URL, "account-a")
	cmd := newProjectsModel(client).loadProjectsCmd()
	client.SetCredentials(b.URL, "account-b")
	msg, ok := cmd().(projectsDataMsg)
	if !ok || msg.err != nil {
		t.Fatalf("list command failed: %#v", msg)
	}
	if len(msg.projects) != 1 || msg.projects[0].ShortName != "a" || aReads.Load() != 1 || bReads.Load() != 0 {
		t.Fatalf("queued read crossed accounts: %#v; reads A=%d B=%d", msg, aReads.Load(), bReads.Load())
	}
}
