package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
)

// A modal's rows are positioned relative to its actual rendered bounding box.
// Keep click targets scoped to the dialog, never the list underneath it.
func modalRowAt(x, y, screenW, screenH int, popup string, rowStart, first, count int) (int, bool) {
	if rowStart < 0 || count <= 0 {
		return 0, false
	}
	width, height := lipgloss.Width(popup), lipgloss.Height(popup)
	left, top := max(0, (screenW-width)/2), max(0, (screenH-height)/2)
	if x <= left+1 || x >= left+width-2 || y < top+rowStart || y >= top+rowStart+count {
		return 0, false
	}
	return first + y - (top + rowStart), true
}

// Compute actual selectable rows from the rendered modal. Search inputs can
// wrap at small widths; fixed offsets then click a different visible option.
func selectedPopupRowStart(popup string, cursor, first int) int {
	for row, line := range strings.Split(stripAnsi(popup), "\n") {
		// Every popup uses a rounded border and two columns of padding.
		// Require the selected marker at its actual leading column: text
		// provided by a search result may itself contain the glyph.
		if strings.HasPrefix(line, "│  ▸ ") {
			return row - (cursor - first)
		}
	}
	return -1
}

func (m AppModel) clickGlobalOverlay(x, y int) (tea.Model, tea.Cmd) {
	if m.helpShow {
		// Help owns the complete overlay, including the space behind it.
		// Clicking outside the help card is equivalent to dismissing it.
		popup := m.renderHelpPopup()
		width, height := lipgloss.Width(popup), lipgloss.Height(popup)
		left, top := max(0, (m.width-width)/2), max(0, (m.height-height)/2)
		if x < left || x >= left+width || y < top || y >= top+height {
			m.helpShow = false
			m.helpSearching = false
			return m, nil
		}
		for row, line := range strings.Split(stripAnsi(popup), "\n") {
			if y == top+row && strings.Contains(line, "Filter shortcuts") {
				m.helpSearching = true
				m.helpFilter.Focus()
				break
			}
		}
		return m, nil
	}
	if m.paletteShow {
		items := m.paletteItems()
		visible := m.palettePageSize()
		first := max(0, m.paletteCursor-visible+1)
		popup := m.renderPalette()
		if index, ok := modalRowAt(x, y, m.width, m.height, popup, selectedPopupRowStart(popup, m.paletteCursor, first), first, min(visible, len(items)-first)); ok {
			if index != m.paletteCursor {
				m.paletteCursor = index
				return m, nil
			}
			return m, m.activatePaletteItem()
		}
		return m, nil
	}
	if m.savedShow {
		if m.savedLoading || m.savedErr != nil {
			return m, nil
		}
		matches := m.filteredSavedSearches()
		visible := max(2, min(14, m.height-12))
		first := max(0, m.savedCursor-visible+1)
		popup := m.renderSavedSearches()
		if index, ok := modalRowAt(x, y, m.width, m.height, popup, selectedPopupRowStart(popup, m.savedCursor, first), first, min(visible, len(matches)-first)); ok {
			if index != m.savedCursor {
				m.savedCursor = index
				return m, nil
			}
			return m, m.openSelectedSavedSearch()
		}
		return m, nil
	}
	if m.searchShow {
		if m.searchLoading || m.searchErr != nil {
			return m, nil
		}
		visible := max(1, min(8, m.height-12))
		first := max(0, m.searchCursor-visible+1)
		popup := m.renderSearchPopup()
		if index, ok := modalRowAt(x, y, m.width, m.height, popup, selectedPopupRowStart(popup, m.searchCursor, first), first, min(visible, len(m.searchResults)-first)); ok {
			if index != m.searchCursor {
				m.searchCursor = index
				return m, nil
			}
			return m, m.openSelectedSearchIssue()
		}
	}
	return m, nil
}

func (m *AppModel) openSelectedSearchIssue() tea.Cmd {
	if m.searchLoading || m.searchCursor < 0 || m.searchCursor >= len(m.searchResults) {
		return nil
	}
	selected := m.searchResults[m.searchCursor]
	m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
	cmd := m.switchState(stateDetail, selected.IDReadable, false)
	m.searchShow = false
	return cmd
}

func (m AppModel) clickFormPicker(x, y int) (tea.Model, tea.Cmd) {
	if m.form.dateOpen {
		return m.clickDatePicker(x, y)
	}
	if m.form.projectPickerOpen {
		matches := m.form.filteredProjects()
		visible := min(12, max(2, m.form.height-12))
		first := max(0, m.form.projectPickerCursor-visible+1)
		popup := m.form.renderProjectPicker()
		if index, ok := modalRowAt(x, y, m.width, m.height, popup, selectedPopupRowStart(popup, m.form.projectPickerCursor, first), first, min(visible, len(matches)-first)); ok {
			if index != m.form.projectPickerCursor {
				m.form.projectPickerCursor = index
				return m, nil
			}
			return m, m.form.activateProjectPicker()
		}
	}
	if m.form.choiceOpen {
		matches := m.form.filteredChoiceOptions()
		visible := max(2, min(10, m.form.height-14))
		first := max(0, m.form.choiceCursor-visible+1)
		popup := m.form.renderChoicePicker()
		fields := m.form.applicableChoiceFields()
		if m.form.choiceFieldIndex < 0 || m.form.choiceFieldIndex >= len(fields) || ytcli.IsScalarField(fields[m.form.choiceFieldIndex].ValueType) || fields[m.form.choiceFieldIndex].Date {
			return m, nil
		}
		// The popup border and vertical padding occupy the first two rows.
		rowStart := 2 + lipgloss.Height(strings.Join(m.form.choicePickerHeader(fields[m.form.choiceFieldIndex]), "\n"))
		if index, ok := modalRowAt(x, y, m.width, m.height, popup, rowStart, first, min(visible, len(matches)-first)); ok {
			if index != m.form.choiceCursor {
				m.form.choiceCursor = index
				return m, nil
			}
			return m, m.form.activateChoicePicker(fields[m.form.choiceFieldIndex].Multi)
		}
	}
	return m, nil
}

func (m AppModel) clickFieldPicker(x, y int) (tea.Model, tea.Cmd) {
	if m.detail.loading || m.detail.issue == nil {
		return m, nil
	}
	first, visible, count := m.detail.fieldInspectorPage()
	if count == 0 {
		return m, nil
	}
	popup := m.detail.renderFieldInspector()
	padding := 1
	if m.detail.height <= 13 {
		padding = 0
	}
	width := min(73, max(24, m.detail.width-10))
	rowStart := 1 + padding + lipgloss.Height(strings.Join(m.detail.fieldInspectorHeader(width), "\n"))
	cursor := m.detail.fieldValueCursor
	if m.detail.mode == modeFieldList {
		cursor = m.detail.fieldCursor
	}
	// The issue viewport is inset two cells within the application frame.
	index, ok := modalRowAt(x-2, y, m.detail.width, m.detail.height, popup, rowStart, first, min(visible, count-first))
	if !ok {
		return m, nil
	}
	if index != cursor {
		if m.detail.mode == modeFieldList {
			m.detail.fieldCursor = index
		} else {
			m.detail.fieldValueCursor = index
		}
		return m, nil
	}
	if m.detail.mode == modeFieldList {
		m.detail.chooseProjectField(m.detail.filteredProjectFields()[index])
		return m, nil
	}
	if m.detail.editField.Multi {
		value := m.detail.filteredEditValues()[index]
		m.detail.fieldChosen[value] = !m.detail.fieldChosen[value]
		return m, nil
	}
	value := m.detail.filteredEditValues()[index]
	return m, m.detail.submitFieldValue(ytcli.SelectedField{Name: m.detail.editField.Name, IssueType: m.detail.editField.IssueType, ValueType: m.detail.editField.ValueType, Values: []string{value}})
}
