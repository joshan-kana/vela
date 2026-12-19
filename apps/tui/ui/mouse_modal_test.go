package ui

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func modalClickPosition(w, h int, popup string, row int) (int, int) {
	width, height := lipgloss.Width(popup), lipgloss.Height(popup)
	return max(0, (w-width)/2) + width/2, max(0, (h-height)/2) + row
}

func TestPointerModalSavedSearchSelectionAndActionRemap(t *testing.T) {
	for _, size := range []struct{ w, h int }{{45, 16}, {80, 24}, {120, 35}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			m := NewAppModel("")
			m.state = stateDashboard
			m.width, m.height = size.w, size.h
			m.cfg.Keybindings = map[string][]string{"saved.open": {"ctrl+e"}}
			m.savedShow = true
			m.savedFilter = textinput.New()
			m.savedSearches = []ytcli.SavedSearch{{Name: "First search", Query: "project: ONE"}, {Name: "Second search", Query: "project: TWO"}}
			popup := m.renderSavedSearches()
			x, y := modalClickPosition(size.w, size.h, popup, renderedModalLabelRow(t, popup, "Second search"))
			next, _ := m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if m.savedCursor != 1 || !m.savedShow {
				t.Fatalf("pointer selected wrong search at %dx%d: cursor=%d", size.w, size.h, m.savedCursor)
			}
			next, cmd := m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if cmd == nil || m.savedShow || m.state != stateIssues || m.stateData != "query:project: TWO" {
				t.Fatalf("pointer did not open remapped saved search at %dx%d: state=%s data=%q", size.w, size.h, m.state, m.stateData)
			}
		})
	}
}

// Derive the click from the rendered label, not the hit-testing implementation.
// A shared hard-coded row assumption allowed the wrong-field bug to pass.
func renderedModalLabelRow(t *testing.T, popup, label string) int {
	t.Helper()
	for index, row := range strings.Split(stripAnsi(popup), "\n") {
		if strings.Contains(row, label) {
			return index
		}
	}
	t.Fatalf("rendered dialog does not contain row %q: %s", label, stripAnsi(popup))
	return -1
}

func TestPointerFieldInspectorSelectsCurrentRenderedField(t *testing.T) {
	for _, size := range []struct{ w, h int }{{45, 16}, {80, 24}, {120, 35}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			cfg := &config.Config{Keybindings: map[string][]string{"field-picker.select": {"ctrl+e"}}}
			m := AppModel{state: stateDetail, width: size.w, height: size.h, cfg: cfg, detail: newDetailModel(nil, cfg)}
			m.detail.width, m.detail.height = size.w-4, size.h-3
			m.detail.issue = &ytcli.Issue{IDReadable: "BUG-1"}
			m.detail.loading = false
			m.detail.projectFields = []ytcli.ChoiceField{{Name: "Priority", ValueType: "enum", Options: []string{"P1", "P2"}}, {Name: "Sprint", ValueType: "enum", Options: []string{"Next", "Later"}}}
			m.detail.openFieldInspector()
			popup := m.detail.renderFieldInspector()
			x, y := modalClickPosition(m.detail.width, m.detail.height, popup, renderedModalLabelRow(t, popup, "Sprint  ·"))
			x += 2
			next, _ := m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if m.detail.fieldCursor != 1 {
				t.Fatalf("failed to focus second field at %dx%d: %d", size.w, size.h, m.detail.fieldCursor)
			}
			next, _ = m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if m.detail.mode != modeFieldValue || m.detail.editField.Name != "Sprint" {
				t.Fatalf("remapped field action not triggered by pointer at %dx%d: %q", size.w, size.h, m.detail.editField.Name)
			}
		})
	}
}

func TestPointerFormProjectPickerSelectsVisibleProject(t *testing.T) {
	for _, size := range []struct{ w, h int }{{45, 16}, {80, 24}, {120, 35}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			client := ytcli.NewClient()
			cfg := &config.Config{}
			m := AppModel{state: stateForm, width: size.w, height: size.h, cfg: cfg, form: newFormModel(client, cfg)}
			m.form.width, m.form.height = size.w-4, size.h-3
			m.form.projects = []ytcli.Project{{ID: "alpha", ShortName: "ONE", Name: "First"}, {ID: "beta", ShortName: "TWO", Name: "Second"}}
			m.form.openProjectPicker()
			popup := m.form.renderProjectPicker()
			x, y := modalClickPosition(size.w, size.h, popup, renderedModalLabelRow(t, popup, "TWO  Second"))
			next, _ := m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if m.form.projectPickerCursor != 1 {
				t.Fatalf("click selected wrong project: %d", m.form.projectPickerCursor)
			}
			next, _ = m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if m.form.projectPickerOpen || m.form.getSelectedProjectCode() != "TWO" {
				t.Fatalf("second pointer click didn't select project: %q", m.form.getSelectedProjectCode())
			}
		})
	}
}

func TestPointerGlobalSearchOpensOnlySelectedIssue(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDashboard
	m.width, m.height = 80, 24
	m.searchShow = true
	m.searchInput = textinput.New()
	m.searchInput.SetValue("BUG")
	m.searchResults = []ytcli.Issue{{IDReadable: "BUG-1", Summary: "A"}, {IDReadable: "BUG-2", Summary: "B"}}
	popup := m.renderSearchPopup()
	x, y := modalClickPosition(m.width, m.height, popup, renderedModalLabelRow(t, popup, "BUG-2"))
	next, _ := m.handleMouse(leftClick(x, y))
	m = next.(AppModel)
	if m.searchCursor != 1 {
		t.Fatalf("mouse selected wrong search result: %d", m.searchCursor)
	}
	next, cmd := m.handleMouse(leftClick(x, y))
	m = next.(AppModel)
	if cmd == nil || m.searchShow || m.state != stateDetail || m.stateData != "BUG-2" {
		t.Fatalf("mouse opened wrong search item: %s %q", m.state, m.stateData)
	}
}
