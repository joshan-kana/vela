package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestCommentDraftSurvivesCancelAndRestart(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://instance-a.example.test", "token")
	old := newDetailModel(client, nil)
	old.width = 92
	old.height = 29
	old.loading = false
	old.issue = &ytcli.Issue{IDReadable: "EX-12", Summary: "Example task"}
	old.mode = modeCommentInput
	old.commentInitialText = ""
	old.openCommentDraft("")
	old.commentInput.SetValue("A comment that should not be lost")
	old.pastedCommentImages = []SelectedFile{{Name: "diagram.png", Bytes: []byte("image data")}}
	next, cmd := old.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyEsc})
	old = next
	if cmd != nil || old.mode != modeNormal {
		t.Fatal("Esc did not close comment editor")
	}
	current := newDetailModel(client, nil)
	current.loading = false
	current.issue = &ytcli.Issue{IDReadable: "EX-12", Summary: "Example task"}
	current.mode = modeCommentInput
	current.openCommentDraft("")
	if !current.commentDraftRestored ||
		current.commentInput.Value() != "A comment that should not be lost" ||
		len(current.pastedCommentImages) != 1 {
		t.Fatal("comment and attachment draft were not restored")
	}
	current.mode = modeCommentInput
	current, cmd = current.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || current.mode != modeCommentInput || !strings.HasSuffix(current.commentInput.Value(), "\n") {
		t.Fatal("Enter should insert a newline rather than submitting a comment")
	}
	current, cmd = current.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil || current.mode != modeCommentInput || !current.loading {
		t.Fatal("Ctrl+S did not initiate comment submission")
	}
}

func TestCommentDraftsAreIsolatedByIssue(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://instance-a.example.test", "token")
	first := newDetailModel(client, nil)
	first.issue = &ytcli.Issue{IDReadable: "EX-1"}
	first.openCommentDraft("")
	first.commentInput.SetValue("Unsent work")
	if err := first.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	second := newDetailModel(client, nil)
	second.issue = &ytcli.Issue{IDReadable: "EX-2"}
	second.openCommentDraft("")
	if second.commentDraftRestored || second.commentInput.Value() != "" {
		t.Fatal("comment from another issue was recovered")
	}
}

func TestClearedRecoveredCommentDraftDoesNotReappear(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://instance-a.example.test", "token")
	open := func() detailModel {
		m := newDetailModel(client, nil)
		m.issue = &ytcli.Issue{IDReadable: "EX-21"}
		m.issueKey = "EX-21"
		m.loading = false
		m.mode = modeCommentInput
		m.commentInput.SetValue("")
		m.commentInitialText = ""
		m.openCommentDraft("")
		return m
	}
	first := open()
	first.commentInput.SetValue("Unsent work")
	first, _ = first.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyEsc})
	if first.mode != modeNormal {
		t.Fatal("composer did not close")
	}
	restored := open()
	if !restored.commentDraftRestored || restored.commentInput.Value() != "Unsent work" {
		t.Fatal("draft was not restored")
	}
	restored.commentInput.SetValue("")
	restored, _ = restored.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyEsc})
	if restored.mode != modeNormal {
		t.Fatal("cleared composer did not close")
	}
	reopened := open()
	if reopened.commentDraftRestored || reopened.commentInput.Value() != "" {
		t.Fatalf("cleared draft was resurrected: restored=%v, text=%q", reopened.commentDraftRestored, reopened.commentInput.Value())
	}
}

func TestCommentDraftRevertKeepsAttachmentsAndUnknownOutcome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://instance-b.example.test", "token")
	makeModel := func() detailModel {
		m := newDetailModel(client, nil)
		m.issue = &ytcli.Issue{IDReadable: "EX-22"}
		m.mode = modeCommentInput
		m.openCommentDraft("")
		return m
	}
	first := makeModel()
	first.commentInput.SetValue("Replaced")
	if err := first.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	withAttachment := makeModel()
	withAttachment.commentInput.SetValue("")
	withAttachment.pastedCommentImages = []SelectedFile{{Name: "image.png", Bytes: []byte("image bytes")}}
	if err := withAttachment.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	restored := makeModel()
	if !restored.commentDraftRestored || len(restored.pastedCommentImages) != 1 {
		t.Fatal("discarded attachments while text was cleared")
	}
	restored.pastedCommentImages = nil
	restored.commentUncertain = true
	if err := restored.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	uncertain := makeModel()
	if !uncertain.commentUncertain || !uncertain.commentDraftRestored {
		t.Fatal("lost unknown outcome recovery marker")
	}
}

func TestClearedCommentDraftReconcilesOnAutosaveQuitAndNavigation(t *testing.T) {
	for _, exit := range []string{"autosave", "quit", "navigate"} {
		t.Run(exit, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			client := ytcli.NewClient()
			client.SetCredentials("https://instance.example.test", "token")
			open := func() detailModel {
				m := newDetailModel(client, nil)
				m.issue = &ytcli.Issue{IDReadable: "EX-23"}
				m.issueKey = "EX-23"
				m.loading = false
				m.mode = modeCommentInput
				m.commentInput.SetValue("")
				m.commentInitialText = ""
				m.openCommentDraft("")
				return m
			}
			first := open()
			first.commentInput.SetValue("Old text")
			if err := first.persistCommentDraft(); err != nil {
				t.Fatal(err)
			}
			restored := open()
			if restored.commentInput.Value() != "Old text" {
				t.Fatal("draft setup failed")
			}
			restored.commentInput.SetValue("")
			app := AppModel{
				state: stateDetail, stateData: "EX-23", client: client,
				detail: restored, dashboard: newDashboardModel(client, nil),
			}
			switch exit {
			case "autosave":
				updated, _ := app.update(commentDraftTick{
					Target:   app.detail.commentDraftTarget,
					Revision: app.detail.commentDraftRevision,
				})
				app = updated.(AppModel)
			case "quit":
				updated, _ := app.update(tea.KeyMsg{Type: tea.KeyCtrlC})
				app = updated.(AppModel)
			case "navigate":
				app.switchState(stateDashboard, "", false)
			}
			fresh := open()
			if fresh.commentDraftRestored || fresh.commentInput.Value() != "" {
				t.Fatalf("%s restored stale draft %q", exit, fresh.commentInput.Value())
			}
		})
	}
}

func TestRevertingEditToOriginalCommentClearsUnsentDraft(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://instance.example.test", "token")
	open := func() detailModel {
		m := newDetailModel(client, nil)
		m.issue = &ytcli.Issue{IDReadable: "EX-24"}
		m.mode = modeCommentEdit
		m.commentInitialText = "Original comment"
		m.commentInput.SetValue("Original comment")
		m.openCommentDraft("comment-1")
		return m
	}
	first := open()
	first.commentInput.SetValue("Unsaved revision")
	if err := first.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	restored := open()
	if !restored.commentDraftRestored {
		t.Fatal("draft setup failed")
	}
	restored.commentInput.SetValue("Original comment")
	if err := restored.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	fresh := open()
	if fresh.commentDraftRestored {
		t.Fatal("restored edit after reverting to original comment")
	}
}

func TestEmptyCommentDoesNotRemoveDraftCreatedByAnotherSession(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://instance.example.test", "token")
	open := func() detailModel {
		m := newDetailModel(client, nil)
		m.issue = &ytcli.Issue{IDReadable: "EX-25"}
		m.mode = modeCommentInput
		m.openCommentDraft("")
		return m
	}
	first := open()
	second := open()
	second.commentInput.SetValue("Another session's draft")
	if err := second.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	if err := first.persistCommentDraft(); err != nil {
		t.Fatal(err)
	}
	reopened := open()
	if reopened.commentInput.Value() != "Another session's draft" {
		t.Fatalf("an unchanged composer removed another session's draft: %q", reopened.commentInput.Value())
	}
}
