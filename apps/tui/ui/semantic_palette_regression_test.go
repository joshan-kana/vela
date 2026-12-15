package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueCommandsUseSameSemanticPathAsKeyboard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDetail
	app.stateData = "ZETA-14"
	app.detail.issueKey = "ZETA-14"
	app.detail.issue = &ytcli.Issue{IDReadable: "ZETA-14", Summary: "Unrelated test issue"}
	app.detail.mode = modeNormal
	app.detail.loading = false
	app.paletteKind = paletteCommands

	found := false
	for _, item := range app.paletteItems() {
		if item.actionID == "detail.comment" && item.label == "Comment" {
			found = true
		}
	}
	if !found {
		t.Fatal("comment action missing from schema-driven command palette")
	}
	if cmd := app.performAction("detail.comment"); cmd == nil || app.detail.mode != modeCommentInput {
		t.Fatalf("semantic action did not open comment editor: mode=%v", app.detail.mode)
	}
	app.detail.mode = modeNormal
	app.detail.commentInput.Blur()
	app.detail.loading = false
	next, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	app = next.(AppModel)
	if app.detail.mode != modeCommentInput {
		t.Fatal("keyboard did not reach same comment editor as palette")
	}
}

func TestIssueListCommandsCannotDivergeFromKeyboardActions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateIssues
	app.issues.loading = false
	app.issues.searchMode = false
	app.paletteKind = paletteCommands
	for _, action := range []string{"issues.find", "issues.group", "issues.sort", "issues.columns", "issues.filter"} {
		available := false
		for _, item := range app.paletteItems() {
			if item.actionID == action {
				available = true
				break
			}
		}
		if !available {
			t.Fatalf("issue-list action missing from palette: %q", action)
		}
	}
	if cmd := app.performAction("issues.find"); app.issues.searchMode != true || cmd != nil {
		t.Fatal("palette failed to focus issue list search")
	}
	app.issues.searchMode = false
	next, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	app = next.(AppModel)
	if !app.issues.searchMode {
		t.Fatal("keyboard action did not share list search implementation")
	}
}
