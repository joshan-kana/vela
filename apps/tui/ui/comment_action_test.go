package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestCommentSubmitRemapChangesExecutionAndVisibleControls(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"comment.submit": {"ctrl+x"}, "comment.cancel": {"ctrl+t"}}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m := AppModel{state: stateDetail, width: 80, height: 26, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.issue = &ytcli.Issue{IDReadable: "EX-3"}
	m.detail.issueKey = "EX-3"
	m.detail.mode = modeCommentInput
	m.detail.loading = false
	help := stripAnsi(m.footerHelp())
	if !strings.Contains(help, "Ctrl+X Submit") || strings.Contains(help, "Ctrl+S Submit") {
		t.Fatalf("comment help lied: %q", help)
	}
	entries := m.helpEntries()
	found := false
	for _, entry := range entries {
		if entry.meaning == "Submit comment" && entry.key == "Ctrl+X" {
			found = true
		}
	}
	if !found {
		t.Fatal("contextual Help omitted configured submit action")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = next.(AppModel)
	if m.detail.errPopupShow {
		t.Fatal("released submission key still invoked comment validation")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = next.(AppModel)
	if !m.detail.errPopupShow || m.detail.err == nil {
		t.Fatal("configured submit did not invoke empty-comment validation")
	}
	m.detail.errPopupShow = false
	m.detail.err = nil
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if next.(AppModel).detail.mode != modeNormal {
		t.Fatal("configured cancel failed to preserve and exit draft")
	}
}
