package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func (m *issuesModel) openGroupPicker() {
	m.groupPickerOpen = true
	m.groupPickerCursor = 0
	m.groupPicker = textinput.New()
	m.groupPicker.Prompt = "/ "
	m.groupPicker.Placeholder = "Group issues by project field..."
	m.groupPicker.Focus()
}
func (m issuesModel) groupChoices() []string {
	choices := append([]string{"No grouping"}, m.availableColumnNames()...)
	return fuzzyFilter(choices, m.groupPicker.Value(), func(value string) string { return value })
}
func (m *issuesModel) updateGroupPicker(key tea.KeyMsg) tea.Cmd {
	names := m.groupChoices()
	switch key.String() {
	case "esc":
		m.groupPickerOpen = false
		m.groupPicker.Blur()
		return nil
	case "up", "ctrl+p", "shift+tab":
		m.groupPickerCursor = max(0, m.groupPickerCursor-1)
		return nil
	case "down", "ctrl+n", "tab":
		m.groupPickerCursor = min(max(0, len(names)-1), m.groupPickerCursor+1)
		return nil
	case "enter":
		if m.groupPickerCursor >= len(names) {
			return nil
		}
		group := names[m.groupPickerCursor]
		if group == "No grouping" {
			group = ""
		}
		if m.groupBy != group {
			m.groupBy = group
			m.groupCollapsed = map[string]bool{}
			m.updateTableRows()
			m.table.SetCursor(0)
		}
		m.groupPickerOpen = false
		m.groupPicker.Blur()
		return nil
	}
	before := m.groupPicker.Value()
	input, cmd := m.groupPicker.Update(key)
	m.groupPicker = input
	if before != input.Value() {
		m.groupPickerCursor = 0
	}
	return cmd
}
func (m issuesModel) renderGroupPicker() string {
	width := min(65, max(22, m.width-10))
	names := m.groupChoices()
	height := min(13, max(2, m.height-12))
	lines := []string{StyleTitle.Render("Group issues"), m.groupPicker.View(), ""}
	first := max(0, m.groupPickerCursor-height+1)
	for i := first; i < len(names) && i < first+height; i++ {
		label := truncateString(terminalLine(names[i]), width-8)
		if i == m.groupPickerCursor {
			lines = append(lines, StyleSelected.Render("▸ "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	lines = append(lines, "", StyleHelp.Render("Type to find · Enter Group · Esc Cancel"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}
func (m issuesModel) groupLabel(issue ytcli.Issue) string {
	if m.groupBy == "" {
		return ""
	}
	label := strings.TrimSpace(issueColumn(m.groupBy).value(issue))
	if label == "" {
		return "(No " + m.groupBy + ")"
	}
	return label
}
func (m *issuesModel) toggleSelectedGroup() bool {
	index := m.table.Cursor()
	if index < 0 || index >= len(m.rowGroups) || m.rowGroups[index] == "" {
		return false
	}
	group := m.rowGroups[index]
	if m.groupCollapsed == nil {
		m.groupCollapsed = map[string]bool{}
	}
	m.groupCollapsed[group] = !m.groupCollapsed[group]
	m.updateTableRows()
	for i, id := range m.rowGroups {
		if id == group {
			m.table.SetCursor(i)
			break
		}
	}
	return true
}
func (m *issuesModel) groupedRows(issues []ytcli.Issue) ([]table.Row, []string, []string) {
	grouped := map[string][]ytcli.Issue{}
	for _, issue := range issues {
		group := m.groupLabel(issue)
		grouped[group] = append(grouped[group], issue)
	}
	keys := make([]string, 0, len(grouped))
	for group := range grouped {
		keys = append(keys, group)
	}
	sort.Slice(keys, func(i, j int) bool { return strings.ToLower(keys[i]) < strings.ToLower(keys[j]) })
	rows := []table.Row{}
	ids := []string{}
	groupRows := []string{}
	for _, group := range keys {
		items := grouped[group]
		marker := "▾"
		if m.groupCollapsed[group] {
			marker = "▸"
		}
		header := fmt.Sprintf("%s %s (%d)", marker, group, len(items))
		row := make(table.Row, len(m.visibleFields))
		headingIndex := 0
		for i, field := range m.visibleFields {
			if strings.EqualFold(field.title, "Summary") {
				headingIndex = i
				break
			}
		}
		if headingIndex > 0 {
			row[0] = "•"
		}
		row[headingIndex] = terminalLine(header)
		rows = append(rows, row)
		ids = append(ids, "")
		groupRows = append(groupRows, group)
		if m.groupCollapsed[group] {
			continue
		}
		for _, issue := range items {
			itemRow := make(table.Row, 0, len(m.visibleFields))
			for _, field := range m.visibleFields {
				itemRow = append(itemRow, terminalLine(field.value(issue)))
			}
			rows = append(rows, itemRow)
			ids = append(ids, issue.IDReadable)
			groupRows = append(groupRows, "")
		}
	}
	return rows, ids, groupRows
}
