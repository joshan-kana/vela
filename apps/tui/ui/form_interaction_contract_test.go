package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func schemaBackedForm(t *testing.T, width, height int) AppModel {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state, m.width, m.height = stateForm, width, height
	m.resizeChildModels()
	m.form.loading = false
	m.form.initialProjectCode = "DEMO"
	m.form.projectChoices = map[string][]ytcli.ChoiceField{
		"DEMO": {
			{Name: "State", ValueType: "state[1]", Options: []string{"Open", "In Progress", "Done"}, Required: true},
			{Name: "Assignee", ValueType: "user[1]", Options: []string{"example", "someone"}},
			{Name: "Sprint", ValueType: "enum[*]", Multi: true, Options: []string{"Current", "Next"}},
			{Name: "Deadline", ValueType: "date", Date: true},
			{Name: "Estimate", ValueType: "integer"},
		},
	}
	m.form.projectFieldsSeen = map[string]bool{"DEMO": true}
	m.form.prepareChoiceFields(nil)
	m.form.focusIndex = fieldSummary
	m.form.focusCurrent()
	return m
}

func locateVisibleFormField(view, name string) (int, int, bool) {
	for y, line := range strings.Split(stripAnsi(view), "\n") {
		if at := strings.Index(line, name+":"); at >= 0 {
			return ansi.StringWidth(line[:at]) + 2, y, true
		}
	}
	return 0, 0, false
}

func TestFormSchemaFieldPointerFollowsRenderedRows(t *testing.T) {
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := schemaBackedForm(t, size[0], size[1])
			// Focus the schema-defined region at compact sizes, so it is not
			// tested as if a clipped row could be clicked.
			m.form.focusIndex = fieldChoices
			m.form.choiceFieldIndex = 0
			for _, tc := range []struct {
				name  string
				index int
			}{
				{"State", 0}, {"Assignee", 1}, {"Sprint", 2},
				{"Deadline", 3}, {"Estimate", 4},
			} {
				m.form.focusIndex = fieldChoices
				m.form.choiceFieldIndex = tc.index
				m.form.formScrollManual, m.form.sideScrollManual = false, false
				x, y, visible := locateVisibleFormField(m.View(), tc.name)
				if !visible {
					// At compact widths the form viewport may require the
					// selected row to be scrolled into view.
					t.Fatalf("selected %s is not visible in %dx%d form:\n%s", tc.name, size[0], size[1], stripAnsi(m.View()))
				}
				// A different focused field makes the click a selection,
				// rather than a second activation.
				m.form.focusIndex = fieldSummary
				if size[0] == 45 {
					// Keep compact view scrolled to the selected row using a
					// manual viewport offset, with the pointer at that row.
					m.form.focusIndex = fieldChoices
					m.form.choiceFieldIndex = tc.index
					_, _, viewport := m.form.renderForm()
					m.form.formScroll = viewport.mainOffset
					m.form.formScrollManual = true
					m.form.focusIndex = fieldSummary
				}
				next, cmd := m.handleMouse(leftClick(x, y))
				m = next.(AppModel)
				if cmd != nil || m.form.focusIndex != fieldChoices || m.form.choiceFieldIndex != tc.index {
					t.Fatalf("%dx%d clicked %s at (%d,%d), got field=%d choice=%d command=%t",
						size[0], size[1], tc.name, x, y, m.form.focusIndex, m.form.choiceFieldIndex, cmd != nil)
				}
			}
		})
	}
}

func TestFormPointerCannotSelectSectionHeading(t *testing.T) {
	m := schemaBackedForm(t, 120, 36)
	m.form.focusIndex = fieldSummary
	x, y, ok := func() (int, int, bool) {
		for y, line := range strings.Split(stripAnsi(m.View()), "\n") {
			if at := strings.Index(line, "Project fields"); at >= 0 {
				return ansi.StringWidth(line[:at]) + 2, y, true
			}
		}
		return 0, 0, false
	}()
	if !ok {
		t.Fatal("wide form has no schema section heading")
	}
	next, cmd := m.handleMouse(leftClick(x, y))
	after := next.(AppModel)
	if cmd != nil || after.form.focusIndex != fieldSummary {
		t.Fatalf("section heading click changed focus to %d", after.form.focusIndex)
	}
}

func TestFormWheelScrollsOwningViewportNotFocusedField(t *testing.T) {
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		m := schemaBackedForm(t, size[0], size[1])
		m.form.descTextArea.SetValue(strings.Repeat("A meaningful multi-line description\n", 40))
		m.form.focusIndex = fieldSummary
		m.form.focusCurrent()
		_, _, before := m.form.renderForm()
		x := 5
		if size[0] >= 120 {
			x = 95
		}
		next, _ := m.handleMouse(tea.MouseMsg{X: x, Y: 10, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
		after := next.(AppModel)
		_, _, updated := after.form.renderForm()
		if after.form.focusIndex != fieldSummary {
			t.Fatalf("%dx%d scroll unexpectedly changed focused form field", size[0], size[1])
		}
		if size[0] >= 120 {
			if updated.sideMax > 0 && updated.sideOffset <= before.sideOffset {
				t.Fatal("wheel did not scroll the wide schema rail")
			}
		} else if updated.mainMax > 0 && updated.mainOffset <= before.mainOffset {
			t.Fatalf("%dx%d wheel did not scroll the form viewport", size[0], size[1])
		}
	}
}

func TestCalendarPointerSelectsRealDaysAndHonorsOverlay(t *testing.T) {
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 36}} {
		m := schemaBackedForm(t, size[0], size[1])
		m.form.focusIndex = fieldChoices
		m.form.choiceFieldIndex = 3
		m.form.dateCursor = time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
		m.form.dateOpen = true
		before := m.form.dateCursor
		next, cmd := m.handleMouse(leftClick(3, 3))
		m = next.(AppModel)
		if cmd != nil || !m.form.dateOpen || !m.form.dateCursor.Equal(before) {
			t.Fatal("outside-calendar click escaped to the underlying editor")
		}
		// Render the actual popup and click a visible grid cell corresponding
		// to a valid day. The first click moves the cursor; the second applies.
		popup := m.form.renderDatePicker(m.form.applicableChoiceFields()[3])
		grid := m.form.dateGrid()
		w, h := lipgloss.Width(popup), lipgloss.Height(popup)
		left, top := (m.width-w)/2, (m.height-h)/2
		selected := grid.first.AddDate(0, 0, grid.firstWeek*7-grid.weekday+2)
		if selected.Month() != grid.first.Month() {
			selected = grid.first.AddDate(0, 0, grid.firstWeek*7-grid.weekday+5)
		}
		col := (int(selected.Weekday()) + 6) % 7
		dayWeek := (grid.weekday + selected.Day() - 1) / 7
		x, y := left+4+col*3+1, top+2+grid.headerRows+dayWeek-grid.firstWeek
		next, _ = m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if !m.form.dateOpen || !sameCalendarDate(m.form.dateCursor, selected) {
			t.Fatalf("%dx%d first click failed to select %s: cursor=%s", size[0], size[1], selected.Format("2006-01-02"), m.form.dateCursor.Format("2006-01-02"))
		}
		next, _ = m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if m.form.dateOpen || m.form.dateSelected["Deadline"] == nil ||
			!sameCalendarDate(calendarDateUTC(*m.form.dateSelected["Deadline"]), selected) {
			t.Fatalf("%dx%d second click did not apply selected day", size[0], size[1])
		}
	}
}

func sameCalendarDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}
func TestSchemaPointerSecondClickOpensActualPicker(t *testing.T) {
	for _, tc := range []struct {
		index int
		name  string
		date  bool
	}{
		{0, "State", false},
		{1, "Assignee", false},
		{2, "Sprint", false},
		{3, "Deadline", true},
		{4, "Estimate", false},
	} {
		m := schemaBackedForm(t, 120, 36)
		m.form.focusIndex, m.form.choiceFieldIndex = fieldSummary, 0
		x, y, visible := locateVisibleFormField(m.View(), tc.name)
		if !visible {
			t.Fatalf("%s missing from populated form", tc.name)
		}
		next, cmd := m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if cmd != nil || m.form.focusIndex != fieldChoices || m.form.choiceFieldIndex != tc.index ||
			m.form.choiceOpen || m.form.dateOpen {
			t.Fatalf("%s first click changed or activated the wrong editor", tc.name)
		}
		next, cmd = m.handleMouse(leftClick(x, y))
		m = next.(AppModel)
		if cmd != nil || m.form.dateOpen != tc.date ||
			(!tc.date && !m.form.choiceOpen) {
			t.Fatalf("%s second click did not open its expected picker: choice=%t date=%t",
				tc.name, m.form.choiceOpen, m.form.dateOpen)
		}

	}
}

func TestScrollableWideSchemaRailRetainsFieldHitboxes(t *testing.T) {
	m := schemaBackedForm(t, 120, 36)
	fields := make([]ytcli.ChoiceField, 25)
	for i := range fields {
		fields[i] = ytcli.ChoiceField{
			Name:      fmt.Sprintf("Custom field %02d", i+1),
			ValueType: "enum[1]",
			Options:   []string{"One", "Two"},
		}
	}
	m.form.projectChoices["DEMO"] = fields
	m.form.prepareChoiceFields(nil)
	m.form.focusIndex = fieldChoices
	m.form.choiceFieldIndex = 24
	_, _, before := m.form.renderForm()
	if before.sideOffset == 0 || before.sideMax == 0 {
		t.Fatal("fixture did not produce a scrolled schema rail")
	}
	x, y, found := locateVisibleFormField(m.View(), "Custom field 25")
	if !found {
		t.Fatal("last field not visible after focused schema scrolling")
	}
	m.form.focusIndex = fieldSummary
	m.form.sideScroll, m.form.sideScrollManual = before.sideOffset, true
	next, _ := m.handleMouse(leftClick(x, y))
	m = next.(AppModel)
	if m.form.focusIndex != fieldChoices || m.form.choiceFieldIndex != 24 {
		t.Fatalf("scroll offset sent the pointer to field %d, choice %d", m.form.focusIndex, m.form.choiceFieldIndex)
	}
	next, _ = m.handleMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	after := next.(AppModel)
	if after.form.focusIndex != fieldChoices {
		t.Fatal("schema rail wheel changed focus")
	}
	_, _, scroll := after.form.renderForm()
	if scroll.sideOffset >= before.sideOffset {
		t.Fatalf("schema rail did not scroll up: %d -> %d", before.sideOffset, scroll.sideOffset)
	}
}

func TestCalendarPointerControlsFollowRemappedLabels(t *testing.T) {
	m := schemaBackedForm(t, 80, 24)
	m.cfg.Keybindings = map[string][]string{
		"calendar.previousMonth": {"ctrl+e"},
		"calendar.nextMonth":     {"ctrl+t"},
		"calendar.select":        {"alt+s"},
		"calendar.cancel":        {"alt+x"},
	}
	m.form.cfg = m.cfg
	m.form.focusIndex, m.form.choiceFieldIndex = fieldChoices, 3
	m.form.dateCursor = time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	m.form.dateOpen = true

	clickLabel := func(label string) {
		t.Helper()
		for y, line := range strings.Split(stripAnsi(m.View()), "\n") {
			if at := strings.Index(line, label); at >= 0 {
				next, _ := m.handleMouse(leftClick(ansi.StringWidth(line[:at])+1, y))
				m = next.(AppModel)
				return
			}
		}
		t.Fatalf("calendar action %q not rendered:\n%s", label, stripAnsi(m.View()))
	}
	clickLabel("Ctrl+T")
	if m.form.dateCursor.Month() != time.January || m.form.dateCursor.Year() != 2027 {
		t.Fatalf("clicking the remapped next-month control failed: %s", m.form.dateCursor)
	}
	clickLabel("Ctrl+E")
	if m.form.dateCursor.Month() != time.December || m.form.dateCursor.Year() != 2026 {
		t.Fatalf("clicking the remapped previous-month control failed: %s", m.form.dateCursor)
	}
	clickLabel("Alt+S Set")
	if m.form.dateOpen || m.form.dateSelected["Deadline"] == nil {
		t.Fatal("clicking the remapped Set control failed to apply the date")
	}
	m.form.dateOpen = true
	clickLabel("Alt+X Back")
	if m.form.dateOpen {
		t.Fatal("clicking the remapped Back control failed to close the calendar")
	}
}
