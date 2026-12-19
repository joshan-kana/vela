package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func (m formModel) hasUnsavedChanges() bool {
	if m.summaryInput.Value() != m.initialSummary || m.descTextArea.Value() != m.initialDescription || m.assigneeInput.Value() != m.initialAssignee {
		return true
	}
	if len(m.pastedImages) > 0 {
		return true
	}
	if m.initialProjectCode == "" && m.getSelectedProjectCode() != "" && m.summaryInput.Value() != "" {
		return true
	}
	for _, field := range m.choiceFieldsForProject() {
		if field.Date {
			if !sameDateValue(m.dateSelected[field.Name], m.dateOriginal[field.Name]) {
				return true
			}
			continue
		}
		if len(m.scalarSelected) > 0 && m.scalarSelected[field.Name] != m.scalarOriginal[field.Name] {
			return true
		}
		selected := m.choiceSelected[field.Name]
		original := m.choiceOriginal[field.Name]
		if len(selected) != len(original) {
			return true
		}
		for key := range selected {
			if !original[key] {
				return true
			}
		}
	}
	return false
}

func (m formModel) renderDiscardPrompt() string {
	width := min(62, max(22, m.width-12))
	title := "Discard unsaved changes?"
	message := "Your edits have not been submitted to YouTrack."
	actions := "y Discard · n / Esc Continue editing"
	if width < 45 {
		title = "Discard edits?"
		actions = "y Discard · Esc Keep"
	}
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorYellow)).Render(title),
		"",
		ansi.Wrap(message, max(12, width-6), " "),
		"",
		StyleHelp.Render(actions),
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorYellow)).
		Background(lipgloss.Color(ColorSurface)).
		Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}
