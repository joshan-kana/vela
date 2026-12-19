package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"
	"time"
)

type issueLinkQueryMsg struct {
	request detailAuxRequest
	query   string
}
type linkResultMsg struct {
	request detailAuxRequest
	query   string
	targets []ytcli.Issue
	err     error
}

func (m *detailModel) openLinkTypePicker() {
	m.nextAuxRequest()
	m.linkTypeCursor = 0
	m.linkTypeFilter = textinput.New()
	m.linkTypeFilter.Prompt = "/ "
	m.linkTypeFilter.Placeholder = "Find a relationship..."
	m.linkTypeFilter.Focus()
}

func (m detailModel) filteredLinkTypes() []ytcli.IssueLinkType {
	return fuzzyFilter(m.linkTypes, m.linkTypeFilter.Value(), func(link ytcli.IssueLinkType) string {
		return link.SourceToTarget + " " + link.Name
	})
}

func (m detailModel) linkSearchDebounce(query string) tea.Cmd {
	server := ""
	if m.client != nil {
		server = m.client.GetConfiguredBaseURL()
	}
	request := detailAuxRequest{issueKey: m.issueKey, version: m.requestVersion,
		server: server, sequence: m.auxRequestVersion}
	return tea.Tick(220*time.Millisecond, func(time.Time) tea.Msg {
		return issueLinkQueryMsg{request: request, query: query}
	})
}

func (m *detailModel) updateLinkTypePicker(key tea.KeyMsg) tea.Cmd {
	choices := m.filteredLinkTypes()
	switch {
	case m.modalMatches("link-type.cancel", key.String()):
		m.linkTypeFilter.Blur()
		m.mode = modeNormal
		return nil
	case m.modalMatches("link-type.previous", key.String()):
		m.linkTypeCursor = max(0, m.linkTypeCursor-1)
		return nil
	case m.modalMatches("link-type.next", key.String()):
		m.linkTypeCursor = min(max(0, len(choices)-1), m.linkTypeCursor+1)
		return nil
	case m.modalMatches("link-type.select", key.String()):
		if len(choices) == 0 {
			return nil
		}
		m.selectedLinkType = choices[m.linkTypeCursor]
		m.linkTypeFilter.Blur()
		m.mode = modeLinkIssueSearch
		m.linkSearch.SetValue("")
		m.linkSearch.Focus()
		m.linkTargets = nil
		m.linkSearchError = ""
		m.linkSearching = false
		m.linkResultQuery = ""
		return nil
	}
	previous := m.linkTypeFilter.Value()
	next, cmd := m.linkTypeFilter.Update(key)
	m.linkTypeFilter = next
	if previous != next.Value() {
		m.linkTypeCursor = 0
	}
	return cmd
}

func (m *detailModel) updateLinkTargetSearch(key tea.KeyMsg) tea.Cmd {
	switch {
	case m.modalMatches("link-target.cancel", key.String()):
		m.linkSearch.Blur()
		m.openLinkTypePicker()
		m.mode = modeLinkTypeSelect
		return nil
	case m.modalMatches("link-target.previous", key.String()):
		m.linkTargetCursor = max(0, m.linkTargetCursor-1)
		return nil
	case m.modalMatches("link-target.next", key.String()):
		m.linkTargetCursor = min(max(0, len(m.linkTargets)-1), m.linkTargetCursor+1)
		return nil
	case m.modalMatches("link-target.select", key.String()):
		if len(m.linkTargets) > 0 && m.linkResultQuery == strings.TrimSpace(m.linkSearch.Value()) {
			m.linkSearch.Blur()
			m.mode = modeLinkConfirm
			return nil
		}
		query := strings.TrimSpace(m.linkSearch.Value())
		if query == "" {
			m.linkSearchError = "Enter an issue ID or search phrase"
			return nil
		}
		m.linkSearching = true
		m.linkSearchError = ""
		return m.searchLinkTargetsCmd(query)
	}
	previous := m.linkSearch.Value()
	next, cmd := m.linkSearch.Update(key)
	m.linkSearch = next
	if previous != next.Value() {
		m.nextAuxRequest()
		m.linkTargets = nil
		m.linkResultQuery = ""
		m.linkTargetCursor = 0
		m.linkSearchError = ""
		query := strings.TrimSpace(next.Value())
		m.linkSearching = query != ""
		if query != "" {
			return tea.Batch(cmd, m.linkSearchDebounce(query))
		}
	}
	return cmd
}

func (m detailModel) searchLinkTargetsCmd(query string) tea.Cmd {
	client := m.client.Snapshot()
	server := ""
	if client != nil {
		server = client.GetConfiguredBaseURL()
	}
	request := detailAuxRequest{
		issueKey: m.issueKey, version: m.requestVersion,
		server: server, sequence: m.auxRequestVersion,
	}
	return func() tea.Msg {
		targets, err := client.SearchIssues(query)
		return linkResultMsg{request: request, query: query, targets: targets, err: err}
	}
}

func rankLinkTargets(issues []ytcli.Issue, query string) {
	needle := strings.ToLower(strings.TrimSpace(query))
	rank := func(issue ytcli.Issue) int {
		id := strings.ToLower(issue.IDReadable)
		summary := strings.ToLower(issue.Summary)
		if id == needle {
			return 0
		}
		if strings.HasPrefix(id, needle) {
			return 1
		}
		if strings.Contains(id, needle) {
			return 2
		}
		if strings.HasPrefix(summary, needle) {
			return 3
		}
		if strings.Contains(summary, needle) {
			return 4
		}
		return 5
	}
	sort.SliceStable(issues, func(i, j int) bool {
		left, right := rank(issues[i]), rank(issues[j])
		if left != right {
			return left < right
		}
		return strings.ToLower(issues[i].IDReadable) < strings.ToLower(issues[j].IDReadable)
	})
}
