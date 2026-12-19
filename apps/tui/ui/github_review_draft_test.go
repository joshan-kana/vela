package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func TestReviewDraftCanRecoverFromChangedHeadWithoutDroppingOtherWork(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/a-practice-org/a-repo/pull/71")
	next, _ := app.Update(tea.WindowSizeMsg{Width: 45, Height: 16})
	app = next.(AppModel)
	app.github.pull = &github.Pull{State: "open", Title: "An independent PR", Head: github.Head{SHA: "head-new"}}
	app.github.account = "reviewer-user"
	app.github.loading = ""
	app.github.draft = githubReviewDraft{
		Version: 1,
		HeadSHA: "head-old",
		Body:    "Retain my general review description",
		Pending: []github.InlineComment{
			{Path: "src/first.go", Line: 8, Side: "RIGHT", Body: "Review text 1"},
			{Path: "src/second.go", Line: 12, Side: "LEFT", Body: "Review text 2"},
		},
	}
	if err := app.github.saveDraft(); err != nil {
		t.Fatal(err)
	}

	next, _ = app.Update(typedKey("a"))
	app = next.(AppModel)
	if app.github.composer != reviewNoComposer || app.github.err == nil {
		t.Fatal("stale inline coordinates allowed review submission")
	}
	next, _ = app.Update(typedKey("7"))
	app = next.(AppModel)
	if app.github.pane != reviewDraft || app.github.paneCount() != 3 {
		t.Fatalf("queued drafts and the separate review summary were not selectable: %d %d", app.github.pane, app.github.paneCount())
	}
	if !strings.Contains(stripAnsi(app.View()), "Stale inline coordinates") {
		t.Fatalf("old patch coordinates are not disclosed to the reviewer: %q", stripAnsi(app.View()))
	}
	next, _ = app.Update(typedKey("e"))
	app = next.(AppModel)
	if app.github.composer != reviewPendingComposer || app.github.editor.Value() != "Review text 1" {
		t.Fatal("editing the selected saved draft did not load its existing text")
	}
	app.github.editor.SetValue("Edited pending review comment")
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	app = next.(AppModel)
	if app.github.composer != reviewNoComposer || app.github.draft.Pending[0].Body != "Edited pending review comment" {
		t.Fatal("pending comment edit not retained")
	}

	next, _ = app.Update(typedKey("z"))
	app = next.(AppModel)
	if app.github.confirm != "discard-pending" {
		t.Fatal("discard did not require explicit confirmation")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = next.(AppModel)
	if len(app.github.draft.Pending) != 2 {
		t.Fatal("cancelled deletion removed review work")
	}

	next, _ = app.Update(typedKey("z"))
	app = next.(AppModel)
	next, _ = app.Update(typedKey("y"))
	app = next.(AppModel)
	if len(app.github.draft.Pending) != 1 || app.github.draft.Pending[0].Path != "src/second.go" {
		t.Fatalf("wrong review comment discarded: %+v", app.github.draft.Pending)
	}
	next, _ = app.Update(typedKey("Z"))
	app = next.(AppModel)
	next, _ = app.Update(typedKey("y"))
	app = next.(AppModel)
	if len(app.github.draft.Pending) != 0 || app.github.draft.HeadSHA != "head-new" ||
		app.github.draft.Body != "Retain my general review description" {
		t.Fatal("discarding stale inline coordinates destroyed other review content")
	}
	app.github.draft = githubReviewDraft{Version: 1}
	if err := app.github.restoreDraft(); err != nil {
		t.Fatal(err)
	}
	if len(app.github.draft.Pending) != 0 || app.github.draft.HeadSHA != "head-new" ||
		app.github.draft.Body != "Retain my general review description" {
		t.Fatal("recovered draft does not match the reviewed state")
	}
	next, _ = app.Update(typedKey("1"))
	app = next.(AppModel)
	next, _ = app.Update(typedKey("a"))
	app = next.(AppModel)
	if app.github.composer != reviewGeneralComposer {
		t.Fatal("discarding invalid inline coordinates did not unblock review")
	}
}
