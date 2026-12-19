package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestTimeEntrySubmitKeyMatchesHelpAndDoesNotAcceptReleasedDefault(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"work-entry.submit": {"ctrl+x"}, "work-entry.cancel": {"ctrl+t"}}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m := AppModel{state: stateDetail, width: 85, height: 28, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.detail.issueKey = "EX-1"
	m.detail.mode = modeTrackTime
	m.detail.loading = false
	m.detail.trackTypesLoaded = true
	m.detail.trackTimeDurationInput.SetValue("invalid")
	m.detail.trackTimeDateInput.SetValue("2026-12-14")
	if help := stripAnsi(m.footerHelp()); !strings.Contains(help, "Ctrl+X Submit") || strings.Contains(help, "Ctrl+S Submit") {
		t.Fatalf("modal footer disagrees with action map: %q", help)
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = next.(AppModel)
	if m.detail.trackTimeError != "" {
		t.Fatal("released Submit key attempted time entry")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = next.(AppModel)
	if !strings.Contains(m.detail.trackTimeError, "invalid duration") {
		t.Fatalf("configured Submit did not reach validation: %q", m.detail.trackTimeError)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if next.(AppModel).detail.mode != modeNormal {
		t.Fatal("configured Cancel did not close time entry")
	}
}

func TestTimeEntryRejectsZeroAndOverflowBeforeWritingRecoveryState(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "fixture")
	for _, duration := range []string{"0m", "0h 0m", "3843071682022824w", "153722867280912931h", "999999999999999999w"} {
		m := newDetailModel(client, nil)
		m.issue = &ytcli.Issue{IDReadable: "EX-10"}
		m.issueKey = "EX-10"
		m.mode = modeTrackTime
		m.trackTypesLoaded = true
		m.trackTimeDateInput.SetValue("2026-12-14")
		m.trackTimeDurationInput.SetValue(duration)
		updated, cmd := m.updateWorkEntryMode(tea.KeyMsg{Type: tea.KeyCtrlS}, client)
		if cmd != nil || updated.workIntentUnknown || !strings.Contains(updated.trackTimeError, "duration") {
			t.Fatalf("unsafe duration %q reached submission: %q cmd=%v", duration, updated.trackTimeError, cmd != nil)
		}
		if _, exists, err := readWorkIntent(client, "EX-10"); err != nil || exists {
			t.Fatalf("invalid duration %q left a recovery marker: exists=%v err=%v", duration, exists, err)
		}
	}
}
