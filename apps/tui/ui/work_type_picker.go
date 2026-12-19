package ui

import (
	"fmt"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
)

func (m detailWorkEntryState) workTypeNames() []string {
	names := []string{"(Default)"}
	for _, item := range m.trackTimeTypes {
		names = append(names, item.Name)
	}
	return names
}

func (m detailModel) modalKeys(id string) []string {
	action, found := actionDefinition(id)
	if !found {
		return nil
	}
	if m.cfg != nil {
		if keys, ok := m.cfg.Keybindings[id]; ok {
			return keys
		}
	}
	return action.keys
}

func (m detailModel) modalMatches(id, raw string) bool {
	for _, key := range m.modalKeys(id) {
		if raw == key {
			return true
		}
	}
	return false
}

func (m detailModel) modalHint(id string) string {
	keys := m.modalKeys(id)
	if len(keys) == 0 {
		return ""
	}
	return displayKey(keys[0])
}

func (m *detailModel) openWorkTypePicker() {
	m.trackTypePickerOpen = true
	m.trackTypePickerCursor = 0
	m.trackTypePickerInput = textinput.New()
	m.trackTypePickerInput.Placeholder = "Find work item type..."
	m.trackTypePickerInput.Prompt = "/ "
	m.trackTypePickerInput.Focus()
}

func (m detailModel) filteredWorkTypes() []ytcli.WorkItemType {
	return fuzzyFilter(m.trackTimeTypes, m.trackTypePickerInput.Value(), func(item ytcli.WorkItemType) string { return item.Name })
}

func (m *detailModel) updateWorkTypePicker(key tea.KeyMsg) tea.Cmd {
	items := m.filteredWorkTypes()
	switch {
	case m.modalMatches("work-type.cancel", key.String()):
		m.trackTypePickerOpen = false
		m.trackTypePickerInput.Blur()
		return nil
	case m.modalMatches("work-type.previous", key.String()):
		m.trackTypePickerCursor = max(0, m.trackTypePickerCursor-1)
		return nil
	case m.modalMatches("work-type.next", key.String()):
		m.trackTypePickerCursor = min(max(0, len(items)-1), m.trackTypePickerCursor+1)
		return nil
	case m.modalMatches("work-type.select", key.String()):
		if m.trackTypesLoaded && m.trackTypesError == "" && m.trackTypePickerCursor < len(items) {
			for i, item := range m.trackTimeTypes {
				if item.ID == items[m.trackTypePickerCursor].ID {
					m.trackTimeTypeIndex = i + 1
					break
				}
			}
			m.trackTypePickerOpen = false
			m.trackTypePickerInput.Blur()
		}
		return nil
	case m.modalMatches("work-type.reset", key.String()) &&
		m.trackTypePickerInput.Value() == "":
		m.trackTimeTypeIndex = 0
		m.trackTypePickerOpen = false
		m.trackTypePickerInput.Blur()
		return nil
	}
	previous := m.trackTypePickerInput.Value()
	next, cmd := m.trackTypePickerInput.Update(key)
	m.trackTypePickerInput = next
	if previous != next.Value() {
		m.trackTypePickerCursor = 0
	}
	return cmd
}

func (m detailModel) renderWorkTypePicker() string {
	width := min(65, max(22, m.width-12))
	height := min(12, max(2, m.height-9))
	items := m.filteredWorkTypes()
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render(
			fmt.Sprintf("Choose work type (%d)", len(items))),
		m.trackTypePickerInput.View(), "",
	}
	if !m.trackTypesLoaded {
		lines = append(lines, StyleSubtext.Render("Loading project work types..."))
	} else if m.trackTypesError != "" {
		lines = append(lines, StyleErrorMessage.Render("Could not load project work types: "+terminalLine(m.trackTypesError)))
	} else if len(items) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching project work types."))
	}
	first := max(0, m.trackTypePickerCursor-height+1)
	for i := first; i < len(items) && i < first+height; i++ {
		line := truncateString(terminalLine(items[i].Name), width-6)
		if i == m.trackTypePickerCursor {
			lines = append(lines, StyleSelected.Render("▸ "+line))
		} else {
			lines = append(lines, "  "+line)
		}
	}
	hint := m.modalHint("work-type.previous") + "/" + m.modalHint("work-type.next") +
		" · " + m.modalHint("work-type.select") + " · " +
		m.modalHint("work-type.cancel") + " Back"
	if m.height >= 20 {
		hint += " · " + m.modalHint("work-type.reset") + " Reset"
	}
	lines = append(lines, "", StyleHelp.Render(hint))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}
