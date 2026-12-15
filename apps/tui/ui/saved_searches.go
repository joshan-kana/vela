package ui

import (
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type savedSearchesMsg struct {
	searches []ytcli.SavedSearch
	err      error
}

// Sorting is a presentation concern: My Work uses the saved-search order
// returned by YouTrack before the workspace lists are alphabetized.
func alphabeticalSavedSearches(searches []ytcli.SavedSearch) []ytcli.SavedSearch {
	sorted := append([]ytcli.SavedSearch(nil), searches...)
	sort.SliceStable(sorted, func(i, j int) bool { return strings.ToLower(sorted[i].Name) < strings.ToLower(sorted[j].Name) })
	return sorted
}

func (m AppModel) loadSavedSearchesCmd() tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		searches, err := client.ListSavedSearches()
		return savedSearchesMsg{searches: searches, err: err}
	}
}

func (m *AppModel) openSavedSearches() tea.Cmd {
	m.savedShow = true
	m.savedCursor = 0
	m.savedFilter = textinput.New()
	m.savedFilter.Prompt = " / "
	m.savedFilter.Placeholder = "Filter saved searches..."
	m.savedFilter.Focus()
	if m.savedLoaded {
		return nil
	}
	m.savedLoading = true
	return m.loadSavedSearchesCmd()
}

func (m AppModel) filteredSavedSearches() []ytcli.SavedSearch {
	return fuzzyFilter(m.savedSearches, m.savedFilter.Value(), func(q ytcli.SavedSearch) string {
		return q.Name + " " + q.Query
	})
}

func (m *AppModel) updateSavedSearches(msg tea.KeyMsg) tea.Cmd {
	matched := m.filteredSavedSearches()
	switch {
	case m.actionKeyMatches("saved.cancel", msg.String()):
		m.savedShow = false
		m.savedFilter.Blur()
	case m.actionKeyMatches("saved.previous", msg.String()):
		if m.savedCursor > 0 {
			m.savedCursor--
		}
	case m.actionKeyMatches("saved.next", msg.String()):
		if m.savedCursor < len(matched)-1 {
			m.savedCursor++
		}
	case m.actionKeyMatches("saved.refresh", msg.String()):
		m.savedLoading = true
		return m.loadSavedSearchesCmd()
	case m.actionKeyMatches("saved.favourite", msg.String()):
		if len(matched) > 0 && m.cfg != nil {
			view := "query:" + matched[m.savedCursor].Query
			url := m.client.AccountStorageKey()
			previous := m.cfg.GetFavoriteView(url)
			if previous == view {
				view = ""
			}
			m.cfg.SetFavoriteView(url, view)
			if err := config.SaveConfig(m.cfg); err != nil {
				m.cfg.SetFavoriteView(url, previous)
				m.savedErr = err
			}
		}
	case m.actionKeyMatches("saved.open", msg.String()):
		return m.openSelectedSavedSearch()
	default:
		before := m.savedFilter.Value()
		updated, _ := m.savedFilter.Update(msg)
		m.savedFilter = updated
		if before != m.savedFilter.Value() {
			m.savedCursor = 0
		}
	}
	return nil
}

func (m *AppModel) openSelectedSavedSearch() tea.Cmd {
	matches := m.filteredSavedSearches()
	if m.savedLoading || m.savedErr != nil || m.savedCursor < 0 || m.savedCursor >= len(matches) {
		return nil
	}
	query := matches[m.savedCursor].Query
	m.savedShow = false
	m.savedFilter.Blur()
	m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
	return m.switchState(stateIssues, "query:"+query, false)
}

func (m AppModel) renderSavedSearches() string {
	width := max(18, min(78, m.width-10))
	visible := max(2, min(14, m.height-12))
	m.savedFilter.Width = width - 4
	lines := []string{
		lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render("Saved searches"),
		"",
		m.savedFilter.View(),
		"",
	}
	switch {
	case m.savedLoading:
		lines = append(lines, StyleSubtext.Render("Loading searches..."))
	case m.savedErr != nil:
		lines = append(lines, StyleErrorMessage.Render(truncateString(terminalLine(m.savedErr.Error()), width-2)))
	default:
		list := m.filteredSavedSearches()
		if len(list) == 0 {
			lines = append(lines, StyleSubtext.Render("No saved searches found."))
		}
		first := max(0, m.savedCursor-visible+1)
		for i := first; i < len(list) && i < first+visible; i++ {
			q := list[i]
			marker := "  "
			if m.cfg != nil && m.cfg.GetFavoriteView(m.client.AccountStorageKey()) == "query:"+q.Query {
				marker = "★ "
			}
			title := truncateString(marker+terminalLine(q.Name), width-5)
			if i == m.savedCursor {
				lines = append(lines, StyleSelected.Width(width-1).Render("▸ "+title))
			} else {
				lines = append(lines, "  "+title)
			}
		}
	}
	help := m.actionHint("saved.open") + " Open · " + m.actionHint("saved.cancel") + " Close"
	options := []string{
		m.actionHint("saved.previous") + "/" + m.actionHint("saved.next") + " Move",
		m.actionHint("saved.favourite") + " Favourite",
		m.actionHint("saved.refresh") + " Reload",
	}
	for _, option := range options {
		candidate := option + " · " + help
		if ansi.StringWidth(candidate) <= width-5 {
			help = candidate
		}
	}
	lines = append(lines, "", StyleHelp.Render(help))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Render(strings.Join(lines, "\n"))
}
