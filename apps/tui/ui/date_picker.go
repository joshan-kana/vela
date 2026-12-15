package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

// YouTrack date-only fields are calendar days represented as UTC milliseconds.
// Never interpret their civil date in the workstation's local timezone.
func calendarDateUTC(timestamp int64) time.Time { return time.UnixMilli(timestamp).UTC() }

func calendarDayUTC(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
}

func sameDateValue(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// Shift to the requested month without allowing short months to overflow.
func moveCalendarMonth(day time.Time, months int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 12, 0, 0, 0, time.UTC)
	lastDay := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day.Day(), lastDay)-1)
}

// Calendar actions are resolved once, then shared by keyboard and pointer.
func (m *formModel) applyCalendarAction(id string) {
	m.datePointerArmed = false
	fields := m.applicableChoiceFields()
	if m.choiceFieldIndex < 0 || m.choiceFieldIndex >= len(fields) {
		m.dateOpen = false
		return
	}
	switch id {
	case "calendar.cancel":
		m.dateOpen = false
	case "calendar.previousDay":
		m.dateCursor = m.dateCursor.AddDate(0, 0, -1)
	case "calendar.nextDay":
		m.dateCursor = m.dateCursor.AddDate(0, 0, 1)
	case "calendar.previousWeek":
		m.dateCursor = m.dateCursor.AddDate(0, 0, -7)
	case "calendar.nextWeek":
		m.dateCursor = m.dateCursor.AddDate(0, 0, 7)
	case "calendar.previousMonth":
		m.dateCursor = moveCalendarMonth(m.dateCursor, -1)
	case "calendar.nextMonth":
		m.dateCursor = moveCalendarMonth(m.dateCursor, 1)
	case "calendar.today":
		m.dateCursor = calendarDayUTC(time.Now())
	case "calendar.clear":
		if m.dateSelected == nil {
			m.dateSelected = map[string]*int64{}
		}
		m.dateSelected[fields[m.choiceFieldIndex].Name] = nil
		m.dateOpen = false
	case "calendar.select":
		m.applyDate()
	}
}

func (m *formModel) updateDatePicker(key tea.KeyMsg) tea.Cmd {
	for _, id := range []string{
		"calendar.cancel", "calendar.previousDay", "calendar.nextDay",
		"calendar.previousWeek", "calendar.nextWeek",
		"calendar.previousMonth", "calendar.nextMonth", "calendar.today",
		"calendar.clear", "calendar.select",
	} {
		if matchesConfiguredAction(m.cfg, id, key.String()) {
			m.applyCalendarAction(id)
			break
		}
	}
	return nil
}

// A single grid definition drives rendering and terminal-cell hitboxes.
type datePickerGrid struct {
	first                                        time.Time
	weekday, firstWeek, visibleWeeks, headerRows int
}

func (m formModel) dateGrid() datePickerGrid {
	first := time.Date(m.dateCursor.Year(), m.dateCursor.Month(), 1, 0, 0, 0, 0, time.UTC)
	weekday := (int(first.Weekday()) + 6) % 7
	weeks := (weekday + first.AddDate(0, 1, -1).Day() + 6) / 7
	grid := datePickerGrid{first: first, weekday: weekday, visibleWeeks: weeks, headerRows: 4}
	if m.height < 18 {
		grid.headerRows = 2
		footerRows := 2
		if configuredModifiedHelpHint(m.cfg) != "" {
			footerRows++
		}
		grid.visibleWeeks = min(weeks, max(1, m.height-6-footerRows))
		cursorWeek := (weekday + m.dateCursor.Day() - 1) / 7
		grid.firstWeek = min(max(0, cursorWeek-grid.visibleWeeks/2), max(0, weeks-grid.visibleWeeks))
	}
	return grid
}

func (m *formModel) applyDate() {
	m.datePointerArmed = false
	fields := m.applicableChoiceFields()
	if m.choiceFieldIndex < 0 || m.choiceFieldIndex >= len(fields) || !fields[m.choiceFieldIndex].Date {
		return
	}
	day := calendarDayUTC(m.dateCursor).UnixMilli()
	if m.dateSelected == nil {
		m.dateSelected = map[string]*int64{}
	}
	m.dateSelected[fields[m.choiceFieldIndex].Name] = &day
	m.dateOpen = false
}

func (m formModel) renderDatePicker(field ytcli.ChoiceField) string {
	width := min(44, m.width-10)
	if width < 30 {
		width = 30
	}
	grid := m.dateGrid()
	first, weekday := grid.first, grid.weekday
	compact := m.height < 18
	var lines []string
	if compact {
		lines = []string{
			lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(terminalLine(field.Name) + " · " + m.dateCursor.Format("Jan 2006")),
			" Mo Tu We Th Fr Sa Su",
		}
	} else {
		lines = []string{
			lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(terminalLine(field.Name)),
			"", lipgloss.NewStyle().Bold(true).Render(m.dateCursor.Format("January 2006")), " Mo Tu We Th Fr Sa Su",
		}
	}
	helpHint := configuredModifiedHelpHint(m.cfg)
	selected := m.dateSelected[field.Name]
	for week := grid.firstWeek; week < grid.firstWeek+grid.visibleWeeks; week++ {
		var parts []string
		for wd := 0; wd < 7; wd++ {
			day := first.AddDate(0, 0, week*7+wd-weekday)
			if day.Month() != first.Month() {
				parts = append(parts, "   ")
				continue
			}
			label := fmt.Sprintf("%2d ", day.Day())
			if day.Year() == m.dateCursor.Year() && day.YearDay() == m.dateCursor.YearDay() {
				label = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorBg)).Background(lipgloss.Color(ColorCyan)).Bold(true).Render(label)
			} else if selected != nil && day.Format("2006-01-02") == calendarDateUTC(*selected).Format("2006-01-02") {
				label = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGreen)).Bold(true).Render(label)
			}
			parts = append(parts, label)
		}
		lines = append(lines, " "+strings.Join(parts, ""))
	}
	dayHint := configuredActionHint(m.cfg, "calendar.previousDay") + "/" + configuredActionHint(m.cfg, "calendar.nextDay") + " Day · " +
		configuredActionHint(m.cfg, "calendar.previousWeek") + "/" + configuredActionHint(m.cfg, "calendar.nextWeek") + " Week"
	if compact {
		// Preserve both essential controls as whole, clickable labels. Use
		// the navigation line only when Set and Back fit together.
		hintWidth := max(10, width-5)
		confirm := calendarActionLabel(m.cfg, "calendar.select", "Set", hintWidth)
		cancel := calendarActionLabel(m.cfg, "calendar.cancel", "Back", hintWidth)
		if lipgloss.Width(confirm+" · "+cancel) <= hintWidth {
			lines = append(lines, StyleHelp.Render(truncateString(dayHint, hintWidth)),
				StyleHelp.Render(confirm+" · "+cancel))
		} else {
			lines = append(lines, StyleHelp.Render(confirm), StyleHelp.Render(cancel))
		}
		if helpHint != "" {
			lines = append(lines, StyleHelp.Render(calendarVisibleHint(helpHint+" Help", "Help", hintWidth)))
		}
	} else {
		controls := []string{
			configuredActionHint(m.cfg, "calendar.previousMonth") + "/" + configuredActionHint(m.cfg, "calendar.nextMonth") + " Month",
			configuredActionHint(m.cfg, "calendar.today") + " Today",
			configuredActionHint(m.cfg, "calendar.select") + " Set",
			configuredActionHint(m.cfg, "calendar.clear") + " Clear",
			configuredActionHint(m.cfg, "calendar.cancel") + " Back",
		}
		lines = append(lines, "", StyleHelp.Render(truncateString(dayHint, width-5)))
		for _, hint := range packCalendarHints(controls, width-5) {
			lines = append(lines, StyleHelp.Render(hint))
		}
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}

func calendarVisibleHint(full, fallback string, width int) string {
	if lipgloss.Width(full) <= width {
		return full
	}
	return fallback
}

func calendarActionLabel(cfg *config.Config, id, label string, width int) string {
	return calendarVisibleHint(configuredActionHint(cfg, id)+" "+label, label, width)
}

// Keep whole calendar controls on a single physical line. In particular,
// clicking a shortcut must never depend on a label split by terminal wrapping.
func packCalendarHints(controls []string, width int) []string {
	var lines []string
	current := ""
	for _, control := range controls {
		if current != "" && lipgloss.Width(current+" · "+control) > width {
			lines = append(lines, current)
			current = ""
		}
		if current != "" {
			current += " · "
		}
		current += truncateString(control, width)
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
