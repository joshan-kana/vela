package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestRuntimeActionBindingsReplaceDefaultsAndUpdateHelp(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := AppModel{
		state: stateDetail,
		width: 112,
		cfg: &config.Config{Keybindings: map[string][]string{
			"detail.comment": {"x"},
			"global.help":    {"ctrl+y"},
		}},
	}
	m.detail = newDetailModel(nil, m.cfg)
	m.detail.issue = &ytcli.Issue{IDReadable: "PROJ-1"}
	m.detail.issueKey = "PROJ-1"
	m.detail.loading = false
	if err := validateActionBindings(m.cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	m = updated.(AppModel)
	if m.detail.mode != modeNormal {
		t.Fatal("released default opened comment editor")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	m = updated.(AppModel)
	if m.detail.mode != modeCommentInput {
		t.Fatal("configured action did not open the same comment editor as the command palette")
	}
	m.detail.mode = modeNormal
	m.detail.commentInput.Blur()
	if m.actionHint("detail.comment") != "x" || m.actionHint("global.help") != "Ctrl+Y" {
		t.Fatal("visible hints are inconsistent with runtime keys")
	}
	entries := m.helpEntries()
	if !strings.Contains(m.footerHelp(), "x Comment") {
		t.Fatal("footer still prints a hardcoded comment key")
	}
	found := false
	for _, entry := range entries {
		if entry.meaning == "Comment" && entry.key == "x" {
			found = true
		}
	}
	if !found {
		t.Fatal("contextual help did not update after remapping")
	}
	m.cfg.Keybindings = map[string][]string{"detail.comment": {"z"}}
	if m.actionHint("detail.comment") != "z" {
		t.Fatal("changing config at runtime requires recompilation")
	}
}

func TestConfigurableActionsRespectEditingFocusAndConflicts(t *testing.T) {
	for _, invalid := range []map[string][]string{
		{"missing.action": {"x"}},
		{"detail.comment": {"ctrl+c"}},
		{"detail.comment": {"e"}},
		{"global.jump": {"?"}},
		{"form.submit": {"s"}},
	} {
		if err := validateActionBindings(invalid); err == nil {
			t.Fatalf("invalid key map was accepted: %#v", invalid)
		}
	}
	m := AppModel{
		state: stateForm,
		cfg:   &config.Config{Keybindings: map[string][]string{"form.submit": {"ctrl+x"}}},
	}
	m.form = newFormModel(nil, m.cfg)
	m.form.focusIndex = fieldSummary
	m.form.focusCurrent()
	if got := m.navigationKey(tea.KeyMsg{Type: tea.KeyCtrlX}); got.String() != "ctrl+x" {
		t.Fatalf("form keyboard input was rewritten instead of executing the registered action: %q", got.String())
	}
	if !m.form.matchesAction("form.submit", "ctrl+x") || m.form.matchesAction("form.submit", "ctrl+s") {
		t.Fatal("form Save did not use only the current runtime binding")
	}
	if got := m.navigationKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")}); got.String() != "s" {
		t.Fatal("ordinary typing was stolen from the form")
	}
}

func TestHelpPopupUsesConfiguredOpenAndCloseKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.width, m.height = 65, 18
	m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
	m.helpShow = true
	if !strings.Contains(stripAnsi(m.renderHelpPopup()), "Ctrl+Y Close") {
		t.Fatal("help popup still advertises a detached default key")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	m = next.(AppModel)
	if !m.helpShow {
		t.Fatal("released default key still closes help")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	if next.(AppModel).helpShow {
		t.Fatal("configured help key cannot close help")
	}
}

func TestConfiguredHelpWorksWithinFieldEditor(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.width, m.height = 52, 18
	m.detail.width, m.detail.height = 48, 15
	m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
	m.detail.mode = modeFieldList
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow {
		t.Fatal("configured modified help binding is inaccessible in a field modal")
	}
	if strings.Contains(m.footerHelp(), "Ctrl+Y Help") {
		t.Fatal("modal overlay leaked the background footer")
	}
	if !strings.Contains(stripAnsi(m.renderHelpPopup()), "Ctrl+Y Close") {
		t.Fatal("field modal Help did not display its effective close key")
	}
}
