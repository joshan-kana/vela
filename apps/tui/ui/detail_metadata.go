package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func issueStateValue(issue *ytcli.Issue) string {
	if issue == nil {
		return ""
	}
	for _, field := range issue.CustomFields {
		if field.Type == "StateIssueCustomField" {
			return issue.ExtractStringField(field.Name)
		}
	}
	return issue.State()
}

func displayedValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "Not set"
	}
	return value
}

// Project schemas define how custom-field values are interpreted. Date-only
// fields use a UTC calendar date; date-time fields use the viewer's timezone.
func (m detailModel) fieldDisplay(field ytcli.CustomField) string {
	kind := ""
	for _, schema := range m.projectFields {
		if schema.Name == field.Name {
			kind = schema.ValueType
			break
		}
	}
	if kind == "" && field.Type == "DateIssueCustomField" {
		kind = "date"
	}
	if number, ok := field.Value.(float64); ok {
		switch kind {
		case "date":
			return time.UnixMilli(int64(number)).UTC().Format("2006-01-02")
		case "date and time":
			return time.UnixMilli(int64(number)).In(time.Local).Format("2006-01-02 15:04")
		}
	}
	return ytcli.Issue{CustomFields: []ytcli.CustomField{field}}.ExtractStringField(field.Name)
}

func (m detailModel) fieldDisplayByName(name string) string {
	if m.issue == nil {
		return ""
	}
	for _, field := range m.issue.CustomFields {
		if field.Name == name {
			return m.fieldDisplay(field)
		}
	}
	return ""
}

func (m detailModel) metadataView() string {
	if m.issue == nil {
		return ""
	}
	issue := m.issue
	width := max(14, m.width-4)
	project := ""
	if issue.Project != nil {
		project = issue.Project.Name
	}
	heading := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render(terminalLine(issue.IDReadable))
	if project != "" {
		heading += "  " + StyleSubtext.Render(truncateString(terminalLine(project), max(8, width-len(issue.IDReadable)-5)))
	}
	title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Bold(true).Width(width).Render(terminalLine(issue.Summary))
	if !m.compactLayout() {
		return lipgloss.JoinVertical(lipgloss.Left, heading, title)
	}
	// Compact keeps essential metadata in the reading flow, with the rest
	// immediately reachable via the field inspector.
	status := fmt.Sprintf("%s · %s", displayedValue(issueStateValue(issue)), displayedValue(issue.Assignee()))
	status = terminalLine(status)
	if lipgloss.Width(status) > width {
		status = truncateString(status, width)
	}
	header := []string{heading, title, StyleSubtext.Render(status)}
	// Small terminals need reading room more than repeated hierarchy metadata.
	// Parent and subtasks remain reachable through their actions and Relations.
	if m.width > 50 || m.height > 17 {
		if parents := issue.Parents(); len(parents) > 0 {
			header = append(header, StyleSubtext.Render(truncateCells(terminalLine("Parent: "+parents[0].IDReadable)+" · "+m.modalHint("detail.parent")+" Open", width)))
		}
		if children := issue.Children(); len(children) > 0 {
			header = append(header, StyleSubtext.Render(fmt.Sprintf("Subtasks: %d · Tab Relations", len(children))))
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, header...)
}

// The properties rail is a compact index of the issue's actual fields. The
// same entries are used by its pointer targets, so a row cannot edit a
// different field from the one displayed.
type detailProperty struct {
	label  string
	value  string
	field  string
	action string
}

func (m detailModel) issueProperties() []detailProperty {
	if m.issue == nil {
		return nil
	}
	issue := m.issue
	stateField := "State"
	for _, field := range issue.CustomFields {
		if field.Type == "StateIssueCustomField" {
			stateField = field.Name
			break
		}
	}
	items := []detailProperty{
		{label: "State", value: displayedValue(issueStateValue(issue)), field: stateField},
		{label: "Assignee", value: displayedValue(issue.Assignee()), field: "Assignee"},
	}
	if parents := issue.Parents(); len(parents) > 0 {
		items = append(items, detailProperty{label: "Parent", value: parents[0].IDReadable + " " + parents[0].Summary, action: "detail.parent"})
	}
	if children := issue.Children(); len(children) > 0 {
		items = append(items, detailProperty{label: "Subtasks", value: fmt.Sprintf("%d related tasks", len(children)), action: "relations"})
	}
	seen := map[string]bool{}
	for _, field := range issue.CustomFields {
		if field.Name == "" || field.Type == "StateIssueCustomField" || strings.EqualFold(field.Name, "Assignee") {
			continue
		}
		value := strings.TrimSpace(m.fieldDisplay(field))
		if value == "" || strings.EqualFold(value, "null") || seen[strings.ToLower(field.Name)] {
			continue
		}
		seen[strings.ToLower(field.Name)] = true
		items = append(items, detailProperty{label: field.Name, value: value, field: field.Name})
	}
	if issue.Reporter != nil {
		items = append(items, detailProperty{label: "Reporter", value: issue.Reporter.DisplayName()})
	}
	if issue.Updated != 0 {
		items = append(items, detailProperty{label: "Updated", value: issue.UpdatedTime()})
	}
	return items
}

func (m detailModel) visibleIssueProperties(height int) []detailProperty {
	items := m.issueProperties()
	return items[:min(len(items), max(1, height-6))]
}

// The right rail stays secondary to the active reading pane. One-line
// properties leave room for both issue content and the available field values.
func (m detailModel) propertiesRail(width, height int) string {
	if m.issue == nil {
		return ""
	}
	// Border and horizontal padding consume four cells before content.
	inner := max(11, width-6)
	entries := m.visibleIssueProperties(height)
	items := m.issueProperties()
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Properties"),
		"",
	}
	// Lip Gloss Width includes horizontal padding; content has two fewer cells.
	contentWidth := inner - 2
	labelWidth := min(12, max(6, contentWidth/3))
	for _, item := range entries {
		label := truncateCells(terminalLine(item.label), labelWidth)
		value := truncateCells(terminalLine(item.value), max(4, contentWidth-labelWidth-2))
		label += strings.Repeat(" ", max(0, labelWidth-lipgloss.Width(label)))
		lines = append(lines, StyleSubtext.Render(label)+"  "+value)
	}
	if len(items) > len(entries) {
		lines = append(lines, StyleSubtext.Render(fmt.Sprintf("+%d additional fields", len(items)-len(entries))))
	}
	lines = append(lines, "", StyleHelp.Render(m.modalHint("detail.field")+"  Edit project fields"))
	if len(m.pendingUploads) > 0 {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorYellow)).Render(
			fmt.Sprintf("Pending uploads %d · U Retry", len(m.pendingUploads))))
	}
	if m.pendingUploadError != "" {
		lines = append(lines, StyleErrorMessage.Render(truncateCells(terminalLine(m.pendingUploadError), inner)))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorOverlay)).
		Padding(0, 1).Width(inner).
		Render(strings.Join(lines, "\n"))
}

func (m detailModel) sectionTabs() string {
	names := []string{"Description", "Activity", "Relations", "Files"}
	counts := []int{0, len(m.activities), len(m.linkedIssues), 0}
	if m.issue != nil {
		counts[3] = len(m.issue.Attachments)
	}
	compact := m.width < 70
	var labels []string
	for i, name := range names {
		if compact {
			name = []string{"Desc", "Activity", "Links", "Files"}[i]
		}
		if i > 0 {
			marker := ""
			if i == 1 && m.activityHasMore {
				marker = "+"
			}
			name = fmt.Sprintf("%s %d%s", name, counts[i], marker)
		}
		if i == m.activeViewport {
			labels = append(labels, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Underline(true).Render(name))
		} else {
			labels = append(labels, StyleSubtext.Render(name))
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Left, strings.Join(labels, "   "))
}
