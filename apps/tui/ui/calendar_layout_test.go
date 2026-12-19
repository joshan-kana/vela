package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
	"time"
)

func TestCalendarDialogFitsCompactTerminal(t *testing.T) {
	for _, size := range []struct{ w, h int }{{42, 14}, {45, 16}, {55, 18}, {80, 24}} {
		m := newFormModel(nil, &config.Config{})
		m.width, m.height = size.w-4, size.h-3
		m.dateCursor = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
		m.dateSelected = map[string]*int64{}
		popup := m.renderDatePicker(ytcli.ChoiceField{Name: "Deadline", ValueType: "date", Date: true})
		if width, height := lipgloss.Width(popup), lipgloss.Height(popup); width > m.width || height > m.height {
			t.Errorf("calendar doesn't fit %dx%d inner panel: %dx%d (limit %dx%d)", size.w, size.h, width, height, m.width, m.height)
		}
		if m.height < 18 && !strings.Contains(stripAnsi(popup), "Ctrl+Y Help") {
			t.Errorf("compact calendar does not expose reachable Help: %s", stripAnsi(popup))
		}
	}
}

func TestCompactCalendarAlwaysShowsSelectedDayInSixWeekMonths(t *testing.T) {
	for _, size := range []struct{ w, h int }{{42, 14}, {45, 16}, {55, 18}} {
		m := newFormModel(nil, &config.Config{})
		m.width, m.height = size.w-4, size.h-3
		m.dateCursor = time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
		popup := m.renderDatePicker(ytcli.ChoiceField{Name: "Deadline", Date: true, ValueType: "date"})
		if !strings.Contains(stripAnsi(popup), "31 ") {
			t.Errorf("selected date is hidden at %dx%d: %s", size.w, size.h, stripAnsi(popup))
		}
	}
}

func TestCompactCalendarRetainsContextualHelpAndEditorFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{}
	m := NewAppModel("")
	m.state = stateForm
	m.cfg = cfg
	m.width, m.height = 45, 16
	m.form = newFormModel(nil, cfg)
	m.form.width, m.form.height = 41, 13
	m.form.projects = []ytcli.Project{{ShortName: "AA"}}
	m.form.projectChoices = map[string][]ytcli.ChoiceField{"AA": {{Name: "Due", ValueType: "date", Date: true}}}
	m.form.projectFieldsSeen = map[string]bool{"AA": true}
	m.form.dateSelected = map[string]*int64{}
	m.form.dateCursor = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.form.dateOpen = true
	if m.contextualHelpHint() != "Ctrl+Y" {
		t.Fatal("calendar has no modified Help binding")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow || !strings.Contains(stripAnsi(m.renderHelpPopup()), "Next day") {
		t.Fatal("calendar Help did not show its current actions")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || !m.form.dateOpen {
		t.Fatal("Help Esc leaked out of calendar")
	}
}

func TestCalendarRemappedHintsKeepCompactHeightBudget(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"calendar.previousDay": {"ctrl+e"}, "calendar.nextDay": {"ctrl+t"},
		"calendar.previousWeek": {"ctrl+p"}, "calendar.nextWeek": {"ctrl+n"},
		"calendar.select": {"alt+s"}, "calendar.cancel": {"alt+x"},
		"global.help": {"alt+h"},
	}}
	m := newFormModel(nil, cfg)
	m.width, m.height = 38, 11
	m.dateCursor = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	popup := m.renderDatePicker(ytcli.ChoiceField{Name: "Deadline", ValueType: "date", Date: true})
	if width, height := lipgloss.Width(popup), lipgloss.Height(popup); width > m.width || height > m.height {
		t.Errorf("remapped compact calendar overflow: %dx%d (limit %dx%d)", width, height, m.width, m.height)
	}
	if content := stripAnsi(popup); !strings.Contains(content, "Alt+H Help") || strings.Contains(content, "Ctrl+Y Help") {
		t.Errorf("calendar advertised the wrong configured Help binding: %s", content)
	}
}
