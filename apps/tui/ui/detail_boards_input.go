package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func (m *detailModel) openBoardsPicker() {
	if len(m.boardsOptions) == 0 {
		m.statusMessage = "No Boards options configured or available"
		return
	}
	m.mode = modeBoardsSelect
	m.boardsCursor = 0
	m.tempBoards = make(map[string]bool)
	if m.boardsUsesAgile {
		for _, value := range m.boardsValues {
			m.tempBoards[value] = true
		}
	} else if m.issue != nil {
		for _, value := range m.issue.ExtractStringFieldValues(m.boardsFieldName) {
			m.tempBoards[value] = true
		}
	}
}

func (m detailModel) updateBoardChoiceMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		return m, nil
	case "up", "k":
		m.boardsCursor--
		if m.boardsCursor < 0 {
			m.boardsCursor = len(m.boardsOptions) - 1
		}
		return m, nil
	case "down", "j":
		m.boardsCursor++
		if m.boardsCursor >= len(m.boardsOptions) {
			m.boardsCursor = 0
		}
		return m, nil
	case " ":
		if len(m.boardsOptions) > 0 && m.boardsCursor >= 0 && m.boardsCursor < len(m.boardsOptions) {
			opt := m.boardsOptions[m.boardsCursor]
			m.tempBoards[opt] = !m.tempBoards[opt]
		}
		return m, nil
	case "enter":
		var selected []string
		for _, opt := range m.boardsOptions {
			if m.tempBoards[opt] {
				selected = append(selected, opt)
			}
		}
		m.loading = true
		m.loadingText = "Updating boards..."
		issueKey := m.issue.IDReadable
		return m, func() tea.Msg {
			err := client.UpdateIssueBoards(issueKey, selected)
			return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: err}
		}
	}
	return m, nil
}
