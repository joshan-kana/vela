package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestFieldInspectorRuntimeActionsAndHelpShareBinding(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"field-picker.select": {"ctrl+e"},
		"field-picker.cancel": {"ctrl+t"},
		"field-picker.next":   {"ctrl+n"},
		"global.help":         {"ctrl+y"},
	}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m := AppModel{state: stateDetail, width: 80, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.issue = &ytcli.Issue{IDReadable: "TEST-1"}
	m.detail.loading = false
	m.detail.projectFields = []ytcli.ChoiceField{{Name: "Priority", IssueType: "SingleEnumIssueCustomField", ValueType: "enum", Options: []string{"P1", "P2"}}}
	m.detail.openFieldInspector()
	if !strings.Contains(stripAnsi(m.detail.renderFieldInspector()), "Ctrl+E Edit") {
		t.Fatal("modal hint didn't show configured Select")
	}
	for _, entry := range m.helpEntries() {
		if entry.meaning == "Open or save selected project field" && entry.key != "Ctrl+E" {
			t.Fatalf("Help advertises obsolete control: %q", entry.key)
		}
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(AppModel)
	if m.detail.mode != modeFieldList {
		t.Fatal("released Enter still selected the field")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = next.(AppModel)
	if m.detail.mode != modeFieldValue {
		t.Fatal("configured field action did not open the selected choice editor")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.detail.mode != modeFieldValue {
		t.Fatal("released Esc still dismissed field editor")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if next.(AppModel).detail.mode != modeFieldList {
		t.Fatal("configured cancel failed")
	}
}
