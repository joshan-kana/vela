package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func issueColumn(name string) issueField {
	field := issueField{title: name, width: 16}
	switch strings.ToLower(name) {
	case "id":
		field.title = "ID"
		field.width = 12
		field.value = func(i ytcli.Issue) string { return i.IDReadable }
	case "summary":
		field.title = "Summary"
		field.width = 55
		field.value = func(i ytcli.Issue) string { return i.Summary }
	case "project":
		field.title = "Project"
		field.width = 16
		field.value = func(i ytcli.Issue) string {
			if i.Project == nil {
				return ""
			}
			return i.Project.ShortName
		}
	case "state", "status":
		field.title = "State"
		field.value = func(i ytcli.Issue) string { return i.State() }
	case "assignee":
		field.title = "Assignee"
		field.value = func(i ytcli.Issue) string { return i.Assignee() }
	case "priority":
		field.title = "Priority"
		field.value = func(i ytcli.Issue) string { return i.Priority() }
	case "updated":
		field.title = "Updated"
		field.width = 20
		field.value = func(i ytcli.Issue) string { return i.UpdatedTime() }
	case "created":
		field.title = "Created"
		field.width = 20
		field.value = func(i ytcli.Issue) string { return i.CreatedTime() }
	case "creator", "reporter":
		field.title = "Reporter"
		field.width = 20
		field.value = func(i ytcli.Issue) string {
			if i.Reporter == nil {
				return ""
			}
			return i.Reporter.DisplayName()
		}
	default:
		field.value = func(i ytcli.Issue) string { return i.ExtractStringField(name) }
	}
	return field
}

func (m issuesModel) availableColumnNames() []string {
	names := []string{"ID", "Summary", "Project", "Updated", "Created", "Reporter", "State", "Assignee", "Priority"}
	seen := map[string]bool{}
	for _, name := range names {
		seen[strings.ToLower(name)] = true
	}
	var custom []string
	for _, issue := range m.issues {
		for _, f := range issue.CustomFields {
			name := strings.TrimSpace(f.Name)
			if name == "" || seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			custom = append(custom, name)
		}
	}
	for _, field := range m.fields {
		if !seen[strings.ToLower(field.title)] {
			seen[strings.ToLower(field.title)] = true
			custom = append(custom, field.title)
		}
	}
	sort.Strings(custom)
	return append(names, custom...)
}

func (m *issuesModel) openColumnPicker() {
	m.columnsOpen = true
	m.columnsCursor = 0
	m.columnsSelected = map[string]bool{}
	for _, field := range m.fields {
		m.columnsSelected[field.title] = true
	}
	m.columnsFilter = textinput.New()
	m.columnsFilter.Prompt = "/ "
	m.columnsFilter.Placeholder = "Find a field..."
	m.columnsFilter.Focus()
}

func (m issuesModel) filteredColumnNames() []string {
	return fuzzyFilter(m.availableColumnNames(), m.columnsFilter.Value(), func(name string) string { return name })
}

func (m *issuesModel) updateColumnPicker(key tea.KeyMsg) tea.Cmd {
	names := m.filteredColumnNames()
	switch key.String() {
	case "esc":
		m.columnsOpen = false
		m.columnsFilter.Blur()
		return nil
	case "up", "ctrl+p", "shift+tab":
		m.columnsCursor = max(0, m.columnsCursor-1)
		return nil
	case "down", "ctrl+n", "tab":
		m.columnsCursor = min(max(0, len(names)-1), m.columnsCursor+1)
		return nil
	case " ":
		if m.columnsCursor < len(names) {
			name := names[m.columnsCursor]
			m.columnsSelected[name] = !m.columnsSelected[name]
		}
		return nil
	case "enter":
		var selected []string
		// Keep the user's existing column order, then append newly chosen fields.
		seen := map[string]bool{}
		for _, field := range m.fields {
			if m.columnsSelected[field.title] {
				selected = append(selected, field.title)
				seen[field.title] = true
			}
		}
		for _, name := range m.availableColumnNames() {
			if m.columnsSelected[name] && !seen[name] {
				selected = append(selected, name)
			}
		}
		if len(selected) == 0 {
			return nil
		}
		lastSelected := ""
		if cursor := m.table.Cursor(); cursor >= 0 && cursor < len(m.visibleIssueIDs) {
			lastSelected = m.visibleIssueIDs[cursor]
		}
		if m.cfg != nil {
			previous, previousMode := m.cfg.Fields, m.cfg.FieldsMode
			m.cfg.Fields = selected
			m.cfg.FieldsMode = "manual"
			if err := config.SaveConfig(m.cfg); err != nil {
				m.cfg.Fields, m.cfg.FieldsMode = previous, previousMode
				m.err = fmt.Errorf("could not save issue columns: %w", err)
				return nil
			}
		}
		m.fields = nil
		for _, name := range selected {
			m.fields = append(m.fields, issueColumn(name))
		}
		m.updateTableColumns()
		m.updateTableRows()
		m.lastSelectedIssueID = lastSelected
		m.restoreCursor()
		m.columnsOpen = false
		m.columnsFilter.Blur()
		return nil
	default:
		previous := m.columnsFilter.Value()
		next, cmd := m.columnsFilter.Update(key)
		m.columnsFilter = next
		if previous != next.Value() {
			m.columnsCursor = 0
		}
		return cmd
	}
}

func (m issuesModel) renderColumnPicker() string {
	width := min(70, max(22, m.width-12))
	height := min(14, max(2, m.height-13))
	names := m.filteredColumnNames()
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Display fields"),
		m.columnsFilter.View(), "",
	}
	if len(names) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching fields in loaded issues."))
	}
	first := max(0, m.columnsCursor-height+1)
	for i := first; i < len(names) && i < first+height; i++ {
		name := names[i]
		check := "[ ]"
		if m.columnsSelected[name] {
			check = "[x]"
		}
		label := fmt.Sprintf("%s %s", check, truncateString(terminalLine(name), width-10))
		if i == m.columnsCursor {
			lines = append(lines, StyleSelected.Render("▸ "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	lines = append(lines, "", StyleHelp.Render("Space Toggle · Enter Apply · Esc Cancel"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}
