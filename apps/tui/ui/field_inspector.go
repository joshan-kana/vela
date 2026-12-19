package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func (m *detailModel) openFieldInspector() {
	m.mode = modeFieldList
	m.fieldCursor = 0
	m.fieldError = ""
	m.fieldFilter = textinput.New()
	m.fieldFilter.Prompt = "/ "
	m.fieldFilter.Placeholder = "Find a project field..."
	m.fieldFilter.Focus()
}

func (m detailModel) filteredProjectFields() []ytcli.ChoiceField {
	return fuzzyFilter(m.projectFields, m.fieldFilter.Value(), func(field ytcli.ChoiceField) string { return field.Name + " " + field.ValueType })
}

func (m *detailModel) chooseProjectField(field ytcli.ChoiceField) {
	m.editField = field
	m.fieldError = ""
	m.fieldFilter.Blur()
	m.fieldValueFilter = textinput.New()
	m.fieldValueFilter.Prompt = "/ "
	m.fieldValueFilter.Focus()
	m.fieldValueCursor = 0
	if ytcli.IsScalarField(field.ValueType) || field.Date {
		m.fieldValueFilter.Placeholder = "Enter a value..."
		if field.Date && field.ValueType == "date" {
			for _, f := range m.issue.CustomFields {
				if f.Name == field.Name {
					if value, ok := f.Value.(float64); ok {
						m.fieldValueFilter.SetValue(calendarDateUTC(int64(value)).Format("2006-01-02"))
					}
				}
			}
			m.fieldValueFilter.Placeholder = "YYYY-MM-DD"
		} else {
			m.fieldValueFilter.SetValue(terminalLine(scalarText(m.issue, field)))
		}
		m.fieldValueInitial = m.fieldValueFilter.Value()
		m.mode = modeFieldText
		return
	}
	m.mode = modeFieldValue
	m.fieldValueFilter.Placeholder = "Find an allowed value..."
	m.fieldChosen = map[string]bool{}
	for _, value := range m.issue.ExtractStringFieldValues(field.Name) {
		m.fieldChosen[value] = true
	}
}

func (m detailModel) filteredEditValues() []string {
	return fuzzyFilter(m.editField.Options, m.fieldValueFilter.Value(), func(value string) string { return value + " " + m.editField.OptionLabels[value] })
}

func (m *detailModel) submitFieldValue(field ytcli.SelectedField) tea.Cmd {
	if m.loading || m.issue == nil || m.client == nil {
		return nil
	}
	m.loading = true
	m.loadingText = "Updating " + field.Name + "..."
	m.fieldValueFilter.Blur()
	issueID := m.issue.IDReadable
	updated := m.issue.Updated
	client := m.client.Snapshot()
	request := m.requestIdentity()
	return func() tea.Msg {
		return detailActionFinishedMsg{
			requestKey: request.key, requestVersion: request.version, requestServer: request.server,
			err: client.UpdateIssueField(issueID, updated, field),
		}
	}
}

func (m *detailModel) updateFieldInspector(key tea.KeyMsg) tea.Cmd {
	if m.mode == modeFieldList {
		fields := m.filteredProjectFields()
		switch {
		case m.modalMatches("field-picker.cancel", key.String()):
			m.mode = modeNormal
			m.fieldFilter.Blur()
			return nil
		case m.modalMatches("field-picker.previous", key.String()):
			m.fieldCursor = max(0, m.fieldCursor-1)
			return nil
		case m.modalMatches("field-picker.next", key.String()):
			m.fieldCursor = min(max(0, len(fields)-1), m.fieldCursor+1)
			return nil
		case m.modalMatches("field-picker.select", key.String()):
			if m.fieldCursor < len(fields) {
				m.chooseProjectField(fields[m.fieldCursor])
			}
			return nil
		}
		old := m.fieldFilter.Value()
		input, cmd := m.fieldFilter.Update(key)
		m.fieldFilter = input
		if old != input.Value() {
			m.fieldCursor = 0
		}
		return cmd
	}
	switch {
	case m.modalMatches("field-picker.cancel", key.String()):
		m.fieldValueFilter.Blur()
		m.fieldFilter.Focus()
		m.mode = modeFieldList
		m.fieldError = ""
		return nil
	case m.modalMatches("field-picker.clear", key.String()):
		if m.editField.Required {
			m.fieldError = fmt.Sprintf("%s is required", m.editField.Name)
			return nil
		}
		field := ytcli.SelectedField{Name: m.editField.Name, IssueType: m.editField.IssueType, ValueType: m.editField.ValueType, Multi: m.editField.Multi}
		return m.submitFieldValue(field)
	}
	if m.mode == modeFieldValue {
		options := m.filteredEditValues()
		switch {
		case m.modalMatches("field-picker.previous", key.String()):
			m.fieldValueCursor = max(0, m.fieldValueCursor-1)
			return nil
		case m.modalMatches("field-picker.next", key.String()):
			m.fieldValueCursor = min(max(0, len(options)-1), m.fieldValueCursor+1)
			return nil
		case m.modalMatches("field-picker.toggle", key.String()):
			if m.editField.Multi && m.fieldValueCursor < len(options) {
				value := options[m.fieldValueCursor]
				m.fieldChosen[value] = !m.fieldChosen[value]
				return nil
			}
		case m.modalMatches("field-picker.select", key.String()):
			if !m.editField.Multi && m.fieldValueCursor < len(options) {
				value := options[m.fieldValueCursor]
				return m.submitFieldValue(ytcli.SelectedField{Name: m.editField.Name, IssueType: m.editField.IssueType, ValueType: m.editField.ValueType, Values: []string{value}})
			}
			var values []string
			for _, value := range m.editField.Options {
				if m.fieldChosen[value] {
					values = append(values, value)
				}
			}
			if m.editField.Required && len(values) == 0 {
				m.fieldError = fmt.Sprintf("%s is required", m.editField.Name)
				return nil
			}
			return m.submitFieldValue(ytcli.SelectedField{Name: m.editField.Name, IssueType: m.editField.IssueType, ValueType: m.editField.ValueType, Multi: true, Values: values})
		}
	} else if m.mode == modeFieldText {
		if m.modalMatches("field-picker.select", key.String()) {
			raw := m.fieldValueFilter.Value()
			if m.editField.Required && strings.TrimSpace(raw) == "" {
				m.fieldError = fmt.Sprintf("%s is required", m.editField.Name)
				return nil
			}
			if raw == m.fieldValueInitial {
				// The editor can normalize a sanitized preview; accepting it
				// unchanged must not overwrite the original server value.
				m.fieldValueFilter.Blur()
				m.fieldFilter.Focus()
				m.mode = modeFieldList
				return nil
			}
			field := ytcli.SelectedField{Name: m.editField.Name, IssueType: m.editField.IssueType, ValueType: m.editField.ValueType}
			if m.editField.ValueType == "date" {
				if raw != "" {
					date, err := time.Parse("2006-01-02", raw)
					if err != nil {
						m.fieldError = "Enter a date like 2026-12-13"
						return nil
					}
					value := calendarDayUTC(date).UnixMilli()
					field.DateValue = &value
				}
			} else {
				value, err := ytcli.ParseScalarValue(m.editField.ValueType, raw)
				if err != nil {
					m.fieldError = err.Error()
					return nil
				}
				field.ScalarValue = value
			}
			return m.submitFieldValue(field)
		}
	}
	old := m.fieldValueFilter.Value()
	input, cmd := m.fieldValueFilter.Update(key)
	m.fieldValueFilter = input
	if old != input.Value() {
		m.fieldValueCursor = 0
		m.fieldError = ""
	}
	return cmd
}

// Both rendering and pointer hit-testing use this exact header and page.
// StyleTitle includes a physical bottom margin, so fixed row offsets can
// accidentally select the next field even when clicking its visible text.
func (m detailModel) fieldInspectorHeader(width int) []string {
	if m.mode == modeFieldList {
		return []string{StyleTitle.Render("Edit project field"), m.fieldFilter.View(), ""}
	}
	title := terminalLine(m.editField.Name)
	if m.editField.Required {
		title += " *"
	}
	return []string{StyleTitle.Render(truncateString(title, width-6)),
		StyleSubtext.Render("Current: " + truncateString(terminalLine(m.fieldDisplayByName(m.editField.Name)), width-12)),
		m.fieldValueFilter.View(), ""}
}

func (m detailModel) fieldInspectorPage() (first, visible, count int) {
	visible = max(1, min(13, m.height-11))
	if m.mode == modeFieldList {
		visible = max(1, min(13, m.height-10))
		count = len(m.filteredProjectFields())
		first = max(0, m.fieldCursor-visible+1)
	} else if m.mode == modeFieldValue {
		if m.fieldError != "" {
			visible = max(1, visible-1)
		}
		count = len(m.filteredEditValues())
		first = max(0, m.fieldValueCursor-visible+1)
	} else {
		visible = 0
	}
	return
}

func (m detailModel) renderFieldInspector() string {
	width := min(73, max(24, m.width-10))
	first, maxRows, _ := m.fieldInspectorPage()
	lines := m.fieldInspectorHeader(width)
	if m.mode == modeFieldList {
		fields := m.filteredProjectFields()
		if len(fields) == 0 {
			lines = append(lines, StyleSubtext.Render("No matching editable fields."))
		}
		for i := first; i < len(fields) && i < first+maxRows; i++ {
			field := fields[i]
			value := m.fieldDisplayByName(field.Name)
			label := truncateString(terminalLine(field.Name+"  ·  "+value), width-6)
			if i == m.fieldCursor {
				lines = append(lines, StyleSelected.Render("▸ "+label))
			} else {
				lines = append(lines, "  "+label)
			}
		}
		if len(fields) > maxRows {
			lines = append(lines, StyleSubtext.Render(fmt.Sprintf("%d–%d of %d fields · ↑↓ More", first+1, min(len(fields), first+maxRows), len(fields))))
		}
		lines = append(lines, "", StyleHelp.Render("Type to find · "+m.modalHint("field-picker.select")+" Edit · "+m.modalHint("field-picker.cancel")+" Close"))
	} else {
		if m.mode == modeFieldValue {
			options := m.filteredEditValues()
			for i := first; i < len(options) && i < first+maxRows; i++ {
				value := options[i]
				label := value
				if name := m.editField.OptionLabels[value]; name != "" {
					label = name
				}
				if m.editField.Multi {
					if m.fieldChosen[value] {
						label = "[x] " + label
					} else {
						label = "[ ] " + label
					}
				}
				label = truncateString(terminalLine(label), width-6)
				if i == m.fieldValueCursor {
					lines = append(lines, StyleSelected.Render("▸ "+label))
				} else {
					lines = append(lines, "  "+label)
				}
			}
			if len(options) > maxRows {
				lines = append(lines, StyleSubtext.Render(fmt.Sprintf("%d–%d of %d choices · ↑↓ More", first+1, min(len(options), first+maxRows), len(options))))
			}
		}
		if m.fieldError != "" {
			lines = append(lines, StyleErrorMessage.Render(terminalLine(m.fieldError)))
		}
		hint := m.modalHint("field-picker.select") + " Save · " + m.modalHint("field-picker.clear") + " Clear · " + m.modalHint("field-picker.cancel") + " Back"
		if m.editField.Multi {
			hint = m.modalHint("field-picker.toggle") + " Toggle · " + hint
		}
		lines = append(lines, "", StyleHelp.Render(hint))
	}
	paddingY := 1
	if m.height <= 13 {
		paddingY = 0
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Padding(paddingY, 2).Width(width).Render(strings.Join(lines, "\n"))
}
