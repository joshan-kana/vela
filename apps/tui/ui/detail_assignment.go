package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
)

// filterAssignUsers filters the assignee candidate list by query string (case-insensitive).
// Returns nil for special keywords (me, unassigned, etc.) so they are submitted as-is.
func (m detailModel) filterAssignUsers(query string) []ytcli.User {
	if len(m.assignUsers) == 0 {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "me" || q == "unassigned" || q == "unassign" || q == "none" || q == "-" {
		return nil
	}
	return filterUsersByQuery(m.assignUsers, q, 8)
}

func (m detailModel) updateAssignmentMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "up", "k":
		if len(m.assignFiltered) > 0 {
			m.assignCursor--
			if m.assignCursor < 0 {
				m.assignCursor = len(m.assignFiltered) - 1
			}
			return m, nil
		}
	case "down", "j":
		if len(m.assignFiltered) > 0 {
			m.assignCursor++
			if m.assignCursor >= len(m.assignFiltered) {
				m.assignCursor = 0
			}
			return m, nil
		}
	case "tab":
		if len(m.assignFiltered) > 0 && m.assignCursor >= 0 && m.assignCursor < len(m.assignFiltered) {
			selected := m.assignFiltered[m.assignCursor]
			name := selected.FullName
			if name == "" {
				name = selected.Login
			}
			m.textInput.SetValue(name)
			m.textInput.CursorEnd()
			m.assignFiltered = nil
			return m, nil
		}
	case "enter":
		// Choosing a matching assignee is the action, not a separate
		// text-entry step that requires another Enter.
		if len(m.assignFiltered) > 0 && m.assignCursor >= 0 && m.assignCursor < len(m.assignFiltered) {
			login := m.assignFiltered[m.assignCursor].Login
			if login != "" {
				m.loading = true
				issueID := m.issue.IDReadable
				client := m.client.Snapshot()
				return m, func() tea.Msg {
					return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: client.AssignIssue(issueID, login)}
				}
			}
		}

		// Otherwise submit what's in the text input.
		val := m.textInput.Value()
		if val != "" {
			m.loading = true
			client := m.client.Snapshot()
			return m, func() tea.Msg {
				err := client.AssignIssue(m.issue.IDReadable, val)
				return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: err}
			}
		}
		m.mode = modeNormal
	case "esc":
		m.mode = modeNormal
		m.assignFiltered = nil
		m.textInput.Blur()
	default:
		m.textInput, cmd = m.textInput.Update(msg)
		// Re-filter suggestions as the user types.
		m.assignFiltered = m.filterAssignUsers(m.textInput.Value())
		m.assignCursor = 0
		return m, cmd
	}
	m.textInput, cmd = m.textInput.Update(msg)
	return m, cmd
}
