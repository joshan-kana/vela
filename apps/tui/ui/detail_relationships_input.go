package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

// Hierarchy records may be navigable without having a removable link ID.
func (m detailModel) selectedLinkCanDelete() bool {
	if m.issue == nil || m.linksCursor < 0 || m.linksCursor >= len(m.linkedIssues) {
		return false
	}
	link := m.linkedIssues[m.linksCursor]
	return m.issue.IDReadable != "" && link.linkID != "" && link.targetIssueID != ""
}

func (m detailModel) updateRelationshipDeleteMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "y", "Y":
		if m.selectedLinkCanDelete() {
			m.loading = true
			m.loadingText = "Deleting link..."
			link := m.linkedIssues[m.linksCursor]
			return m, func() tea.Msg {
				err := client.DeleteIssueLink(m.issue.IDReadable, link.linkID, link.targetIssueID)
				return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: err}
			}
		}
		m.mode = modeNormal
	case "n", "N", "esc":
		m.mode = modeNormal
	}
	return m, nil
}

func (m detailModel) updateLinkConfirmationMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "esc", "n", "N":
		m.linkSearch.Focus()
		m.mode = modeLinkIssueSearch
	case "enter", "y", "Y":
		if len(m.linkTypes) == 0 || len(m.linkTargets) == 0 {
			return m, nil
		}
		source := m.issue.IDReadable
		typeID := m.selectedLinkType.ID
		target := m.linkTargets[m.linkTargetCursor].ID
		m.loading = true
		m.loadingText = "Linking issues..."
		return m, func() tea.Msg {
			return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: client.AddIssueLink(source, typeID, target)}
		}
	}
	return m, nil
}
