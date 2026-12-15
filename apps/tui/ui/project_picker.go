package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *formModel) openProjectPicker() {
	m.projectPickerOpen = true
	m.projectPickerCursor = 0
	m.projectPickerInput = textinput.New()
	m.projectPickerInput.Placeholder = "Find a project by name or key..."
	m.projectPickerInput.Prompt = "/ "
	m.projectPickerInput.Focus()
}

func (m formModel) filteredProjects() []ytcli.Project {
	return fuzzyFilter(m.projects, m.projectPickerInput.Value(), func(p ytcli.Project) string { return p.ShortName + " " + p.Name })
}

func (m *formModel) updateProjectPicker(msg tea.KeyMsg) tea.Cmd {
	filtered := m.filteredProjects()
	switch {
	case matchesConfiguredAction(m.cfg, "picker.cancel", msg.String()):
		m.projectPickerOpen = false
		m.projectPickerInput.Blur()
		return nil
	case matchesConfiguredAction(m.cfg, "picker.previous", msg.String()):
		if m.projectPickerCursor > 0 {
			m.projectPickerCursor--
		}
		return nil
	case matchesConfiguredAction(m.cfg, "picker.next", msg.String()) || matchesConfiguredAction(m.cfg, "picker.tab", msg.String()):
		if m.projectPickerCursor < len(filtered)-1 {
			m.projectPickerCursor++
		}
		return nil
	case matchesConfiguredAction(m.cfg, "picker.open", msg.String()):
		return m.activateProjectPicker()
	default:
		previous := m.projectPickerInput.Value()
		next, cmd := m.projectPickerInput.Update(msg)
		m.projectPickerInput = next
		if previous != next.Value() {
			m.projectPickerCursor = 0
		}
		return cmd
	}
}

func (m *formModel) activateProjectPicker() tea.Cmd {
	filtered := m.filteredProjects()
	if m.projectPickerCursor < 0 || m.projectPickerCursor >= len(filtered) {
		return nil
	}
	m.setProjectByCode(filtered[m.projectPickerCursor].ShortName)
	m.projectPickerOpen = false
	m.projectPickerInput.Blur()
	return m.changedProjectCmd()
}

func (m formModel) renderProjectPicker() string {
	width := min(68, max(22, m.width-10))
	height := min(12, max(2, m.height-12))
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Choose a project"),
		m.projectPickerInput.View(), "",
	}
	filtered := m.filteredProjects()
	if len(filtered) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching projects."))
	}
	first := max(0, m.projectPickerCursor-height+1)
	for i := first; i < len(filtered) && i < first+height; i++ {
		p := filtered[i]
		label := truncateString(terminalLine(p.ShortName+"  "+p.Name), width-7)
		if i == m.projectPickerCursor {
			lines = append(lines, StyleSelected.Render("▸ "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	help := "Type to find · " + configuredActionHint(m.cfg, "picker.previous") + "/" +
		configuredActionHint(m.cfg, "picker.next") + " Move · " + configuredActionHint(m.cfg, "picker.open") +
		" Select · " + configuredActionHint(m.cfg, "picker.cancel") + " Close"
	if m.width < 66 {
		help = configuredActionHint(m.cfg, "picker.previous") + "/" + configuredActionHint(m.cfg, "picker.next") +
			" Move · " + configuredActionHint(m.cfg, "picker.open") + " Select · " + configuredActionHint(m.cfg, "picker.cancel") + " Back"
	}
	lines = append(lines, "", StyleHelp.Render(help))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}
