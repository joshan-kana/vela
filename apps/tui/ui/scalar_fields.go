package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func scalarText(issue *ytcli.Issue, field ytcli.ChoiceField) string {
	if issue == nil {
		return ""
	}
	for _, custom := range issue.CustomFields {
		if custom.Name != field.Name {
			continue
		}
		switch v := custom.Value.(type) {
		case string:
			return v
		case float64:
			if field.ValueType == "date and time" {
				return time.UnixMilli(int64(v)).In(time.Local).Format("2006-01-02 15:04")
			}
			return strconv.FormatFloat(v, 'f', -1, 64)
		case map[string]interface{}:
			if minutes, ok := v["minutes"].(float64); ok {
				return fmt.Sprintf("%dm", int64(minutes))
			}
			if text, ok := v["text"].(string); ok {
				return text
			}
		}
	}
	return ""
}

func (m *formModel) prepareScalarField(issue *ytcli.Issue, field ytcli.ChoiceField) {
	if m.scalarSelected == nil {
		m.scalarSelected = map[string]string{}
	}
	if m.scalarOriginal == nil {
		m.scalarOriginal = map[string]string{}
	}
	value := scalarText(issue, field)
	m.scalarSelected[field.Name] = value
	m.scalarOriginal[field.Name] = value
}

func (m *formModel) openScalarPicker(field ytcli.ChoiceField) {
	m.choiceOpen = true
	m.choiceCursor = 0
	m.choiceErr = nil
	m.choiceFilter = textinput.New()
	m.choiceFilter.Prompt = "/ "
	switch field.ValueType {
	case "float":
		m.choiceFilter.Placeholder = "Enter a number..."
	case "integer":
		m.choiceFilter.Placeholder = "Enter a whole number..."
	case "date and time":
		m.choiceFilter.Placeholder = "YYYY-MM-DD HH:MM..."
	case "period":
		m.choiceFilter.Placeholder = "Enter a duration (1h30m)..."
	default:
		m.choiceFilter.Placeholder = "Enter a value..."
	}
	m.choiceFilter.SetValue(terminalLine(m.scalarSelected[field.Name]))
	m.scalarPickerInitial = m.choiceFilter.Value()
	m.choiceFilter.Focus()
}

func (m *formModel) updateScalarPicker(field ytcli.ChoiceField, msg tea.KeyMsg) tea.Cmd {
	switch {
	case matchesConfiguredAction(m.cfg, "picker.cancel", msg.String()):
		m.choiceOpen = false
		m.choiceFilter.Blur()
		m.choiceErr = nil
		return nil
	case matchesConfiguredAction(m.cfg, "picker.open", msg.String()):
		value := m.choiceFilter.Value()
		if field.Required && strings.TrimSpace(value) == "" {
			m.choiceErr = fmt.Errorf("%s is required", field.Name)
			return nil
		}
		if _, err := ytcli.ParseScalarValue(field.ValueType, value); err != nil {
			m.choiceErr = err
			return nil
		}
		if value != m.scalarPickerInitial {
			m.scalarSelected[field.Name] = value
		}
		m.choiceOpen = false
		m.choiceFilter.Blur()
		m.choiceErr = nil
		return nil
	default:
		next, cmd := m.choiceFilter.Update(msg)
		m.choiceFilter = next
		m.choiceErr = nil
		return cmd
	}
}

func (m formModel) renderScalarPicker(field ytcli.ChoiceField) string {
	title := terminalLine(field.Name)
	if field.Required {
		title += " *"
	}
	lines := []string{lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render(title), "", m.choiceFilter.View()}
	if m.choiceErr != nil {
		lines = append(lines, "", StyleErrorMessage.Render(terminalLine(m.choiceErr.Error())))
	}
	lines = append(lines, "", StyleHelp.Render(configuredActionHint(m.cfg, "picker.open")+" Apply · "+configuredActionHint(m.cfg, "picker.cancel")+" Cancel"))
	width := min(68, max(24, m.width-12))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}

func (m formModel) selectedScalarField(field ytcli.ChoiceField) (ytcli.SelectedField, bool, error) {
	text := m.scalarSelected[field.Name]
	if m.isEdit && text == m.scalarOriginal[field.Name] {
		return ytcli.SelectedField{}, false, nil
	}
	if !m.isEdit && strings.TrimSpace(text) == "" {
		return ytcli.SelectedField{}, false, nil
	}
	value, err := ytcli.ParseScalarValue(field.ValueType, text)
	if err != nil {
		return ytcli.SelectedField{}, false, err
	}
	return ytcli.SelectedField{Name: field.Name, IssueType: field.IssueType, ValueType: field.ValueType, ScalarValue: value}, true, nil
}
