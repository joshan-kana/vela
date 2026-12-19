package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// A filter is a piece of a YouTrack query, constructed from project schema
// choices rather than from local field-name assumptions.
type issueFilter struct {
	Field  string
	Values []string
}

type issueFilterFieldsMsg struct {
	Request uint64
	Project string
	Fields  []ytcli.ChoiceField
	Err     error
}

func issueFieldQueryName(name string) string {
	if strings.ContainsAny(name, " \t\n\r:{}(),;") {
		return "{" + strings.ReplaceAll(name, "}", "\\}") + "}"
	}
	return name
}

func issueFilterQueryPart(filter issueFilter) string {
	values := make([]string, 0, len(filter.Values))
	for _, value := range filter.Values {
		values = append(values, issueFieldQueryName(value))
	}
	return issueFieldQueryName(filter.Field) + ": " + strings.Join(values, ", ")
}

// Keep the saved search as one operand. YouTrack gives AND higher priority
// than OR, so appending a field directly would filter only the final OR arm.
func queryWithFilters(base string, filters []issueFilter) string {
	if len(filters) == 0 {
		return base
	}
	parts := make([]string, 0, len(filters)+1)
	if strings.TrimSpace(base) != "" {
		parts = append(parts, "("+base+")")
	}
	for _, filter := range filters {
		parts = append(parts, issueFilterQueryPart(filter))
	}
	return strings.Join(parts, " and ")
}

func (m issuesModel) fullIssueQuery() string {
	if m.workMode {
		return queryWithFilters("", m.appliedFilters)
	}
	return queryWithFilters(m.baseQuery, m.appliedFilters)
}

func (m *issuesModel) startSchemaFilter() tea.Cmd {
	m.schemaFilterRequest++
	request := m.schemaFilterRequest
	project := m.selectedIssueProjectCode()
	if project == "" {
		m.schemaFilterOpen = true
		m.schemaFilterProject = ""
		m.schemaFilterStage = "error"
		m.schemaFilterErr = fmt.Errorf("open a project or select an issue to discover the available project fields")
		return nil
	}
	m.schemaFilterOpen = true
	m.schemaFilterProject = project
	m.schemaFilterStage = "loading"
	m.schemaFilterFields = nil
	m.schemaFilterCursor = 0
	m.schemaFilterChosen = map[string]bool{}
	m.schemaFilterErr = nil
	m.schemaFilterInput = textinput.New()
	m.schemaFilterInput.Prompt = "/ "
	m.schemaFilterInput.Placeholder = "Find a project field..."
	m.schemaFilterInput.Focus()
	client := m.client.Snapshot()
	return func() tea.Msg {
		fields, err := client.GetProjectChoiceFields(project)
		return issueFilterFieldsMsg{Request: request, Project: project, Fields: fields, Err: err}
	}
}

func (m issuesModel) filterChoices() []ytcli.ChoiceField {
	var options []ytcli.ChoiceField
	for _, field := range m.schemaFilterFields {
		if len(field.Options) > 0 {
			options = append(options, field)
		}
	}
	return fuzzyFilter(options, m.schemaFilterInput.Value(), func(field ytcli.ChoiceField) string { return field.Name })
}

func (m issuesModel) filteredFieldValues() []string {
	field := m.schemaFilterField
	return fuzzyFilter(field.Options, m.schemaFilterInput.Value(), func(value string) string { return value + " " + field.OptionLabels[value] })
}

func (m *issuesModel) updateSchemaFilter(key tea.KeyMsg) tea.Cmd {
	if m.schemaFilterStage == "loading" {
		if matchesConfiguredAction(m.cfg, "picker.cancel", key.String()) {
			m.schemaFilterOpen = false
		}
		return nil
	}
	if m.schemaFilterErr != nil {
		if matchesConfiguredAction(m.cfg, "picker.cancel", key.String()) {
			m.schemaFilterOpen = false
		}
		return nil
	}
	switch {
	case matchesConfiguredAction(m.cfg, "picker.cancel", key.String()):
		if m.schemaFilterStage == "values" {
			m.schemaFilterStage = "fields"
			m.schemaFilterCursor = 0
			m.schemaFilterInput.SetValue("")
			return nil
		}
		m.schemaFilterOpen = false
		m.schemaFilterInput.Blur()
		return nil
	case matchesConfiguredAction(m.cfg, "picker.previous", key.String()):
		m.schemaFilterCursor = max(0, m.schemaFilterCursor-1)
		return nil
	case matchesConfiguredAction(m.cfg, "picker.next", key.String()) || matchesConfiguredAction(m.cfg, "picker.tab", key.String()):
		count := len(m.filterChoices())
		if m.schemaFilterStage == "values" {
			count = len(m.filteredFieldValues())
		}
		m.schemaFilterCursor = min(max(0, count-1), m.schemaFilterCursor+1)
		return nil
	case matchesConfiguredAction(m.cfg, "picker.toggle", key.String()):
		if m.schemaFilterStage == "values" {
			options := m.filteredFieldValues()
			if m.schemaFilterCursor < len(options) {
				value := options[m.schemaFilterCursor]
				m.schemaFilterChosen[value] = !m.schemaFilterChosen[value]
			}
			return nil
		}
	case matchesConfiguredAction(m.cfg, "picker.open", key.String()):
		if m.schemaFilterStage == "fields" {
			options := m.filterChoices()
			if m.schemaFilterCursor >= len(options) {
				return nil
			}
			m.schemaFilterField = options[m.schemaFilterCursor]
			m.schemaFilterStage = "values"
			m.schemaFilterCursor = 0
			m.schemaFilterInput.SetValue("")
			m.schemaFilterInput.Placeholder = "Find allowed values..."
			m.schemaFilterChosen = map[string]bool{}
			return nil
		}
		var values []string
		for _, value := range m.schemaFilterField.Options {
			if m.schemaFilterChosen[value] {
				values = append(values, value)
			}
		}
		if len(values) == 0 {
			options := m.filteredFieldValues()
			if m.schemaFilterCursor < len(options) {
				values = append(values, options[m.schemaFilterCursor])
			}
		}
		if len(values) == 0 {
			return nil
		}
		// Replacing an existing field filter does not overwrite its base saved query.
		next := make([]issueFilter, 0, len(m.appliedFilters)+1)
		for _, filter := range m.appliedFilters {
			if filter.Field != m.schemaFilterField.Name {
				next = append(next, filter)
			}
		}
		m.appliedFilters = append(next, issueFilter{Field: m.schemaFilterField.Name, Values: values})
		m.schemaFilterOpen = false
		m.schemaFilterInput.Blur()
		return m.reloadWithFilters()
	}
	previous := m.schemaFilterInput.Value()
	input, cmd := m.schemaFilterInput.Update(key)
	m.schemaFilterInput = input
	if previous != input.Value() {
		m.schemaFilterCursor = 0
	}
	return cmd
}

func (m *issuesModel) reloadWithFilters() tea.Cmd {
	m.generation++
	m.loadingPage = false
	m.pageErr = nil
	m.query = m.fullIssueQuery()
	m.searchInput.SetValue("")
	m.lastSelectedIssueID = ""
	m.skip = 0
	m.loadedAll = false
	m.loading = true
	m.err = nil
	m.issues = nil
	if m.cache != nil {
		delete(m.cache, m.cacheKey())
	}
	return m.loadIssuesCmd()
}

func (m issuesModel) renderSchemaFilter() string {
	width := min(72, max(22, m.width-10))
	maxRows := max(2, min(14, m.height-12))
	title := "Filter issues"
	if m.schemaFilterStage == "values" {
		title = m.schemaFilterField.Name
	}
	lines := []string{lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render(terminalLine(title)), ""}
	switch {
	case m.schemaFilterStage == "loading":
		lines = append(lines, StyleSubtext.Render("Loading project fields..."))
	case m.schemaFilterErr != nil:
		lines = append(lines, StyleErrorMessage.Render(terminalLine(m.schemaFilterErr.Error())))
	default:
		lines = append(lines, m.schemaFilterInput.View(), "")
		var entries []string
		if m.schemaFilterStage == "fields" {
			for _, field := range m.filterChoices() {
				entries = append(entries, field.Name)
			}
		} else {
			for _, value := range m.filteredFieldValues() {
				marker := "[ ]"
				if m.schemaFilterChosen[value] {
					marker = "[x]"
				}
				label := value
				if display := m.schemaFilterField.OptionLabels[value]; display != "" {
					label = display
				}
				entries = append(entries, marker+" "+label)
			}
		}
		if len(entries) == 0 {
			lines = append(lines, StyleSubtext.Render("No available choices."))
		}
		first := max(0, m.schemaFilterCursor-maxRows+1)
		for i := first; i < len(entries) && i < first+maxRows; i++ {
			label := truncateString(terminalLine(entries[i]), width-7)
			if i == m.schemaFilterCursor {
				lines = append(lines, StyleSelected.Render("▸ "+label))
			} else {
				lines = append(lines, "  "+label)
			}
		}
	}
	hint := "Type to find · " + configuredActionHint(m.cfg, "picker.previous") + "/" + configuredActionHint(m.cfg, "picker.next") + " Move · " + configuredActionHint(m.cfg, "picker.open") + " Select · " + configuredActionHint(m.cfg, "picker.cancel") + " Back"
	if m.schemaFilterStage == "values" {
		hint = configuredActionHint(m.cfg, "picker.toggle") + " Toggle · " + configuredActionHint(m.cfg, "picker.open") + " Apply · " + configuredActionHint(m.cfg, "picker.cancel") + " Back"
	}
	lines = append(lines, "", StyleHelp.Render(hint))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}

func (m issuesModel) appliedFilterSummary() string {
	if len(m.appliedFilters) == 0 {
		return ""
	}
	names := make([]string, 0, len(m.appliedFilters))
	for _, filter := range m.appliedFilters {
		names = append(names, filter.Field+": "+strings.Join(filter.Values, ", "))
	}
	sort.Strings(names)
	return strings.Join(names, " · ")
}
