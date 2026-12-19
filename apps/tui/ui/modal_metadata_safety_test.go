package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestModalNavigationCanUseItsDefaultKeyWithoutGlobalJumpConflict(t *testing.T) {
	for _, id := range []string{"work-type.previous", "link-type.previous", "link-target.previous"} {
		if err := validateActionBindings(map[string][]string{id: {"ctrl+p"}}); err != nil {
			t.Errorf("%s default navigation incorrectly conflicts with global Jump: %v", id, err)
		}
	}
	if err := validateActionBindings(map[string][]string{
		"global.help":    {"ctrl+x"},
		"link-type.next": {"ctrl+x"},
	}); err == nil {
		t.Fatal("modal navigation overrides modified Help despite Help executing first")
	}
}

func TestModalHelpDescribesOnlyReachableActions(t *testing.T) {
	m := newDetailModel(nil, &config.Config{})
	m.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.issueKey = "EX-1"
	m.mode = modeLinkTypeSelect
	m.openLinkTypePicker()
	app := AppModel{state: stateDetail, detail: m, cfg: m.cfg}
	for _, entry := range app.helpEntries() {
		if entry.meaning == "Jump to issue, project, or view" {
			t.Fatal("Help advertised global Jump while modal owns Ctrl+P for local navigation")
		}
	}
	m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
	app.cfg = m.cfg
	app.detail = m
	available := false
	for _, entry := range app.helpEntries() {
		if entry.meaning == "Contextual help" && entry.key == "Ctrl+Y" {
			available = true
		}
	}
	if !available {
		t.Fatal("modified Help was hidden even though it works inside modal")
	}
}

func TestWorkTypesKeepLoadingErrorsDistinctFromEmptyProject(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.issueKey = "EX-1"
	m.loading = false
	m.width, m.height = 65, 25
	m.mode = modeTrackTime
	m.openWorkTypePicker()
	loading := stripAnsi(m.renderWorkTypePicker())
	if !strings.Contains(loading, "Loading project work types") ||
		strings.Contains(loading, "No matching project work types") {
		t.Fatalf("loading state was presented as empty project: %q", loading)
	}
	m.trackTypesLoaded = true
	m.trackTypesError = "permissions denied"
	failed := stripAnsi(m.renderWorkTypePicker())
	if !strings.Contains(failed, "permissions") || !strings.Contains(failed, "denied") {
		t.Fatal("project metadata error was hidden")
	}
	m.trackTypesError = ""
	m.trackTimeTypes = []ytcli.WorkItemType{{ID: "1", Name: "Development"}}
	ready := stripAnsi(m.renderWorkTypePicker())
	if !strings.Contains(ready, "Development") {
		t.Fatal("real project options did not appear")
	}
	m.trackTypePickerOpen = false
	m.trackTypesLoaded = false
	m.trackTimeDateInput.SetValue("2026-12-13")
	m.trackTimeDurationInput.SetValue("30m")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || !strings.Contains(next.trackTimeError, "still loading") {
		t.Fatal("work entry could be submitted before work-type metadata was verified")
	}
}

func TestRecoveredWorkEntryHintTracksConfiguredAction(t *testing.T) {
	m := newDetailModel(nil, &config.Config{Keybindings: map[string][]string{
		"work-entry.acknowledge": {"ctrl+x"},
	}})
	m.mode = modeTrackTime
	m.loading = false
	m.issueKey = "EX-8"
	m.issue = &ytcli.Issue{IDReadable: "EX-8"}
	m.workIntentUnknown = true
	if !strings.Contains(stripAnsi(m.footerHelp()), "Ctrl+X Ack") {
		t.Fatal("work recovery footer ignored runtime keybinding")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	if !next.workRecoveryConfirm {
		t.Fatal("configured acknowledgement key did not open confirmation")
	}
}
