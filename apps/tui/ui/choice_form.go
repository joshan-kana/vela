package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m formModel) choiceFieldsForProject() []ytcli.ChoiceField {
	return m.projectChoices[m.getSelectedProjectCode()]
}

// Existing values may have been archived or removed from a project's bundle.
// They remain editable on an existing issue but are never offered for new issues.
func (m formModel) choiceOptions(field ytcli.ChoiceField) []string {
	options := append([]string(nil), field.Options...)
	if !m.isEdit {
		return options
	}
	var previous []string
	for name := range m.choiceOriginal[field.Name] {
		if !slices.Contains(options, name) {
			previous = append(previous, name)
		}
	}
	sort.Strings(previous)
	return append(options, previous...)
}

func (m formModel) selectedChoiceValues(field ytcli.ChoiceField) []string {
	var selected []string
	for _, name := range m.choiceOptions(field) {
		if m.choiceSelected[field.Name][name] {
			selected = append(selected, name)
		}
	}
	return selected
}

// Resolve visibility against the current form selections. YouTrack owns each
// condition; no project field names or values are inferred locally.
func (m formModel) applicableChoiceFields() []ytcli.ChoiceField {
	values := map[string][]string{}
	for name, chosen := range m.choiceSelected {
		for value, active := range chosen {
			if active {
				values[name] = append(values[name], value)
			}
		}
	}
	for _, entry := range []struct {
		name    string
		index   int
		options []string
	}{
		{"Type", m.typeIndex, m.getTypes()},
		{"Priority", m.priorityIndex, m.getPriorities()},
	} {
		if entry.index > 0 && entry.index < len(entry.options) {
			values[entry.name] = []string{entry.options[entry.index]}
		}
	}
	fields := make([]ytcli.ChoiceField, 0, len(m.choiceFieldsForProject()))
	for _, field := range m.choiceFieldsForProject() {
		if field.Unsupported || field.VisibleFor(values) {
			fields = append(fields, field)
		}
	}
	return fields
}

func (m *formModel) prepareChoiceFields(issue *ytcli.Issue) {
	m.scalarSelected = map[string]string{}
	m.scalarOriginal = map[string]string{}
	m.choiceSelected = make(map[string]map[string]bool)
	m.choiceOriginal = make(map[string]map[string]bool)
	m.dateSelected = make(map[string]*int64)
	m.dateOriginal = make(map[string]*int64)
	for _, field := range m.choiceFieldsForProject() {
		if ytcli.IsScalarField(field.ValueType) {
			m.prepareScalarField(issue, field)
			continue
		}
		if field.Date {
			var date *int64
			if issue != nil {
				for _, custom := range issue.CustomFields {
					if custom.Name == field.Name {
						if raw, ok := custom.Value.(float64); ok {
							value := int64(raw)
							date = &value
						}
					}
				}
			}
			m.dateSelected[field.Name] = date
			m.dateOriginal[field.Name] = date
			continue
		}
		selected := make(map[string]bool)
		if issue == nil {
			for _, value := range field.DefaultValues {
				selected[value] = true
			}
		}
		if issue != nil {
			for _, custom := range issue.CustomFields {
				if custom.Name != field.Name {
					continue
				}
				switch value := custom.Value.(type) {
				case map[string]interface{}:
					name, ok := value["login"].(string)
					if !ok {
						name, ok = value["name"].(string)
					}
					if ok && name != "" {
						selected[name] = true
					}
				case []interface{}:
					for _, item := range value {
						if obj, ok := item.(map[string]interface{}); ok {
							name, ok := obj["login"].(string)
							if !ok {
								name, ok = obj["name"].(string)
							}
							if ok && name != "" {
								selected[name] = true
							}
						}
					}
				}
			}
		}
		m.choiceSelected[field.Name] = selected
		original := make(map[string]bool, len(selected))
		for name := range selected {
			original[name] = true
		}
		m.choiceOriginal[field.Name] = original
	}
	m.choiceFieldIndex = 0
	m.choiceCursor = 0
	m.choiceOpen = false
}

func (m formModel) validatedChoiceFields() ([]ytcli.SelectedField, error) {
	var selected []ytcli.SelectedField
	for _, field := range m.applicableChoiceFields() {
		if field.Unsupported {
			if field.Required && !m.isEdit {
				return nil, fmt.Errorf("required project field %q has unsupported type %q or visibility condition", field.Name, field.ValueType)
			}
			continue
		}
		if ytcli.IsScalarField(field.ValueType) {
			scalar, ok, err := m.selectedScalarField(field)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", field.Name, err)
			}
			if field.Required && strings.TrimSpace(m.scalarSelected[field.Name]) == "" && !m.isEdit {
				return nil, fmt.Errorf("%s is required", field.Name)
			}
			if ok {
				selected = append(selected, scalar)
			}
			continue
		}
		if field.Date {
			if field.Required && !m.isEdit && m.dateSelected[field.Name] == nil {
				return nil, fmt.Errorf("%s is required", field.Name)
			}
			chosen := m.dateSelected[field.Name]
			original := m.dateOriginal[field.Name]
			if m.isEdit && sameDateValue(chosen, original) {
				continue
			}
			if !m.isEdit && chosen == nil {
				continue
			}
			selected = append(selected, ytcli.SelectedField{Name: field.Name, IssueType: field.IssueType, ValueType: field.ValueType, DateValue: chosen})
			continue
		}
		original := m.choiceOriginal[field.Name]
		values := m.selectedChoiceValues(field)
		unchanged := len(values) == len(original)
		if unchanged {
			for _, v := range values {
				if !original[v] {
					unchanged = false
					break
				}
			}
		}
		if field.Required && len(values) == 0 && !m.isEdit {
			return nil, fmt.Errorf("%s is required", field.Name)
		}
		if m.isEdit && unchanged {
			continue
		}
		if !m.isEdit && len(values) == 0 {
			continue
		}
		selected = append(selected, ytcli.SelectedField{Name: field.Name, IssueType: field.IssueType, ValueType: field.ValueType, Multi: field.Multi, Values: values})
	}
	return selected, nil
}

func (m *formModel) openChoicePicker() {
	fields := m.applicableChoiceFields()
	if len(fields) == 0 {
		return
	}
	if m.choiceFieldIndex >= len(fields) {
		m.choiceFieldIndex = 0
	}
	field := fields[m.choiceFieldIndex]
	if field.Unsupported {
		m.choiceErr = fmt.Errorf("%s: this field type or visibility condition is not supported; edit it in YouTrack", field.Name)
		return
	}
	m.choiceErr = nil
	if ytcli.IsScalarField(field.ValueType) {
		m.openScalarPicker(field)
		return
	}
	if field.Date {
		m.dateOpen = true
		m.datePointerArmed = false
		m.dateCursor = calendarDayUTC(time.Now())
		if current := m.dateSelected[field.Name]; current != nil {
			m.dateCursor = calendarDateUTC(*current)
		}
		return
	}
	m.choiceOpen = true
	m.choiceCursor = 0
	m.choiceFilter = textinput.New()
	m.choiceFilter.Prompt = " / "
	m.choiceFilter.Placeholder = "Search choices..."
	m.choiceFilter.Focus()
}

func (m formModel) filteredChoiceOptions() []string {
	fields := m.applicableChoiceFields()
	if m.choiceFieldIndex >= len(fields) {
		return nil
	}
	field := fields[m.choiceFieldIndex]
	return fuzzyFilter(m.choiceOptions(field), m.choiceFilter.Value(), func(s string) string { return s + " " + field.OptionLabels[s] })
}

func (m *formModel) activateChoicePicker(toggle bool) tea.Cmd {
	fields := m.applicableChoiceFields()
	if m.choiceFieldIndex < 0 || m.choiceFieldIndex >= len(fields) || ytcli.IsScalarField(fields[m.choiceFieldIndex].ValueType) {
		return nil
	}
	opts := m.filteredChoiceOptions()
	if len(opts) == 0 || m.choiceCursor >= len(opts) {
		if !toggle && len(opts) == 0 && !fields[m.choiceFieldIndex].Required {
			m.choiceOpen = false
			m.choiceFilter.Blur()
		}
		return nil
	}
	field := fields[m.choiceFieldIndex]
	if field.Multi && !toggle {
		m.choiceOpen = false
		m.choiceFilter.Blur()
		return nil
	}
	name := opts[m.choiceCursor]
	chosen := m.choiceSelected[field.Name]
	if chosen == nil {
		chosen = map[string]bool{}
		m.choiceSelected[field.Name] = chosen
	}
	if !field.Multi {
		if chosen[name] && !field.Required {
			delete(chosen, name)
		} else {
			clear(chosen)
			chosen[name] = true
		}
		m.choiceOpen = false
		m.choiceFilter.Blur()
	} else if chosen[name] {
		delete(chosen, name)
	} else {
		chosen[name] = true
	}

	return nil
}

func (m *formModel) updateChoicePicker(key tea.KeyMsg) tea.Cmd {
	fields := m.applicableChoiceFields()
	if m.choiceFieldIndex >= len(fields) {
		return nil
	}
	if ytcli.IsScalarField(fields[m.choiceFieldIndex].ValueType) {
		return m.updateScalarPicker(fields[m.choiceFieldIndex], key)
	}
	opts := m.filteredChoiceOptions()
	switch {
	case matchesConfiguredAction(m.cfg, "picker.cancel", key.String()):
		m.choiceOpen = false
		m.choiceFilter.Blur()
	case matchesConfiguredAction(m.cfg, "picker.previous", key.String()):
		if m.choiceCursor > 0 {
			m.choiceCursor--
		}
	case matchesConfiguredAction(m.cfg, "picker.next", key.String()):
		if m.choiceCursor < len(opts)-1 {
			m.choiceCursor++
		}
	case matchesConfiguredAction(m.cfg, "picker.open", key.String()) || matchesConfiguredAction(m.cfg, "picker.toggle", key.String()):
		return m.activateChoicePicker(matchesConfiguredAction(m.cfg, "picker.toggle", key.String()))

	case matchesConfiguredAction(m.cfg, "picker.tab", key.String()):
		if m.choiceCursor < len(opts)-1 {
			m.choiceCursor++
		}
	default:
		before := m.choiceFilter.Value()
		updated, cmd := m.choiceFilter.Update(key)
		m.choiceFilter = updated
		if before != m.choiceFilter.Value() {
			m.choiceCursor = 0
		}
		return cmd
	}
	return nil
}

func (m formModel) renderChoiceFields(width int) string {
	fields := m.applicableChoiceFields()
	if len(fields) == 0 {
		return ""
	}
	var rows []string
	for i, field := range fields {
		if field.Unsupported {
			label := truncateString(terminalLine(field.Name)+": Unsupported field type / visibility rule", width-7)
			if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
				rows = append(rows, StyleSelected.Width(width-2).Render("▶ "+label))
			} else {
				rows = append(rows, "  "+StyleSubtext.Render(label))
			}
			continue
		}
		if ytcli.IsScalarField(field.ValueType) {
			value := m.scalarSelected[field.Name]
			if value == "" {
				value = "Not set"
			}
			prefix := "  "
			if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
				prefix = "▶ "
			}
			label := truncateString(terminalLine(field.Name+": "+value), width-7)
			if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
				rows = append(rows, StyleSelected.Width(width-2).Render(prefix+label))
			} else {
				rows = append(rows, prefix+label)
			}
			continue
		}
		if field.Date {
			display := "Not set"
			if date := m.dateSelected[field.Name]; date != nil {
				display = calendarDateUTC(*date).Format("2006-01-02")
			}
			label := truncateString(terminalLine(field.Name+": "+display), width-7)
			prefix := "  "
			if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
				prefix = "▶ "
			}
			value := prefix + label
			if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
				rows = append(rows, StyleSelected.Width(width-2).Render(value))
			} else {
				rows = append(rows, value)
			}
			continue
		}
		choices := m.selectedChoiceValues(field)
		display := "(Default)"
		if len(choices) > 0 {
			display = strings.Join(choices, ", ")
		}
		label := terminalLine(field.Name + ": " + display)
		label = truncateString(label, width-7)
		prefix := "  "
		if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
			prefix = "▶ "
		}
		line := prefix + label
		if m.focusIndex == fieldChoices && i == m.choiceFieldIndex {
			rows = append(rows, StyleSelected.Width(width-2).Render(line))
		} else {
			rows = append(rows, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render(line))
		}
	}
	return strings.Join(rows, "\n")
}

// Keep pointer hit-testing and the visual picker on the same header layout.
func (m formModel) choicePickerHeader(field ytcli.ChoiceField) []string {
	return []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render(terminalLine(field.Name)),
		"", m.choiceFilter.View(), "",
	}
}

func (m formModel) renderChoicePicker() string {
	fields := m.applicableChoiceFields()
	if len(fields) == 0 || m.choiceFieldIndex >= len(fields) {
		return ""
	}
	field := fields[m.choiceFieldIndex]
	if ytcli.IsScalarField(field.ValueType) {
		return m.renderScalarPicker(field)
	}
	if field.Date {
		return m.renderDatePicker(field)
	}
	width := m.width - 12
	if width > 64 {
		width = 64
	}
	if width < 20 {
		width = 20
	}
	visible := m.height - 14
	if visible > 10 {
		visible = 10
	}
	if visible < 2 {
		visible = 2
	}
	opts := m.filteredChoiceOptions()
	lines := m.choicePickerHeader(field)
	first := 0
	if m.choiceCursor >= visible {
		first = m.choiceCursor - visible + 1
	}
	for i := first; i < len(opts) && i < first+visible; i++ {
		symbol := "○"
		if field.Multi {
			symbol = "☐"
		}
		if m.choiceSelected[field.Name][opts[i]] {
			if field.Multi {
				symbol = "☑"
			} else {
				symbol = "◉"
			}
		}
		labelText := symbol + " " + opts[i]
		if m.isEdit && !slices.Contains(field.Options, opts[i]) {
			labelText += " (unavailable)"
		}
		label := truncateString(terminalLine(labelText), width-3)
		if i == m.choiceCursor {
			lines = append(lines, StyleSelected.Width(width-2).Render(label))
		} else {
			lines = append(lines, label)
		}
	}
	if len(opts) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching values"))
	}
	help := configuredActionHint(m.cfg, "picker.previous") + "/" + configuredActionHint(m.cfg, "picker.next") +
		" Move · " + configuredActionHint(m.cfg, "picker.open") + " Apply · " +
		configuredActionHint(m.cfg, "picker.toggle") + " Toggle · " +
		configuredActionHint(m.cfg, "picker.tab") + " Next · " + configuredActionHint(m.cfg, "picker.cancel") + " Close"
	if m.width < 50 {
		help = configuredActionHint(m.cfg, "picker.open") + " Apply · " + configuredActionHint(m.cfg, "picker.cancel") + " Back"
	} else if m.width < 66 {
		help = configuredActionHint(m.cfg, "picker.open") + " Apply · " + configuredActionHint(m.cfg, "picker.toggle") +
			" Toggle · " + configuredActionHint(m.cfg, "picker.cancel") + " Back"
	}
	lines = append(lines, "", StyleHelp.Render(help))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Render(strings.Join(lines, "\n"))
}
