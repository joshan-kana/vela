package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func TestGitHubDraftScreenEditsAndDiscardsTargetedScratchWithoutPosting(t *testing.T) {
	m := reviewFixture(t)
	m.pane = reviewDraft
	m.draft.Scratch = map[string]string{
		"inline:current-head:src/first.go:RIGHT:1": "Unsent first",
		"inline:current-head:src/second.go:LEFT:2": "Unsent second",
	}
	m.draft.Body = "Separate general review"
	if m.paneCount() != 3 {
		t.Fatalf("expected scratch and summary selectable, got %d", m.paneCount())
	}
	if !strings.Contains(strings.Join(m.lines(), "\n"), "Unsent first") {
		t.Fatal("draft list did not expose unfinished text")
	}
	next, _ := m.update(typedKey("enter"))
	m = next
	if m.composer != reviewScratchComposer || m.editor.Value() != "Unsent first" {
		t.Fatal("Enter did not open selected scratch in a local editor")
	}
	m.editor.SetValue("Edited first only")
	next, cmd := m.update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = next
	if cmd != nil || m.busy || m.composer != reviewNoComposer {
		t.Fatal("saving scratch made a GitHub request or did not exit the editor")
	}
	if m.draft.Scratch["inline:current-head:src/first.go:RIGHT:1"] != "Edited first only" ||
		m.draft.Scratch["inline:current-head:src/second.go:LEFT:2"] != "Unsent second" {
		t.Fatal("editing a scratch entry changed another target")
	}
	next, _ = m.performAction("github.draft.remove")
	m = next
	if m.confirm != "discard-draft" {
		t.Fatal("discard scratch lacked confirmation")
	}
	next, _ = m.update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next
	if m.draft.Scratch["inline:current-head:src/first.go:RIGHT:1"] == "" {
		t.Fatal("cancelled discard destroyed the draft")
	}
	next, _ = m.performAction("github.draft.remove")
	m = next
	next, _ = m.update(typedKey("y"))
	m = next
	if len(m.draft.Scratch) != 1 || m.draft.Body != "Separate general review" {
		t.Fatalf("confirmed discard removed unrelated work: %#v", m.draft.Scratch)
	}
}

func TestGitHubDraftSourceJumpAndBackKeepOriginalSelection(t *testing.T) {
	m := reviewFixture(t)
	m.pane = reviewDraft
	m.draft.Scratch = map[string]string{
		"inline:current-head:src/another.go:RIGHT:2": "Source note",
	}
	m.files = []github.File{{Filename: "src/another.go", Patch: "@@ -1 +1,2 @@\n-old\n+new\n+another"}}
	m.loaded["files"] = true
	next, cmd := m.performAction("github.draft.jump")
	m = next
	if cmd != nil || !m.inDiff || m.pane != reviewFiles || m.fileIndex != 0 || m.diff[m.selected].number != 2 {
		t.Fatalf("Draft Source did not land on original diff line: pane=%d index=%d selection=%d", m.pane, m.fileIndex, m.selected)
	}
	next, _ = m.update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next
	if m.pane != reviewDraft || m.inDiff || m.selected != 0 {
		t.Fatal("Esc from source did not return to original draft selection")
	}
	m.draft.Scratch = map[string]string{"inline:outdated-head:src/another.go:RIGHT:2": "Old note"}
	if item, ok := m.selectedDraftItem(); !ok || m.canJumpToDraft(item) {
		t.Fatal("old-head draft incorrectly offered current diff coordinates")
	}
}

func TestGitHubDraftReplyJumpAndReturn(t *testing.T) {
	m := reviewFixture(t)
	m.pane = reviewDraft
	m.draft.Scratch = map[string]string{"reply:THREAD-ID": "Reply text"}
	m.threads = []github.Thread{{ID: "THREAD-ID", Path: "src/a.go"}}
	m.loaded["threads"] = true
	next, cmd := m.performAction("github.draft.jump")
	m = next
	if cmd != nil || m.pane != reviewThreads || !m.inThread || m.threadIndex != 0 {
		t.Fatal("draft reply did not navigate to its original review thread")
	}
	next, _ = m.update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next
	if m.pane != reviewDraft || m.inThread || m.selected != 0 {
		t.Fatal("returning from original thread lost draft selection")
	}
}
