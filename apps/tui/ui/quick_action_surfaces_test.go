package ui

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestDashboardQuickActionCannotBeSubmittedAgainWhileRunning(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	client, action := quickActionFixture(t, srv.URL, config.ActionCommand{Type: "comment", Value: "once"})
	cfg := &config.Config{Actions: config.ActionsMap{"default": {action}}}
	m := newDashboardModel(client, cfg)
	m.active = panelIssues
	m.issues = []ytcli.Issue{{IDReadable: "FIX-1"}}
	m.actionMode = true
	m.loadingIssues = false
	m.loadingProj = false
	next, first := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if first == nil {
		t.Fatal("dashboard action failed to queue")
	}
	_, second := next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if second != nil {
		second()
		t.Fatal("dashboard queued duplicate while busy")
	}
	if result := first().(dashboardActionFinishedMsg); result.err != nil {
		t.Fatal(result.err)
	}
	if posts.Load() != 1 {
		t.Fatalf("dashboard duplicated action: %d", posts.Load())
	}
}

func TestDetailQuickActionCannotBeSubmittedAgainWhileRunning(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	client, action := quickActionFixture(t, srv.URL, config.ActionCommand{Type: "comment", Value: "once"})
	cfg := &config.Config{Actions: config.ActionsMap{"default": {action}}}
	m := newDetailModel(client, cfg)
	m.issue = &ytcli.Issue{IDReadable: "FIX-1"}
	m.issueKey = "FIX-1"
	m.mode = modeActionSelect
	m.loading = false
	next, first := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if first == nil {
		t.Fatal("detail action failed to queue")
	}
	_, second := next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if second != nil {
		second()
		t.Fatal("detail queued duplicate while busy")
	}
	if result := first().(detailActionFinishedMsg); result.err != nil {
		t.Fatal(result.err)
	}
	if posts.Load() != 1 {
		t.Fatalf("detail duplicated action: %d", posts.Load())
	}
}
