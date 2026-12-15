package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestCalendarMonthNavigationClampsDays(t *testing.T) {
	for _, tc := range []struct {
		start, want string
		action      string
	}{
		{"2027-01-31", "2027-02-28", "calendar.nextMonth"},
		{"2027-03-31", "2027-02-28", "calendar.previousMonth"},
		{"2028-01-31", "2028-02-29", "calendar.nextMonth"},
		{"2028-03-31", "2028-02-29", "calendar.previousMonth"},
		{"2026-12-31", "2027-01-31", "calendar.nextMonth"},
		{"2027-01-31", "2026-12-31", "calendar.previousMonth"},
		{"2027-02-28", "2027-03-28", "calendar.nextMonth"},
	} {
		t.Run(tc.start+"-"+tc.action, func(t *testing.T) {
			m := schemaBackedForm(t, 80, 24)
			m.form.choiceFieldIndex = 3
			start, _ := time.Parse("2006-01-02", tc.start)
			m.form.dateCursor = calendarDayUTC(start)
			m.form.dateOpen = true
			m.form.applyCalendarAction(tc.action)
			if got := m.form.dateCursor.Format("2006-01-02"); got != tc.want {
				t.Fatalf("%s from %s yielded %s, want %s", tc.action, tc.start, got, tc.want)
			}
		})
	}
}

func TestCalendarHighlightedDayRequiresTwoPointerClicks(t *testing.T) {
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		m := schemaBackedForm(t, size[0], size[1])
		m.form.choiceFieldIndex = 3
		m.form.dateCursor = calendarDayUTC(time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC))
		m.form.dateOpen = true

		popup := m.form.renderDatePicker(m.form.applicableChoiceFields()[3])
		grid := m.form.dateGrid()
		col := (int(m.form.dateCursor.Weekday()) + 6) % 7
		week := (grid.weekday+m.form.dateCursor.Day()-1)/7 - grid.firstWeek
		x := max(0, (m.width-lipgloss.Width(popup))/2) + 4 + col*3 + 1
		y := max(0, (m.height-lipgloss.Height(popup))/2) + 2 + grid.headerRows + week
		for click := 1; click <= 2; click++ {
			next, cmd := m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if cmd != nil {
				t.Fatal("a calendar date click issued an unrelated command")
			}
			if click == 1 && (!m.form.dateOpen || !m.form.datePointerArmed ||
				m.form.dateSelected["Deadline"] != nil) {
				t.Fatalf("%dx%d first click applied the highlighted day", size[0], size[1])
			}
		}
		if m.form.dateOpen || m.form.dateSelected["Deadline"] == nil {
			t.Fatalf("%dx%d second click failed to apply the day", size[0], size[1])
		}
		// Reopening the calendar must not carry a pending click into the next
		// session, even when the highlighted day is unchanged.
		m.form.openChoicePicker()
		if m.form.datePointerArmed {
			t.Fatal("reopening date picker preserved pending pointer activation")
		}
	}
}

func TestCompactCalendarKeepsRemappedActionsVisibleAndClickable(t *testing.T) {
	for _, size := range [][2]int{{42, 13}, {42, 16}, {45, 16}, {45, 17}, {80, 24}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := schemaBackedForm(t, size[0], size[1])
			m.cfg.Keybindings = map[string][]string{
				"calendar.select": {"ctrl+enter"},
				"calendar.cancel": {"shift+tab"},
			}
			if err := config.ValidateActionBindings(nil, m.cfg.Keybindings); err != nil {
				t.Fatalf("fixture used invalid custom bindings: %v", err)
			}
			m.form.cfg = m.cfg
			m.form.choiceFieldIndex = 3
			m.form.dateOpen = true
			m.form.dateCursor = calendarDayUTC(time.Date(2026, time.August, 31, 0, 0, 0, 0, time.UTC))
			popup := m.form.renderDatePicker(m.form.applicableChoiceFields()[3])
			if lipgloss.Height(popup) > m.height || lipgloss.Width(popup) > m.width {
				t.Fatalf("calendar exceeds owning surface: %dx%d in %dx%d",
					lipgloss.Width(popup), lipgloss.Height(popup), m.width, m.height)
			}
			if !strings.Contains(stripAnsi(popup), "Ctrl+ENTER Set") ||
				!strings.Contains(stripAnsi(popup), "Shift+Tab Back") {
				t.Fatalf("remapped essential controls missing: %s", stripAnsi(popup))
			}
			click := func(label string) {
				t.Helper()
				for y, line := range strings.Split(stripAnsi(m.View()), "\n") {
					if at := strings.Index(line, label); at >= 0 {
						next, _ := m.handleMouse(leftClick(ansi.StringWidth(line[:at])+1, y))
						m = next.(AppModel)
						return
					}
				}
				t.Fatalf("%q is not visible", label)
			}
			click("Shift+Tab Back")
			if m.form.dateOpen {
				t.Fatal("visible remapped Back did not close the calendar")
			}
			m.form.openChoicePicker()
			click("Ctrl+ENTER Set")
			if m.form.dateOpen || m.form.dateSelected["Deadline"] == nil {
				t.Fatal("visible remapped Set did not apply the date")
			}
		})
	}
}
