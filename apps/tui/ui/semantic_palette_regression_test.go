package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/github"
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

func TestCompactHelpShowsCompleteActionDescriptions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/fake-org/unrelated/pull/81")
	app.width, app.height = 45, 16
	app.github.width, app.github.height = 41, 13
	app.helpScroll = 2
	output := stripAnsi(app.renderHelpPopup())
	if !strings.Contains(output, "Browse changed files") {
		t.Fatalf("compact help still truncates action descriptions: %q", output)
	}
	lines := strings.Split(output, "\n")
	if len(lines) > 16 {
		t.Fatalf("compact help spills beyond 16-row terminal: %d rows\n%s", len(lines), output)
	}
	for i, line := range lines {
		if ansi.StringWidth(line) > 45 {
			t.Fatalf("help line %d exceeds 45 columns: %d cells, %q", i, ansi.StringWidth(line), line)
		}
	}
}

func TestThreadJumpRespectsDeletedLeftSide(t *testing.T) {
	m := reviewFixture(t)
	oldLine := 40
	m.threads = []github.Thread{{ID: "thread-deletion", Path: "src/remove.go", Line: &oldLine, DiffSide: "LEFT"}}
	m.inThread = true
	m.threadIndex = 0
	m.files = []github.File{{Filename: "src/remove.go", Patch: "@@ -40,2 +40,1 @@\n-old\n remaining"}}
	m.loaded["files"] = true
	_ = m.openThreadSource()
	if !m.inDiff || m.diff[m.selected].number != 40 || m.diff[m.selected].side != "LEFT" {
		t.Fatalf("deleted-line review location was misinterpreted: %+v", m.diff)
	}
}
