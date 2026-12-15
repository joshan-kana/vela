package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestRelationshipPickerPreservesDirectionAndFuzzySelection(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issueKey = "EX-1"
	m.issue = &ytcli.Issue{ID: "issue-1", IDReadable: "EX-1"}
	m.loading = false
	m.linkTypes = expandLinkDirections([]ytcli.IssueLinkType{{
		ID: "link-42", Name: "Dependency", Directed: true,
		SourceToTarget: "depends on", TargetToSource: "required by",
	}})
	m.openLinkTypePicker()
	m.mode = modeLinkTypeSelect
	_ = m.updateLinkTypePicker(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("required")})
	if len(m.filteredLinkTypes()) != 1 {
		t.Fatalf("fuzzy filtered %d relationships", len(m.filteredLinkTypes()))
	}
	_ = m.updateLinkTypePicker(tea.KeyMsg{Type: tea.KeyEnter})
	if m.selectedLinkType.ID != "link-42t" || m.mode != modeLinkIssueSearch {
		t.Fatalf("direction lost: %q, mode %d", m.selectedLinkType.ID, m.mode)
	}
	m.linkSearch.SetValue("EX-2")
	m, _ = m.Update(linkResultMsg{request: detailAuxRequest{issueKey: "EX-1", version: m.requestVersion, sequence: m.auxRequestVersion}, query: "EX-2", targets: []ytcli.Issue{{ID: "issue-2", IDReadable: "EX-2"}}})
	if len(m.linkTargets) != 1 {
		t.Fatal("search result not shown in picker")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeLinkConfirm {
		t.Fatal("target Enter did not advance to confirmation")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeLinkIssueSearch {
		t.Fatal("Escape did not return to target search")
	}
}

func TestLinkSearchDiscardsStaleResults(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issueKey = "EX-1"
	m.issue = &ytcli.Issue{ID: "issue-1", IDReadable: "EX-1"}
	m.mode = modeLinkIssueSearch
	m.linkSearch.SetValue("EX-3")
	m, _ = m.Update(linkResultMsg{request: detailAuxRequest{issueKey: "EX-1", version: m.requestVersion, sequence: m.auxRequestVersion}, query: "EX-2", targets: []ytcli.Issue{{IDReadable: "EX-2"}}})
	if len(m.linkTargets) != 0 {
		t.Fatal("stale remote result polluted search")
	}
}

func TestRelationshipPickersUseLiveActionBindingsWithoutStealingSearch(t *testing.T) {
	m := newDetailModel(nil, &config.Config{Keybindings: map[string][]string{
		"link-type.next":   {"ctrl+x"},
		"link-target.next": {"ctrl+x"},
	}})
	m.issueKey = "EX-16"
	m.issue = &ytcli.Issue{IDReadable: "EX-16"}
	m.linkTypes = []ytcli.IssueLinkType{
		{ID: "relation-1", Name: "Dependency", SourceToTarget: "depends on"},
		{ID: "relation-2", Name: "Related", SourceToTarget: "relates to"},
	}
	if err := validateActionBindings(m.cfg.Keybindings); err != nil {
		t.Fatalf("independent modal scopes conflicted: %v", err)
	}
	m.openLinkTypePicker()
	m.mode = modeLinkTypeSelect
	_ = m.updateLinkTypePicker(tea.KeyMsg{Type: tea.KeyDown})
	if m.linkTypeCursor != 0 {
		t.Fatal("released link-type key is still active")
	}
	_ = m.updateLinkTypePicker(tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.linkTypeCursor != 1 {
		t.Fatal("runtime link-type shortcut was ignored")
	}
	_ = m.updateLinkTypePicker(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
	if m.linkTypeFilter.Value() != "z" {
		t.Fatal("relationship search text was stolen by navigation")
	}
	app := AppModel{state: stateDetail, detail: m, cfg: m.cfg}
	present := false
	for _, entry := range app.helpEntries() {
		if entry.meaning == "Next relationship type" && entry.key == "Ctrl+X" {
			present = true
		}
	}
	if !present {
		t.Fatal("link-type help failed to reflect the configured action")
	}

	m.mode = modeLinkIssueSearch
	m.linkSearch.SetValue("EX")
	m.linkTargets = []ytcli.Issue{{IDReadable: "EX-21"}, {IDReadable: "EX-22"}}
	_ = m.updateLinkTargetSearch(tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.linkTargetCursor != 1 {
		t.Fatal("runtime link-target shortcut was ignored")
	}
}

func TestOldRelationshipQueryCannotReuseSameTextInAnotherDialog(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issueKey = "EX-1"
	m.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.mode = modeLinkIssueSearch
	m.linkSearch.SetValue("EX-4")
	m.auxRequestVersion = 42
	m, _ = m.Update(linkResultMsg{
		request: detailAuxRequest{issueKey: "EX-1", version: m.requestVersion, sequence: 41},
		query:   "EX-4",
		targets: []ytcli.Issue{{IDReadable: "EX-4"}},
	})
	if len(m.linkTargets) > 0 {
		t.Fatal("old relationship query mutated a later picker with identical text")
	}
}
