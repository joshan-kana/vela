package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (m *detailWorkEntryState) updateTrackTimeFocus() {
	m.trackTimeDateInput.Blur()
	m.trackTimeDurationInput.Blur()
	m.trackTimeCommentInput.Blur()

	switch m.trackTimeActiveField {
	case 0:
		m.trackTimeDateInput.Focus()
	case 1:
		m.trackTimeDurationInput.Focus()
	case 3:
		m.trackTimeCommentInput.Focus()
	}
}

func parseDurationToMinutes(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("duration cannot be empty")
	}

	re := regexp.MustCompile(`(\d+)\s*([wdhmWDHM])`)
	matches := re.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		return 0, fmt.Errorf("invalid format, use e.g. 1w 1d 1h 1m")
	}

	stripped := re.ReplaceAllString(s, "")
	if strings.TrimSpace(stripped) != "" {
		return 0, fmt.Errorf("unrecognized characters in duration: %q", strings.TrimSpace(stripped))
	}

	totalMinutes := 0
	for _, match := range matches {
		valStr := match[1]
		unit := strings.ToLower(match[2])

		val, err := strconv.Atoi(valStr)
		if err != nil {
			return 0, fmt.Errorf("invalid number: %s", valStr)
		}

		factor := 1
		switch unit {
		case "w":
			factor = 5 * 8 * 60
		case "d":
			factor = 8 * 60
		case "h":
			factor = 60
		}
		if val > (math.MaxInt-totalMinutes)/factor {
			return 0, fmt.Errorf("duration is too large")
		}
		totalMinutes += val * factor
	}
	if totalMinutes == 0 {
		return 0, fmt.Errorf("duration must be greater than zero")
	}
	return totalMinutes, nil
}

func renderCalendar(t time.Time) string {
	year, month, selectedDay := t.Date()
	firstDay := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	startWeekday := int(firstDay.Weekday())
	totalDays := time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()

	var sb strings.Builder
	header := fmt.Sprintf("%s %d", month.String(), year)
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Bold(true).Width(20).Align(lipgloss.Center).Render(header) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Background(lipgloss.Color(ColorSurface)).Render("Su Mo Tu We Th Fr Sa") + "\n")

	spacerStyle := lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface))
	for i := 0; i < startWeekday; i++ {
		sb.WriteString(spacerStyle.Render("   "))
	}

	for day := 1; day <= totalDays; day++ {
		col := (startWeekday + day - 1) % 7

		dayStr := fmt.Sprintf("%2d", day)
		var dayStyle lipgloss.Style
		if day == selectedDay {
			dayStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorSurface)).
				Background(lipgloss.Color(ColorViolet)).
				Bold(true)
		} else {
			dayStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorText)).
				Background(lipgloss.Color(ColorSurface))
		}

		sb.WriteString(dayStyle.Render(dayStr))
		if col == 6 {
			sb.WriteString("\n")
		} else {
			sb.WriteString(spacerStyle.Render(" "))
		}
	}
	return sb.String()
}

func renderTrackTimeField(content string, focused bool, width int) string {
	s := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Background(lipgloss.Color(ColorSurface)).
		Width(width)

	if focused {
		s = s.BorderForeground(lipgloss.Color(ColorViolet))
	} else {
		s = s.BorderForeground(lipgloss.Color(ColorOverlay))
	}
	return s.Render(content)
}

func renderTrackTimeDropdownOptions(options []string, activeIndex int) string {
	var formatted []string
	for i, opt := range options {
		displayOpt := terminalLine(opt)
		if opt == "" {
			displayOpt = "(None)"
		}
		if i == activeIndex {
			formatted = append(formatted, lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorCyan)).
				Background(lipgloss.Color(ColorSurface)).
				Bold(true).
				Render("• "+displayOpt+" •"))
		} else {
			formatted = append(formatted, lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorSubtext)).
				Background(lipgloss.Color(ColorSurface)).
				Render(displayOpt))
		}
	}
	row := "  " + strings.Join(formatted, "   ")
	return lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(row)
}

func (m detailModel) updateWorkEntryMode(msg tea.KeyMsg, client *ytcli.Client) (detailModel, tea.Cmd) {

	if m.workRecoveryConfirm {
		if msg.String() == "y" || msg.String() == "Y" {
			if err := clearWorkIntent(m.client, m.issueKey, m.workIntentID); err != nil {
				m.trackTimeError = "Cannot clear work recovery marker: " + err.Error()
			} else {
				m.workIntentUnknown = false
				m.workIntentError = ""
				m.workIntentID = ""
				m.trackTimeError = ""
			}
			m.workRecoveryConfirm = false
		} else if msg.String() == "esc" || msg.String() == "n" || msg.String() == "N" {
			m.workRecoveryConfirm = false
		}
		return m, nil
	}
	if m.workIntentUnknown {
		if m.modalMatches("work-entry.acknowledge", msg.String()) {
			m.workRecoveryConfirm = true
			m.trackTimeError = "After checking the work log, press y to acknowledge, Esc to cancel."
			return m, nil
		}
		switch {
		case m.modalMatches("work-entry.cancel", msg.String()):
			m.mode = modeNormal
		case m.modalMatches("work-entry.submit", msg.String()):
			m.trackTimeError = "Work entry outcome unconfirmed. Check the work log, then " + m.modalHint("work-entry.acknowledge") + " to acknowledge."
		default:
			m.trackTimeError = m.workIntentError
		}
		return m, nil
	}
	if m.trackTypePickerOpen {
		return m, m.updateWorkTypePicker(msg)
	}
	// Reset error on keypresses so it disappears when they start typing
	m.trackTimeError = ""
	var cmd tea.Cmd
	switch {
	case m.modalMatches("work-entry.cancel", msg.String()):
		m.mode = modeNormal
		m.trackTimeDateInput.Blur()
		m.trackTimeDurationInput.Blur()
		m.trackTimeCommentInput.Blur()
		return m, nil

	case msg.String() == "tab":
		m.trackTimeActiveField = (m.trackTimeActiveField + 1) % 4
		m.updateTrackTimeFocus()
		return m, nil

	case msg.String() == "shift+tab":
		m.trackTimeActiveField = (m.trackTimeActiveField - 1 + 4) % 4
		m.updateTrackTimeFocus()
		return m, nil

	case m.modalMatches("work-entry.submit", msg.String()):
		if !m.trackTypesLoaded {
			m.trackTimeError = "Project work types are still loading; submit after they finish."
			return m, nil
		}
		if m.trackTypesError != "" {
			m.trackTimeError = "Cannot verify work types: " + m.trackTypesError
			return m, nil
		}
		// Submit
		dateVal := m.trackTimeDateInput.Value()
		t, err := time.ParseInLocation("2006-01-02", dateVal, time.Local)
		if err != nil {
			m.trackTimeError = fmt.Sprintf("invalid date: %v", err)
			return m, nil
		}

		durVal := m.trackTimeDurationInput.Value()
		minutes, err := parseDurationToMinutes(durVal)
		if err != nil {
			m.trackTimeError = fmt.Sprintf("invalid duration: %v", err)
			return m, nil
		}

		typeID := ""
		if m.trackTimeTypeIndex > 0 && m.trackTimeTypeIndex <= len(m.trackTimeTypes) {
			typeID = m.trackTimeTypes[m.trackTimeTypeIndex-1].ID
		}

		comment := m.trackTimeCommentInput.Value()
		dateMs := t.UnixNano() / int64(time.Millisecond)
		if err := persistWorkIntent(client, m.issueKey, workIntent{
			DateMs: dateMs, Minutes: minutes, TypeID: typeID, Comment: comment,
		}, &m.workIntentID); err != nil {
			m.trackTimeError = "Cannot save work entry recovery information: " + err.Error()
			return m, nil
		}
		m.workIntentUnknown = true // Fail closed until an acknowledged result arrives.
		m.loading = true
		m.loadingText = "Tracking time..."
		issueID, requestKey, version := m.issue.IDReadable, m.issueKey, m.requestVersion
		return m, func() tea.Msg {
			err := client.AddWorkItem(issueID, dateMs, minutes, typeID, comment)
			return detailActionFinishedMsg{
				requestKey: requestKey, requestVersion: version,
				requestServer: client.GetConfiguredBaseURL(), err: err, workEntry: true,
			}
		}

	case msg.String() == "enter" || msg.String() == " ":
		if m.trackTimeActiveField == 2 {
			m.openWorkTypePicker()
			return m, nil
		}
		if m.trackTimeActiveField != 3 {
			m.trackTimeActiveField = (m.trackTimeActiveField + 1) % 4
			m.updateTrackTimeFocus()
			return m, nil
		}
	}

	// Pass keys to active field
	switch m.trackTimeActiveField {
	case 0: // Date
		switch msg.String() {
		case "left", "h":
			m.trackTimeDate = m.trackTimeDate.AddDate(0, 0, -1)
			m.trackTimeDateInput.SetValue(m.trackTimeDate.Format("2006-01-02"))
			return m, nil
		case "right", "l":
			m.trackTimeDate = m.trackTimeDate.AddDate(0, 0, 1)
			m.trackTimeDateInput.SetValue(m.trackTimeDate.Format("2006-01-02"))
			return m, nil
		case "up", "k":
			m.trackTimeDate = m.trackTimeDate.AddDate(0, 0, -7)
			m.trackTimeDateInput.SetValue(m.trackTimeDate.Format("2006-01-02"))
			return m, nil
		case "down", "j":
			m.trackTimeDate = m.trackTimeDate.AddDate(0, 0, 7)
			m.trackTimeDateInput.SetValue(m.trackTimeDate.Format("2006-01-02"))
			return m, nil
		}
		m.trackTimeDateInput, cmd = m.trackTimeDateInput.Update(msg)
		if parsed, err := time.ParseInLocation("2006-01-02", m.trackTimeDateInput.Value(), time.Local); err == nil {
			m.trackTimeDate = parsed
		}
		return m, cmd

	case 1: // Time Spent
		m.trackTimeDurationInput, cmd = m.trackTimeDurationInput.Update(msg)
		return m, cmd

	case 2: // Work type is selected from project-enabled types.
		m.openWorkTypePicker()
		return m, nil

	case 3: // Comment textarea
		m.trackTimeCommentInput, cmd = m.trackTimeCommentInput.Update(msg)
		return m, cmd
	}
	return m, nil

}
