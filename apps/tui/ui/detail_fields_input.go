package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func (m detailModel) updateEstimationMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	m.estimationError = ""
	switch msg.String() {
	case "enter":
		val := m.estimationInput.Value()
		minutes, err := parseDurationToMinutes(val)
		if err != nil {
			m.estimationError = fmt.Sprintf("invalid estimation: %v", err)
			return m, nil
		}
		m.loading = true
		m.loadingText = "Updating estimation..."
		issueKey := m.issue.IDReadable
		return m, func() tea.Msg {
			err := client.UpdateIssueEstimation(issueKey, minutes)
			return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: err}
		}
	case "esc":
		m.mode = modeNormal
		m.estimationInput.Blur()
		return m, nil
	default:
		m.estimationInput, cmd = m.estimationInput.Update(msg)
		return m, cmd
	}
}

func (m detailModel) updateStateChoiceMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	if len(m.stateOptions) == 0 {
		m.mode = modeNormal
		m.statusMessage = "State choices are unavailable for this project"
		return m, nil
	}
	switch msg.String() {
	case "left", "h", "up", "k":
		m.stateCursor--
		if m.stateCursor < 0 {
			m.stateCursor = len(m.stateOptions) - 1
		}
	case "right", "l", "down", "j":
		m.stateCursor++
		if m.stateCursor >= len(m.stateOptions) {
			m.stateCursor = 0
		}
	case "enter":
		m.loading = true
		selectedState := m.stateOptions[m.stateCursor]
		return m, func() tea.Msg {
			err := client.UpdateIssueState(m.issue.IDReadable, selectedState)
			return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: err}
		}
	case "esc":
		m.mode = modeNormal
	}
	return m, nil
}
