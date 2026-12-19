package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type quickRecoveryState struct {
	issue    string
	attempt  quickActionAttempt
	decision string
	busy     bool
	inspect  bool
	scroll   int
}

type quickRecoveryFinishedMsg struct {
	issue    string
	decision string
	err      error
}

func (m issuesModel) selectedIssueID() string {
	index := m.table.Cursor()
	if index < 0 || index >= len(m.visibleIssueIDs) {
		return ""
	}
	return m.visibleIssueIDs[index]
}

func (m AppModel) quickRecoveryIssue() string {
	switch m.state {
	case stateIssues:
		return m.issues.selectedIssueID()
	case stateDashboard:
		if m.dashboard.active == panelIssues && m.dashboard.issueCursor >= 0 && m.dashboard.issueCursor < len(m.dashboard.issues) {
			return m.dashboard.issues[m.dashboard.issueCursor].IDReadable
		}
	case stateDetail:
		if m.detail.issue != nil {
			return m.detail.issue.IDReadable
		}
	}
	return ""
}

func (m *AppModel) openQuickRecovery() {
	if m.quickRecovery != nil || m.client == nil {
		return
	}
	issue := m.quickRecoveryIssue()
	if issue == "" {
		return
	}
	attempt, exists, err := readQuickAction(m.client, issue)
	switch {
	case err != nil:
		m.status = "Cannot inspect action checkpoint: " + err.Error()
		m.isStatusErr = true
	case !exists:
		m.status = "No unfinished quick action for " + issue
		m.isStatusErr = false
	default:
		m.quickRecovery = &quickRecoveryState{issue: issue, attempt: attempt}
	}
}

func (m *AppModel) handleQuickRecoveryKey(key tea.KeyMsg) tea.Cmd {
	rec := m.quickRecovery
	if rec == nil || rec.busy {
		return nil
	}
	if rec.inspect {
		switch {
		case matchesConfiguredAction(m.cfg, "quick-recovery.cancel", key.String()),
			matchesConfiguredAction(m.cfg, "quick-recovery.inspect", key.String()):
			rec.inspect = false
		case matchesConfiguredAction(m.cfg, "quick-recovery.previous", key.String()):
			m.scrollQuickRecovery(-1)
		case matchesConfiguredAction(m.cfg, "quick-recovery.next", key.String()):
			m.scrollQuickRecovery(1)
		case key.String() == "pgup":
			m.scrollQuickRecovery(-max(1, m.quickRecoveryPageSize()-1))
		case key.String() == "pgdown":
			m.scrollQuickRecovery(max(1, m.quickRecoveryPageSize()-1))
		case key.String() == "home":
			rec.scroll = 0
		case key.String() == "end":
			rec.scroll = len(m.quickRecoveryDetails())
		}
		return nil
	}
	for _, id := range []string{
		"quick-recovery.cancel", "quick-recovery.confirm",
		"quick-recovery.applied", "quick-recovery.retry", "quick-recovery.discard",
		"quick-recovery.inspect",
	} {
		if matchesConfiguredAction(m.cfg, id, key.String()) {
			return m.performQuickRecoveryAction(id)
		}
	}
	return nil
}

func (m *AppModel) performQuickRecoveryAction(id string) tea.Cmd {
	rec := m.quickRecovery
	if rec == nil || rec.busy {
		return nil
	}
	if id == "quick-recovery.inspect" && rec.attempt.Next < len(rec.attempt.Commands) {
		rec.inspect = !rec.inspect
		rec.scroll = 0
		return nil
	}
	if rec.decision != "" {
		switch id {
		case "quick-recovery.cancel":
			rec.decision = ""
		case "quick-recovery.confirm":
			decision := rec.decision
			rec.busy = true
			client := m.client.Snapshot()
			issue := rec.issue
			expected := rec.attempt
			return func() tea.Msg {
				return quickRecoveryFinishedMsg{issue: issue, decision: decision,
					err: resolveQuickAction(client, issue, decision, expected)}
			}
		}
		return nil
	}
	switch id {
	case "quick-recovery.cancel":
		m.quickRecovery = nil
	case "quick-recovery.discard":
		rec.decision = "discard"
	case "quick-recovery.applied":
		if rec.attempt.Next < len(rec.attempt.Commands) {
			rec.decision = "applied"
		}
	case "quick-recovery.retry":
		if rec.attempt.Next < len(rec.attempt.Commands) {
			rec.decision = "retry"
		}
	}
	return nil
}

func (m AppModel) renderQuickRecovery() string {
	rec := m.quickRecovery
	if rec == nil {
		return ""
	}
	width := min(59, max(16, m.width-8))
	if rec.inspect {
		return m.renderQuickRecoveryDetails(width)
	}
	info := fmt.Sprintf("%s · %s", rec.issue, rec.attempt.Name)
	progress := fmt.Sprintf("%d/%d steps confirmed", rec.attempt.Next, len(rec.attempt.Commands))
	lines := []string{"Unfinished quick action", truncateString(terminalLine(info), width), progress}
	switch {
	case rec.busy:
		lines = append(lines, "Saving recovery decision...", "", "Do not repeat this action.")
	case rec.decision != "":
		explanation := map[string]string{
			"applied": "Skip the verified completed step.",
			"retry":   "Send this step again after verification.",
			"discard": "Discard all remaining steps locally.",
		}[rec.decision]
		lines = append(lines, truncateString(explanation, width), "",
			configuredActionHint(m.cfg, "quick-recovery.confirm")+" Confirm",
			configuredActionHint(m.cfg, "quick-recovery.cancel")+" Back")
	default:
		if rec.attempt.Next >= len(rec.attempt.Commands) {
			lines = append(lines, "All steps completed; cleanup pending.",
				configuredActionHint(m.cfg, "quick-recovery.discard")+" Clear checkpoint")
		} else {
			step := rec.attempt.Commands[rec.attempt.Next]
			label := step.Type
			if step.Field != "" {
				label += " " + step.Field
			}
			lines = append(lines, truncateString(fmt.Sprintf("Step %d: %s", rec.attempt.Next+1, terminalLine(label)), width))
			value := step.Value
			if len(step.Values) > 0 {
				value = strings.Join(step.Values, ", ")
			}
			if value != "" {
				lines = append(lines, truncateString("Value: "+terminalLine(value), width))
			}
			lines = append(lines, configuredActionHint(m.cfg, "quick-recovery.inspect")+" Inspect complete command")
			if rec.attempt.Unknown {
				lines = append(lines, "Outcome unknown. Inspect YouTrack first.")
			} else {
				lines = append(lines, "Step was rejected or not started.")
			}
			lines = append(lines,
				configuredActionHint(m.cfg, "quick-recovery.applied")+" Verified applied: skip",
				configuredActionHint(m.cfg, "quick-recovery.retry")+" Verified absent: retry",
				configuredActionHint(m.cfg, "quick-recovery.discard")+" Stop remaining steps")
		}
		lines = append(lines, configuredActionHint(m.cfg, "quick-recovery.cancel")+" Keep for later")
	}
	for i := range lines {
		lines[i] = truncateString(lines[i], width-2)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).Padding(0, 1).
		Width(width).Render(strings.Join(lines, "\n"))
}

// The inspection surface is navigable independently of the recovery
// decision. Raw multiline command input is sanitized and cell-wrapped, never
// shortened before the user can inspect its complete contents.
func (m AppModel) quickRecoveryDetails() []string {
	rec := m.quickRecovery
	if rec == nil || rec.attempt.Next >= len(rec.attempt.Commands) {
		return nil
	}
	step := rec.attempt.Commands[rec.attempt.Next]
	lines := []string{"Command: " + step.Type}
	if step.Field != "" {
		lines = append(lines, "Field: "+step.Field)
	}
	if step.Value != "" {
		lines = append(lines, "Value:", step.Value)
	}
	if len(step.Values) > 0 {
		lines = append(lines, "Values:")
		for i, value := range step.Values {
			lines = append(lines, fmt.Sprintf("  %d: %s", i+1, value))
		}
	}
	if step.Value == "" && len(step.Values) == 0 {
		lines = append(lines, "(no value)")
	}
	width := max(8, min(59, m.width-8)-2)
	var wrapped []string
	for _, line := range lines {
		wrapped = append(wrapped, strings.Split(ansi.Hardwrap(terminalText(line), width, true), "\n")...)
	}
	return wrapped
}

func (m AppModel) quickRecoveryPageSize() int {
	return max(2, m.height-8)
}

func (m *AppModel) scrollQuickRecovery(amount int) {
	if m.quickRecovery == nil || !m.quickRecovery.inspect {
		return
	}
	maxScroll := max(0, len(m.quickRecoveryDetails())-m.quickRecoveryPageSize())
	m.quickRecovery.scroll = max(0, min(maxScroll, m.quickRecovery.scroll+amount))
}

func (m AppModel) renderQuickRecoveryDetails(width int) string {
	rec := m.quickRecovery
	all := m.quickRecoveryDetails()
	pageSize := m.quickRecoveryPageSize()
	offset := min(max(0, rec.scroll), max(0, len(all)-pageSize))
	end := min(len(all), offset+pageSize)
	lines := []string{
		"Inspect pending command",
		fmt.Sprintf("%s · Step %d/%d", rec.issue, rec.attempt.Next+1, len(rec.attempt.Commands)),
	}
	lines = append(lines, all[offset:end]...)
	lines = append(lines,
		fmt.Sprintf("%d–%d of %d lines · ↑↓ Scroll", min(offset+1, len(all)), end, len(all)),
		configuredActionHint(m.cfg, "quick-recovery.cancel")+" Back to recovery")
	for i := range lines {
		lines[i] = truncateString(lines[i], width-2)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).Padding(0, 1).
		Width(width).Render(strings.Join(lines, "\n"))
}

func (m *AppModel) clickQuickRecovery(event tea.MouseMsg) tea.Cmd {
	rec := m.quickRecovery
	if rec == nil || rec.busy {
		return nil
	}
	if rec.inspect && (event.Button == tea.MouseButtonWheelUp || event.Button == tea.MouseButtonWheelDown) {
		if event.Button == tea.MouseButtonWheelUp {
			m.scrollQuickRecovery(-3)
		} else {
			m.scrollQuickRecovery(3)
		}
		return nil
	}
	if event.Button != tea.MouseButtonLeft || event.Action != tea.MouseActionPress {
		return nil
	}
	popup := m.renderQuickRecovery()
	left := max(0, (m.width-lipgloss.Width(popup))/2)
	top := max(0, (m.height-lipgloss.Height(popup))/2)
	x, y := event.X-left, event.Y-top
	if x < 0 || x >= lipgloss.Width(popup) || y <= 0 || y >= lipgloss.Height(popup)-1 {
		return nil
	}
	rows := strings.Split(stripAnsi(popup), "\n")
	if y >= len(rows) {
		return nil
	}
	// Only footer controls own pointer actions. User-controlled values must
	// never be interpreted as recovery buttons because they contain a label.
	if rec.inspect {
		switch y {
		case len(rows) - 2:
			rec.inspect = false
		case len(rows) - 3:
			m.scrollQuickRecovery(1)
		}
		return nil
	}
	content := strings.TrimSpace(strings.Trim(rows[y], "│ "))
	width := min(59, max(16, m.width-8)) - 2
	labels := []struct{ id, text string }{
		{"quick-recovery.inspect", "Inspect complete command"},
		{"quick-recovery.applied", "Verified applied: skip"},
		{"quick-recovery.retry", "Verified absent: retry"},
		{"quick-recovery.discard", "Stop remaining steps"},
		{"quick-recovery.discard", "Clear checkpoint"},
		{"quick-recovery.confirm", "Confirm"},
		{"quick-recovery.cancel", "Back"},
		{"quick-recovery.cancel", "Keep for later"},
	}
	for _, label := range labels {
		rendered := truncateString(configuredActionHint(m.cfg, label.id)+" "+label.text, width)
		if content == rendered {
			return m.performQuickRecoveryAction(label.id)
		}
	}
	return nil
}
