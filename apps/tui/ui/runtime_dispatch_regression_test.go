package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestRuntimeDetailActionsDispatchToActualScreen(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"detail.field": {"z"}, "detail.comment": {"x"}}}
	m := AppModel{cfg: cfg, state: stateDetail, detail: newDetailModel(nil, cfg)}
	m.detail.issueKey = "OTHER-123"
	m.detail.issue = &ytcli.Issue{IDReadable: "OTHER-123"}
	m.detail.loading = false
	m.detail.projectFields = []ytcli.ChoiceField{{Name: "Severity"}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
	m = next.(AppModel)
	if m.detail.mode != modeFieldList {
		t.Fatalf("remapped field action did not open field inspector: %v", m.detail.mode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	m = next.(AppModel)
	if m.detail.mode != modeNormal {
		t.Fatal("released default i unexpectedly opened field inspector")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	m = next.(AppModel)
	if m.detail.mode != modeCommentInput {
		t.Fatalf("remapped comment action did not open comment composer: %v", m.detail.mode)
	}
}

func TestRuntimeFormSubmissionDispatchReleasesOldShortcut(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"form.submit": {"ctrl+x"}}}
	m := AppModel{cfg: cfg, state: stateForm, form: newFormModel(nil, cfg)}
	m.form.loading = false
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = next.(AppModel)
	if m.form.errPopupShow {
		t.Fatal("old form submit shortcut was still active")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = next.(AppModel)
	if !m.form.errPopupShow {
		t.Fatal("remapped submit did not invoke missing-field validation")
	}
}
