package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestOldAuxiliaryResponsesCannotModifyAnotherIssueOrClosedEditor(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issue = &ytcli.Issue{IDReadable: "NEW-4"}
	m.issueKey = "NEW-4"
	m.requestVersion = 2
	m.auxRequestVersion = 9
	m.mode = modeNormal
	incoming := detailAuxRequest{issueKey: "OLD-3", version: 1, sequence: 8}
	next, _ := m.Update(issueLinkTypesLoadedMsg{request: incoming, types: []ytcli.IssueLinkType{{SourceToTarget: "blocks"}}})
	if next.mode != modeNormal {
		t.Fatal("stale relationship response opened the wrong issue")
	}
	next, _ = next.Update(usersForAssignLoadedMsg{request: incoming, users: []ytcli.User{{Login: "someone"}}})
	if len(next.assignUsers) > 0 {
		t.Fatal("stale assignee list modified an unrelated issue")
	}
	next, _ = next.Update(usersForMentionLoadedMsg{request: incoming, users: []ytcli.User{{Login: "someone"}}})
	if len(next.mentionUsers) > 0 {
		t.Fatal("stale mention list modified another editor")
	}
	current := detailAuxRequest{issueKey: "NEW-4", version: 2, sequence: 9}
	next, _ = next.Update(usersForAssignLoadedMsg{request: current, users: []ytcli.User{{Login: "another"}}})
	if len(next.assignUsers) > 0 {
		t.Fatal("current response from closed editor was applied")
	}
	next.mode = modeAssignInput
	next, _ = next.Update(usersForAssignLoadedMsg{request: current, users: []ytcli.User{{Login: "current-user"}}})
	if len(next.assignUsers) != 1 || next.assignUsers[0].Login != "current-user" {
		t.Fatal("current matching response was ignored")
	}
}

func TestBoardsShortcutDoesNotWaitForTheNetwork(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	m := newDetailModel(client, nil)
	m.issue = &ytcli.Issue{IDReadable: "SLOW-9", Project: &ytcli.Project{ID: "0-33", ShortName: "SLOW"}}
	m.issueKey = "SLOW-9"
	m.loading = false
	m.mode = modeNormal
	next, cmd := m.performNormalAction("detail.boards")
	if requests.Load() != 0 {
		t.Fatal("the keypress performed network calls instead of returning a background command")
	}
	if !next.loading || cmd == nil {
		t.Fatal("asynchronous loading state not queued")
	}
	message := cmd()
	if requests.Load() == 0 {
		t.Fatal("the asynchronous command never queried YouTrack")
	}
	if _, ok := message.(boardsLoadedMsg); !ok {
		t.Fatalf("unexpected completion: %T", message)
	}
}

func TestWorkTypePickerRemappingDoesNotStealSearchText(t *testing.T) {
	m := newDetailModel(nil, &config.Config{Keybindings: map[string][]string{
		"work-type.next": {"ctrl+x"},
	}})
	m.loading = false
	m.mode = modeTrackTime
	m.trackTimeTypes = []ytcli.WorkItemType{{ID: "1", Name: "Research"}, {ID: "2", Name: "Testing"}}
	m.openWorkTypePicker()
	if err := validateActionBindings(m.cfg.Keybindings); err != nil {
		t.Fatalf("valid remap rejected: %v", err)
	}
	if err := validateActionBindings(map[string][]string{"work-type.next": {"j"}}); err == nil {
		t.Fatal("modal keybinding incorrectly allowed stealing ordinary filter text")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if next.trackTypePickerCursor != 0 {
		t.Fatal("released default still navigates work types")
	}
	m = next
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	if next.trackTypePickerCursor != 1 {
		t.Fatal("customized next key did not navigate")
	}
	m = next
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if next.trackTypePickerInput.Value() != "j" {
		t.Fatal("ordinary search character was swallowed")
	}
	app := AppModel{state: stateDetail, detail: next, cfg: next.cfg}
	entries := app.helpEntries()
	found := false
	for _, item := range entries {
		if item.meaning == "Next available work type" && item.key == "Ctrl+X" {
			found = true
		}
	}
	if !found {
		t.Fatal("contextual help does not describe effective remapped work-type key")
	}
}

func TestBoardsFallbackDoesNotOverwriteMetadataResolvedByInitialLoad(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issue = &ytcli.Issue{IDReadable: "P-1"}
	m.issueKey = "P-1"
	m.requestVersion = 4
	m.auxRequestVersion = 12
	m.boardsPending = true
	m.boardsOptions = []string{"Sprint A"}
	m.boardsFieldName = "Sprint"
	// A concurrent issue-detail response can complete before the fallback.
	m.loading = false
	after, _ := m.Update(boardsLoadedMsg{
		request: detailAuxRequest{issueKey: "P-1", version: 4, sequence: 12},
		options: nil, fieldName: "",
	})
	if after.mode != modeBoardsSelect || len(after.boardsOptions) != 1 || after.boardsOptions[0] != "Sprint A" {
		t.Fatalf("out-of-order Boards response replaced newer metadata: %+v", after.boardsOptions)
	}
}

func TestWorkTypePickerFitsItsChoicesAndExitHintAt45x16(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.width, m.height = 41, 13
	m.loading = false
	m.issue = &ytcli.Issue{IDReadable: "DEMO-44"}
	m.mode = modeTrackTime
	m.trackTypesLoaded = true
	m.trackTimeTypes = []ytcli.WorkItemType{
		{ID: "1", Name: "Development"}, {ID: "2", Name: "Testing"},
		{ID: "3", Name: "Documentation"}, {ID: "4", Name: "Research"},
		{ID: "5", Name: "Implementation"},
	}
	m.openWorkTypePicker()
	output := stripAnsi(m.View())
	if lipgloss.Height(output) > 13 || lipgloss.Width(output) > 41 {
		t.Fatalf("compact picker overflows: %dx%d", lipgloss.Width(output), lipgloss.Height(output))
	}
	for _, value := range []string{"Choose work type (5)", "Development", "Testing", "Documentation", "Research", "Esc Back"} {
		if !strings.Contains(output, value) {
			t.Errorf("compact picker hid %q: %s", value, output)
		}
	}
}
