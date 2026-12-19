package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Calendar hitboxes are aligned with the same month grid and centered popup
// used for rendering; a click never reaches the form underneath.
func (m AppModel) clickDatePicker(x, y int) (tea.Model, tea.Cmd) {
	fields := m.form.applicableChoiceFields()
	if m.form.choiceFieldIndex < 0 || m.form.choiceFieldIndex >= len(fields) ||
		!fields[m.form.choiceFieldIndex].Date || !m.form.dateOpen {
		return m, nil
	}
	popup := m.form.renderDatePicker(fields[m.form.choiceFieldIndex])
	w, h := lipgloss.Width(popup), lipgloss.Height(popup)
	left, top := max(0, (m.width-w)/2), max(0, (m.height-h)/2)
	x, y = x-left, y-top
	if x < 0 || x >= w || y < 0 || y >= h {
		return m, nil
	}
	grid := m.form.dateGrid()
	dayStart := 2 + grid.headerRows
	if y >= dayStart && y < dayStart+grid.visibleWeeks && x >= 4 && x < 25 {
		col := (x - 4) / 3
		row := y - dayStart + grid.firstWeek
		day := grid.first.AddDate(0, 0, row*7+col-grid.weekday)
		if day.Month() != grid.first.Month() {
			return m, nil
		}
		if m.form.datePointerArmed && day.Year() == m.form.datePointerDay.Year() &&
			day.YearDay() == m.form.datePointerDay.YearDay() {
			m.form.applyDate()
		} else {
			m.form.dateCursor = calendarDayUTC(day)
			m.form.datePointerDay = m.form.dateCursor
			m.form.datePointerArmed = true
		}
		return m, nil
	}

	lines := strings.Split(stripAnsi(popup), "\n")
	if y >= len(lines) {
		return m, nil
	}
	line := lines[y]
	hit := func(label string) bool {
		at := strings.Index(line, label)
		if at < 0 {
			return false
		}
		start := ansi.StringWidth(line[:at])
		return x >= start && x < start+ansi.StringWidth(label)
	}
	for _, item := range []struct {
		id, label string
	}{
		{"calendar.today", "Today"},
		{"calendar.clear", "Clear"},
		{"calendar.select", "Set"},
		{"calendar.cancel", "Back"},
	} {
		label := configuredActionHint(m.cfg, item.id) + " " + item.label
		if m.form.height < 18 && (item.id == "calendar.select" || item.id == "calendar.cancel") {
			label = calendarActionLabel(m.cfg, item.id, item.label, max(10, min(44, m.form.width-10)-5))
		}
		if hit(label) {
			m.form.applyCalendarAction(item.id)
			return m, nil
		}
	}
	for _, pair := range []struct{ prev, next, label string }{
		{"calendar.previousDay", "calendar.nextDay", "Day"},
		{"calendar.previousWeek", "calendar.nextWeek", "Week"},
		{"calendar.previousMonth", "calendar.nextMonth", "Month"},
	} {
		prev := configuredActionHint(m.cfg, pair.prev)
		next := configuredActionHint(m.cfg, pair.next)
		segment := prev + "/" + next + " " + pair.label
		at := strings.Index(line, segment)
		if at < 0 {
			continue
		}
		start := ansi.StringWidth(line[:at])
		if x >= start && x < start+ansi.StringWidth(prev) {
			m.form.applyCalendarAction(pair.prev)
		} else if x >= start+ansi.StringWidth(prev)+1 && x < start+ansi.StringWidth(prev+"/"+next) {
			m.form.applyCalendarAction(pair.next)
		}
		return m, nil
	}
	return m, nil
}
