package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
)

// A sort dialog is a list of choices, even when the terminal is too narrow
// for the traditional two-column presentation.
func (m issuesModel) sortVisibleColumns() (int, int) {
	width := max(15, min(56, m.width-12))
	// The dialog owns its hints, including in compact terminals. Reserve
	// their exact physical rows before allocating space to column choices.
	footer := m.sortDialogFooter(width - 2)
	count := min(len(m.fields), max(1, m.height-8-len(footer)))
	first := max(0, m.sortColCursor-count+1)
	return first, count
}

// Keep Save and Back intact when a compact terminal cannot fit all controls
// on one line. Every footer row stays inside the dialog and is clickable.
func (m issuesModel) sortDialogFooter(width int) []string {
	navigation := configuredActionHint(m.cfg, "navigation.up") + "/" + configuredActionHint(m.cfg, "navigation.down") +
		" Move · " + configuredActionHint(m.cfg, "navigation.left") + "/" + configuredActionHint(m.cfg, "navigation.right") + " Section"
	if m.err != nil {
		navigation = "Save failed: " + terminalLine(m.err.Error())
	}
	rows := []string{truncateCells(navigation, width)}
	controls := []string{
		configuredActionHint(m.cfg, "issue-sort.choose") + " Select",
		configuredActionHint(m.cfg, "issue-sort.save") + " Save",
		configuredActionHint(m.cfg, "issue-sort.cancel") + " Back",
	}
	current := ""
	for _, control := range controls {
		candidate := control
		if current != "" {
			candidate = current + " · " + control
		}
		if current != "" && ansi.StringWidth(candidate) > width {
			rows = append(rows, current)
			current = control
		} else {
			current = candidate
		}
	}
	if current != "" {
		rows = append(rows, current)
	}
	return rows
}

func (m *issuesModel) sortMove(step int) {
	if m.sortActiveSection == 0 {
		if len(m.fields) > 0 {
			m.sortColCursor = (m.sortColCursor + step%len(m.fields) + len(m.fields)) % len(m.fields)
		}
	} else {
		m.sortDirCursor = (m.sortDirCursor + step%2 + 2) % 2
	}
}

func (m *issuesModel) sortSelect() {
	if m.sortActiveSection == 0 {
		if m.sortColCursor >= 0 && m.sortColCursor < len(m.fields) {
			m.tempSortCol = m.fields[m.sortColCursor].title
		}
	} else if m.sortDirCursor == 0 {
		m.tempSortDir = "asc"
	} else {
		m.tempSortDir = "desc"
	}
}

func (m *issuesModel) sortApply() {
	m.sortSelect()
	if m.cfg != nil {
		oldColumn, oldDirection := m.cfg.SortColumn, m.cfg.SortDirection
		m.cfg.SortColumn, m.cfg.SortDirection = m.tempSortCol, m.tempSortDir
		if err := config.SaveConfig(m.cfg); err != nil {
			m.cfg.SortColumn, m.cfg.SortDirection = oldColumn, oldDirection
			m.err = err
			return
		}
		m.updateTableColumns()
		m.updateTableRows()
	}
	m.sortMode = false
}

func (m issuesModel) updateSortDialog(key tea.KeyMsg) (issuesModel, tea.Cmd) {
	switch {
	case matchesConfiguredAction(m.cfg, "issue-sort.cancel", key.String()):
		m.sortMode = false
	case matchesConfiguredAction(m.cfg, "issue-sort.choose", key.String()):
		m.sortSelect()
	case matchesConfiguredAction(m.cfg, "issue-sort.save", key.String()):
		m.sortApply()
	case key.String() == "left" || key.String() == "h":
		m.sortActiveSection = 0
	case key.String() == "right" || key.String() == "l":
		m.sortActiveSection = 1
	case key.String() == "up" || key.String() == "k":
		m.sortMove(-1)
	case key.String() == "down" || key.String() == "j":
		m.sortMove(1)
	}
	return m, nil
}

func (m issuesModel) sortDialogView() string {
	first, count := m.sortVisibleColumns()
	width := max(15, min(56, m.width-12))
	lines := []string{"Sort issues", "Column"}
	for i := first; i < len(m.fields) && i < first+count; i++ {
		field := m.fields[i]
		mark := "○"
		if strings.EqualFold(field.title, m.tempSortCol) {
			mark = "●"
		}
		label := "  " + mark + " " + truncateString(terminalLine(field.title), width-8)
		if m.sortActiveSection == 0 && i == m.sortColCursor {
			label = StyleSelected.Render(label)
		}
		lines = append(lines, label)
	}
	lines = append(lines, "Direction")
	for i, choice := range []string{"Ascending", "Descending"} {
		mark := "○"
		desired := "asc"
		if i == 1 {
			desired = "desc"
		}
		if desired == m.tempSortDir {
			mark = "●"
		}
		label := "  " + mark + " " + choice
		if m.sortActiveSection == 1 && i == m.sortDirCursor {
			label = StyleSelected.Render(label)
		}
		lines = append(lines, label)
	}
	lines = append(lines, "")
	for _, line := range m.sortDialogFooter(width - 2) {
		lines = append(lines, StyleHelp.Render(line))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).Width(width).
		Render(strings.Join(lines, "\n"))
}

// Clicks use exactly the rows occupied by the compact render. A selection
// changes the proposed order; only the Save control commits preferences.
func (m *issuesModel) clickSortDialog(x, y int) {
	if !m.sortMode || x < 0 || x >= m.width {
		return
	}
	popup := m.sortDialogView()
	width, height := lipgloss.Width(popup), lipgloss.Height(popup)
	left, top := max(0, (m.width-width)/2), max(0, (m.height-height)/2)
	if x < left || x >= left+width || y < top || y >= top+height {
		return
	}
	x, y = x-left, y-top
	rows := strings.Split(stripAnsi(popup), "\n")
	if y < 0 || y >= len(rows) {
		return
	}
	line := rows[y]
	first, count := m.sortVisibleColumns()
	// Use the actual rendered rows rather than calculating offsets from
	// style heights. Titles and borders can add terminal cells.
	choice := 0
	for i, rendered := range rows {
		if !(strings.Contains(rendered, " ○ ") || strings.Contains(rendered, " ● ")) {
			continue
		}
		if i == y {
			if choice < count {
				m.sortActiveSection = 0
				m.sortColCursor = first + choice
			} else {
				m.sortActiveSection = 1
				m.sortDirCursor = choice - count
			}
			m.sortSelect()
			return
		}
		choice++
	}
	save := strings.Index(line, " Save")
	cancel := strings.Index(line, " Cancel")
	if cancel < 0 {
		cancel = strings.Index(line, " Back")
	}
	if save >= 0 && x >= ansi.StringWidth(line[:save]) && x < ansi.StringWidth(line[:save])+5 {
		m.sortApply()
	} else if cancel >= 0 && x >= ansi.StringWidth(line[:cancel]) && x < ansi.StringWidth(line) {
		m.sortMode = false
	}
}
