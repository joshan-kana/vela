package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueDetailOperationsAreDiscoverableAndUseSharedActions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.width, m.height = 120, 32
	m.detail.issue = &ytcli.Issue{
		IDReadable: "EX-1", Description: "https://example.com/related",
	}
	m.detail.loading = false
	m.detail.activeViewport = 1
	m.cfg.Actions = config.ActionsMap{"default": {{Name: "Review", Shortcut: "a"}}}
	m.paletteKind = paletteCommands

	for _, id := range []string{
		"detail.openLinks", "detail.yank", "detail.activityFilter",
		"detail.toggleMarkdown", "detail.quickActions", "detail.scrollDown", "detail.scrollUp",
	} {
		if !m.actionAvailable(id) {
			t.Fatalf("%s is not available in its owning view", id)
		}
		definition, ok := actionDefinition(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		helped := false
		for _, item := range m.helpEntries() {
			if item.meaning == definition.description && item.key == m.actionHint(id) {
				helped = true
			}
		}
		if !helped {
			t.Fatalf("Help does not describe the active %s binding", id)
		}
		listed := false
		for _, item := range m.paletteItems() {
			if item.actionID == id {
				listed = true
			}
		}
		if !listed {
			t.Fatalf("command palette omitted %s", id)
		}
	}
	m.detail.activeViewport = 3
	if m.actionAvailable("detail.delete") {
		t.Fatal("delete advertised when no attachment is selected")
	}
	m.detail.issue.Attachments = []ytcli.Attachment{{Name: "report.txt"}}
	if !m.actionAvailable("detail.delete") {
		t.Fatal("delete hidden when the attachment can be removed")
	}
	m.detail.activeViewport = 0
	m.performAction("detail.openLinks")
	if m.detail.mode != modeOpenUrlSelect {
		t.Fatal("command palette's open-links action did not open the URL picker")
	}
	m.detail.mode = modeNormal
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	if result.(AppModel).detail.mode != modeOpenUrlSelect {
		t.Fatal("the registered keyboard action differs from the command palette")
	}
}
