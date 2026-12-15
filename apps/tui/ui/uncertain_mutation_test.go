package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestUnacknowledgedCommentCannotBeSilentlyRepeated(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/issues/DEMO-1/comments" || r.Method != http.MethodPost {
			t.Errorf("unexpected HTTP request: %s %s", r.Method, r.URL.Path)
			http.Error(w, "not found", 404)
			return
		}
		if posts.Add(1) == 1 {
			connection, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("failed to simulate lost acknowledgement: %v", err)
				return
			}
			_ = connection.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"comment-2"}`))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	model := newDetailModel(client, nil)
	model.width, model.height = 45, 16
	model.issueKey = "DEMO-1"
	model.issue = &ytcli.Issue{IDReadable: "DEMO-1", Summary: "Independent fixture"}
	model.loading = false
	model.mode = modeCommentInput
	model.openCommentDraft("")
	model.commentInput.SetValue("Please do not duplicate me")
	first, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("first comment was not submitted")
	}
	model, _ = first.Update(cmd())
	if !model.commentUncertain || !model.errPopupShow || posts.Load() != 1 {
		t.Fatalf("lost acknowledgement not marked unknown: uncertain=%v posts=%d", model.commentUncertain, posts.Load())
	}
	var draft commentDraft
	exists, err := loadDraft(client.AccountStorageKey(), "comment", "DEMO-1:", &draft)
	if err != nil || !exists || !draft.Uncertain || draft.Text != "Please do not duplicate me" {
		t.Fatalf("unknown outcome was not persisted safely: %+v exists=%v err=%v", draft, exists, err)
	}
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = next
	model, cmd = model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || !model.commentRetryConfirm || posts.Load() != 1 {
		t.Fatal("second Ctrl+S repeated a possibly committed comment")
	}
	if !strings.Contains(stripAnsi(model.View()), "Comment outcome unknown") {
		t.Fatal("compact retry confirmation is invisible")
	}
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !model.commentUncertain || model.commentRetryConfirm || posts.Load() != 1 {
		t.Fatal("cancelled confirmation changed the server or discarded uncertainty")
	}

	// Restart/opening the saved composer must also keep the duplicate guard.
	recovered := newDetailModel(client, nil)
	recovered.width, recovered.height = 45, 16
	recovered.issueKey = "DEMO-1"
	recovered.issue = &ytcli.Issue{IDReadable: "DEMO-1"}
	recovered.loading = false
	recovered.mode = modeCommentInput
	recovered.openCommentDraft("")
	if !recovered.commentUncertain || recovered.commentInput.Value() != "Please do not duplicate me" {
		t.Fatal("reopened comment draft lost the uncertain server state")
	}
	recovered, _ = recovered.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if !recovered.commentRetryConfirm || posts.Load() != 1 {
		t.Fatal("reopened uncertain comment bypassed confirmation")
	}

	recovered, cmd = recovered.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd == nil {
		t.Fatal("user-confirmed retry was not dispatched")
	}
	recovered, _ = recovered.Update(cmd())
	if recovered.commentUncertain || posts.Load() != 2 || recovered.commentInput.Value() != "" {
		t.Fatalf("explicit retry did not complete correctly: uncertain=%v posts=%d text=%q", recovered.commentUncertain, posts.Load(), recovered.commentInput.Value())
	}
	_, err = loadDraft(client.AccountStorageKey(), "comment", "DEMO-1:", &draft)
	if err != nil {
		t.Fatal(err)
	}
}

func TestUncertainIssueCreationDraftSurvivesReopen(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://independent.example.test", "fixture")
	original := newFormModel(client, nil)
	original.setupForm("FLEX")
	original.projects = []ytcli.Project{{ID: "0-10", ShortName: "FLEX"}}
	original.projectFieldsSeen["FLEX"] = true
	original.summaryInput.SetValue("Submitted, maybe committed")
	original.uncertainSubmission = true
	if err := original.persistDraft(); err != nil {
		t.Fatal(err)
	}
	recovered := newFormModel(client, nil)
	recovered.setupForm("FLEX")
	recovered.projects = []ytcli.Project{{ID: "0-10", ShortName: "FLEX"}}
	recovered.projectFieldsSeen["FLEX"] = true
	recovered.applyPendingDraft()
	if !recovered.uncertainSubmission || recovered.summaryInput.Value() != "Submitted, maybe committed" {
		t.Fatal("reopened issue draft lost the unknown mutation outcome")
	}
	recovered, _ = recovered.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if !recovered.confirmRetry {
		t.Fatal("reopened create permitted a repeated write without confirmation")
	}
}
