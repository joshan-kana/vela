package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestLargeActivityStartsWithAuthorAfterSelection(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.width = 90
	m.height = 22
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "EX-17", Summary: "An issue"}
	m.activities = []ytcli.ActivityItem{
		{ID: "one", Type: "CommentActivityItem", Added: map[string]any{"text": "short note"}},
		{ID: "two", Type: "CommentActivityItem", Added: map[string]any{"text": strings.Repeat("Long comment content with many lines. \n", 50)}},
	}
	m.activeViewport = 1
	m.updateViewportSizes()
	m.commentsCursor = 1
	m.updateViewportContents()
	expected := m.commentsLineNumbers[1]
	if m.commentsViewport.YOffset != expected {
		t.Fatalf("large selected comment must begin at its header (%d), got offset %d", expected, m.commentsViewport.YOffset)
	}
}

func TestSubmittingCommentOnlyOnceWhileRequestInFlight(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.loading = true
	m.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.mode = modeCommentInput
	m.commentInput.SetValue("Keep this comment")
	next, cmd := m.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || !next.loading || next.commentInput.Value() != "Keep this comment" {
		t.Fatal("repeat Ctrl+S triggered duplicate submission or lost text")
	}
}
