package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestSavedSearchPointerIgnoresGlyphInsideAnotherLabel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, size := range []struct{ w, h int }{{45, 16}, {80, 24}, {120, 35}} {
		m := NewAppModel("")
		m.state = stateDashboard
		m.width, m.height = size.w, size.h
		m.savedShow = true
		m.savedFilter = textinput.New()
		m.savedCursor = 1
		m.savedSearches = []ytcli.SavedSearch{
			{Name: "▸ NOT SELECTED", Query: "project: WRONG"},
			{Name: "Second search", Query: "project: RIGHT"},
			{Name: "Third search", Query: "project: THIRD"},
		}
		popup := m.renderSavedSearches()
		x, y := modalClickPosition(m.width, m.height, popup, renderedModalLabelRow(t, popup, "Second search"))
		next, cmd := m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if m.savedCursor != 1 || m.savedShow || m.state != stateIssues || m.stateData != "query:project: RIGHT" || cmd == nil {
			t.Fatalf("%dx%d click hit wrong saved search: cursor=%d state=%s value=%q", size.w, size.h, m.savedCursor, m.state, m.stateData)
		}
	}
}

func TestChoicePointerIgnoresSelectorGlyphInFieldName(t *testing.T) {
	for _, size := range []struct{ w, h int }{{45, 16}, {80, 24}, {120, 35}} {
		cfg := &config.Config{}
		m := AppModel{state: stateForm, width: size.w, height: size.h, cfg: cfg, form: newFormModel(nil, cfg)}
		m.form.width, m.form.height = size.w-4, size.h-3
		m.form.initialProjectCode = "TEST"
		field := ytcli.ChoiceField{Name: "○ Special field", ValueType: "enum[1]", Options: []string{"First", "Second"}}
		m.form.projectChoices = map[string][]ytcli.ChoiceField{"TEST": {field}}
		m.form.projectFieldsSeen = map[string]bool{"TEST": true}
		m.form.prepareChoiceFields(nil)
		m.form.choiceOpen = true
		popup := m.form.renderChoicePicker()
		x, y := modalClickPosition(m.width, m.height, popup, renderedModalLabelRow(t, popup, "○ Second"))
		next, _ := m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if m.form.choiceCursor != 1 {
			t.Fatalf("%dx%d clicked wrong choice: %d", size.w, size.h, m.form.choiceCursor)
		}
	}
}
