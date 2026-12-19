package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueCreatedByQueuedFormStaysOnOriginalAccount(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	var aWrites, bRequests atomic.Int64
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer creator-a" {
			t.Errorf("unexpected credentials on originating account: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/admin/projects":
			_, _ = w.Write([]byte(`[{"id":"0-14","shortName":"test"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/issues":
			var body struct {
				Summary string `json:"summary"`
				Project struct {
					ID string `json:"id"`
				} `json:"project"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("invalid create request: %v", err)
			}
			if body.Summary != "Account A issue" || body.Project.ID != "0-14" {
				t.Errorf("unexpected submitted data: %+v", body)
			}
			aWrites.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"idReadable":"test-8","id":"2-8"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bRequests.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"idReadable":"wrong-8"}`))
	}))
	defer serverB.Close()

	client := ytcli.NewClient()
	client.SetCredentials(serverA.URL, "creator-a")
	form := newFormModel(client, nil)
	form.width, form.height = 100, 30
	_ = form.setupForm("test")
	form.projects = []ytcli.Project{{ID: "0-14", ShortName: "test"}}
	form.projectIndex = 0
	form.projectFieldsSeen["test"] = true
	form.summaryInput.SetValue("Account A issue")

	next, cmd := form.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil || !next.loading || next.err != nil {
		t.Fatalf("submit did not queue a request: loading=%v error=%v", next.loading, next.err)
	}
	client.SetCredentials(serverB.URL, "creator-b")
	result, ok := cmd().(formSubmittedMsg)
	if !ok || result.err != nil || result.issueID != "test-8" || result.generation != next.generation {
		t.Fatalf("form did not preserve the completed request identity: %#v", result)
	}
	next, cmd = next.Update(result)
	if cmd == nil || next.loading {
		t.Fatal("success did not complete form and schedule navigation")
	}
	if aWrites.Load() != 1 || bRequests.Load() != 0 {
		t.Fatalf("queued form crossed accounts: A writes %d, B requests %d", aWrites.Load(), bRequests.Load())
	}
}
