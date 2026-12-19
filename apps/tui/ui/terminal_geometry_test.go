package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueFrameFitsTerminalAtRealisticSizes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, size := range [][2]int{{42, 13}, {55, 18}, {80, 24}, {100, 30}, {125, 36}, {180, 50}} {
		m := NewAppModel("")
		m.state = stateDetail
		m.stateData = "EX-1"
		m.detail.issueKey = "EX-1"
		m.detail.issue = &ytcli.Issue{
			IDReadable:  "EX-1",
			Summary:     "A long issue title to check responsiveness at many terminal widths",
			Description: strings.Repeat("A description paragraph with Markdown content and enough words to require wrapping.\n", 8),
			CustomFields: []ytcli.CustomField{
				{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]any{"name": "Review"}},
				{Name: "LongCustomFieldName", Type: "SingleEnumIssueCustomField", Value: map[string]any{"name": "A long custom field value"}},
			},
		}
		m.detail.loading = false
		next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = next.(AppModel)
		actual := m.View()
		width, height := lipgloss.Width(actual), lipgloss.Height(actual)
		if width > size[0] || height > size[1] {
			t.Errorf("%dx%d terminal: rendered %dx%d", size[0], size[1], width, height)
		}
	}
}

func TestJumpedIssueDoesNotClaimPreviousIssueAsParent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.stateData = "EX-17"
	m.detail.issue = &ytcli.Issue{IDReadable: "EX-17", Summary: "New issue"}
	m.detail.issueKey = "EX-17"
	m.detail.loading = false
	m.history = []navEntry{{state: stateDashboard}, {state: stateDetail, data: "EX-12"}}
	m.width = 100
	m.height = 30
	m.detail.width = 95
	m.detail.height = 25
	m.detail.updateViewportSizes()
	m.detail.updateViewportContents()
	view := m.View()
	last := view[strings.LastIndex(view, "\n")+1:]
	if !strings.Contains(last, "EX-17") || strings.Contains(last, "EX-12") {
		t.Fatalf("breadcrumb treated navigation history as an issue hierarchy: %q", last)
	}
}

func TestFormInputWidthsUpdateOnTerminalResize(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateForm
	m.form.setupForm("EX")
	large, _ := m.Update(tea.WindowSizeMsg{Width: 150, Height: 42})
	m = large.(AppModel)
	wideDesc := m.form.descTextArea.Width()
	wideSummary := m.form.summaryInput.Width
	small, _ := m.Update(tea.WindowSizeMsg{Width: 54, Height: 18})
	m = small.(AppModel)
	if m.form.descTextArea.Width() >= wideDesc || m.form.summaryInput.Width >= wideSummary {
		t.Fatal("resizing left form inputs with stale model widths")
	}
	expected := m.form
	expected.applyInputSizes()
	if m.form.descTextArea.Width() != expected.descTextArea.Width() ||
		m.form.summaryInput.Width != expected.summaryInput.Width ||
		m.form.assigneeInput.Width != expected.assigneeInput.Width {
		t.Fatal("stored editor width was not synchronized with the rendered layout")
	}
}

func TestCanonicalIssueBreadcrumbAndFormPurpose(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.stateData = "MIXED-17"
	m.detail.issue = &ytcli.Issue{IDReadable: "mixed-17", Summary: "A task"}
	m.detail.loading = false
	m.width = 100
	m.height = 30
	m.detail.width = 96
	m.detail.height = 27
	view := m.View()
	if !strings.Contains(stripAnsi(view), "Home ❯ mixed-17") {
		t.Fatalf("canonical ID missing from breadcrumb: %q", view)
	}
	m.state = stateForm
	m.form.setupForm("mixed")
	m.form.loading = false
	m.history = []navEntry{{state: stateDashboard}}
	m.form.width = 96
	m.form.height = 27
	if got := stripAnsi(m.View()); !strings.Contains(got, "Home ❯ New issue") {
		t.Fatal("create form displayed edit navigation label")
	}
}
