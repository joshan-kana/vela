package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestHierarchyNavigationNeverOffersUnsupportedLinkDeletion(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	app := populatedDetailApp(120, 36)
	app.detail.client.SetCredentials(server.URL, "synthetic")
	app.detail.issue.Parent.Issues[0].ID = "parent-20"
	app.detail.issue.Subtasks.Issues[0].ID = "child-21"
	app.detail.updateViewportContents()
	app.detail.activeViewport = 2
	for _, name := range []string{"DEMO-20", "DEMO-21"} {
		index := -1
		for i, row := range app.detail.linkedIssues {
			if row.idReadable == name {
				index = i
				break
			}
		}
		if index < 0 {
			t.Fatalf("navigation lost hierarchy record %s", name)
		}
		app.detail.linksCursor = index
		if app.actionAvailable("detail.delete") {
			t.Fatalf("Delete advertised for non-deletable hierarchy %s", name)
		}
		next, cmd := app.detail.performNormalAction("detail.delete")
		if next.mode != modeNormal || cmd != nil {
			t.Fatalf("Delete opened a confirmation for %s", name)
		}
		// Even a stale confirmation must not issue a request.
		next.mode = modeDeleteLinkConfirm
		next, cmd = next.updateRelationshipDeleteMode(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}, next.client)
		if cmd != nil || next.loading || next.mode != modeNormal {
			t.Fatalf("stale Delete confirmation dispatched for %s", name)
		}
		// Hierarchy remains actionable as navigation.
		app.detail.mode = modeNormal
		_, cmd = app.detail.activateSelectedDetailItem()
		if cmd == nil {
			t.Fatalf("hierarchy %s can no longer be opened", name)
		}
		route, ok := cmd().(pushStateMsg)
		if !ok || route.data != name {
			t.Fatalf("hierarchy %s opened %#v", name, route)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("nondeletable hierarchy sent %d requests", requests.Load())
	}
}

func TestRealRelationshipDeletionRemainsAvailable(t *testing.T) {
	var requests atomic.Int32
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		path = r.URL.Path
		if r.Method != http.MethodDelete {
			t.Errorf("unexpected method: %s", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	app := populatedDetailApp(120, 36)
	app.detail.client.SetCredentials(server.URL, "synthetic")
	app.detail.activeViewport = 2
	app.detail.linkedIssues = []linkedIssue{{
		idReadable: "DEMO-2", linkID: "actual-link", targetIssueID: "target-2",
	}}
	if !app.actionAvailable("detail.delete") {
		t.Fatal("real relationship Delete was hidden")
	}
	m, cmd := app.detail.performNormalAction("detail.delete")
	if cmd != nil || m.mode != modeDeleteLinkConfirm {
		t.Fatal("real relationship did not open confirmation")
	}
	m, cmd = m.updateRelationshipDeleteMode(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}, m.client)
	if cmd == nil || !m.loading {
		t.Fatal("confirmed relationship deletion did not dispatch")
	}
	result, ok := cmd().(detailActionFinishedMsg)
	if !ok || result.err != nil {
		t.Fatalf("real relationship deletion failed: %#v", result)
	}
	if requests.Load() != 1 || !strings.HasSuffix(path, "/links/actual-link/issues/target-2") {
		t.Fatalf("wrong relationship deleted: %d requests to %q", requests.Load(), path)
	}
}
