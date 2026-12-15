package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type paletteKind int

const (
	paletteJump paletteKind = iota
	paletteCommands
)

type paletteItem struct {
	label    string
	detail   string
	kind     string
	state    State
	data     string
	actionID string
}

type paletteQueryMsg struct {
	query      string
	generation uint64
}
type paletteSearchMsg struct {
	query      string
	generation uint64
	issues     []ytcli.Issue
	err        error
}

func (m *AppModel) openPalette(kind paletteKind) tea.Cmd {
	m.paletteGeneration++
	m.paletteShow = true
	m.paletteKind = kind
	m.paletteCursor = 0
	m.paletteRemote = nil
	m.paletteErr = nil
	m.paletteQuery = ""
	m.paletteInput = textinput.New()
	m.paletteInput.Prompt = "/ "
	m.paletteInput.Placeholder = "Search issues, projects, views..."
	if kind == paletteCommands {
		m.paletteInput.Placeholder = "Search actions..."
	}
	m.paletteInput.Focus()
	if kind == paletteJump && !m.savedLoaded {
		m.savedLoading = true
		return m.loadSavedSearchesCmd()
	}
	return nil
}

func (m AppModel) paletteItems() []paletteItem {
	var items []paletteItem
	if m.state == stateGitHub && m.paletteKind == paletteCommands {
		for _, action := range actionBindings {
			if (action.scope == "github" || action.scope == m.github.actionScope()) && m.actionAvailable(action.id) {
				items = append(items, paletteItem{
					label: action.description, kind: "GitHub review", actionID: action.id,
				})
			}
		}
		return fuzzyFilter(items, m.paletteInput.Value(), func(item paletteItem) string { return item.label + " " + item.actionID })
	}
	if m.paletteKind == paletteCommands {
		items = append(items,
			paletteItem{label: "Jump to...", kind: "Navigation", actionID: "global.jump"},
			paletteItem{label: "Saved views", kind: "Navigation", actionID: "global.saved"},
			paletteItem{label: "My work", kind: "Navigation", state: stateIssues, data: "my-work"},
			paletteItem{label: "Home", kind: "Navigation", state: stateDashboard},
			paletteItem{label: "Projects", kind: "Navigation", state: stateProjects},
			paletteItem{label: "Agile boards", kind: "Navigation", state: stateBoards},
			paletteItem{label: "Knowledge base articles", kind: "Navigation", state: stateArticles},
			paletteItem{label: "Create issue", kind: "Action", state: stateForm},
			paletteItem{label: "Search issues", kind: "Action", actionID: "global.search"},
			paletteItem{label: "Refresh", kind: "Action", actionID: m.refreshActionID()},
			paletteItem{label: "Help", kind: "Action", actionID: "global.help"},
			paletteItem{label: "Review GitHub pull request", kind: "Navigation", actionID: "global.github"},
			paletteItem{label: "Switch YouTrack server", kind: "Account", actionID: "switch-server"},
		)
		if m.state == stateDashboard {
			items = append(items, paletteItem{label: "Open favourite view", kind: "Navigation", actionID: "dashboard.favourite"})
		}
		if (m.state == stateDetail && m.detail.issue != nil) ||
			(m.state == stateIssues && !m.issues.loading) ||
			m.state == stateProjects || m.state == stateBoards ||
			m.state == stateArticles || m.state == stateArticleDetail {

			for _, action := range actionBindings {
				if action.scope != string(m.state) || action.id == m.refreshActionID() {
					continue
				}
				if !m.actionAvailable(action.id) ||
					(action.id == "issues.actions" && len(m.issues.actionList()) == 0) ||
					(action.id == "projects.create" && len(m.projects.visible) == 0) ||
					(m.state == stateArticleDetail && m.articles.article == nil) {
					continue
				}
				items = append(items, paletteItem{
					label: action.description, kind: "Action", actionID: action.id,
				})
			}
		}
	} else {
		// Local results are available immediately, even when the network is slow.
		if m.state == stateDetail && m.stateData != "" {
			items = append(items, paletteItem{label: m.stateData, kind: "Recent issue", state: stateDetail, data: m.stateData})
		}
		for i := len(m.history) - 1; i >= 0; i-- {
			entry := m.history[i]
			if entry.state == stateDetail && entry.data != "" {
				items = append(items, paletteItem{label: entry.data, kind: "Recent issue", state: stateDetail, data: entry.data})
			}
		}
		for _, q := range m.savedSearches {
			items = append(items, paletteItem{label: q.Name, detail: q.Query, kind: "Saved view", state: stateIssues, data: "query:" + q.Query})
		}
		for _, p := range m.dashboard.projects {
			if p.ShortName != "" {
				items = append(items, paletteItem{label: p.Name, detail: p.ShortName, kind: "Project", state: stateIssues, data: p.ShortName})
			}
		}
		issues := append([]ytcli.Issue(nil), m.dashboard.issues...)
		issues = append(issues, m.issues.issues...)
		issues = append(issues, m.paletteRemote...)
		for _, issue := range issues {
			if issue.IDReadable != "" {
				items = append(items, paletteItem{label: issue.IDReadable + "  " + issue.Summary, kind: "Issue", state: stateDetail, data: issue.IDReadable})
			}
		}
	}
	seen := map[string]bool{}
	filtered := make([]paletteItem, 0, len(items))
	for _, item := range items {
		id := fmt.Sprintf("%s/%s/%s", item.state, item.data, item.actionID)
		if m.paletteKind == paletteCommands {
			id = item.label
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		filtered = append(filtered, item)
	}
	return fuzzyFilter(filtered, m.paletteInput.Value(), func(item paletteItem) string { return item.label + " " + item.detail })
}

func (m AppModel) paletteSearchCmd(query string) tea.Cmd {
	client := m.client.Snapshot()
	generation := m.paletteGeneration
	return func() tea.Msg {
		// Free-text is valid YouTrack query syntax; no field names are assumed.
		issues, err := client.ListIssueSummaries("", query, 30, 0)
		return paletteSearchMsg{query: query, generation: generation, issues: issues, err: err}
	}
}

func (m *AppModel) updatePalette(msg tea.KeyMsg) tea.Cmd {
	items := m.paletteItems()
	switch {
	case matchesConfiguredAction(m.cfg, "picker.cancel", msg.String()):
		m.paletteShow = false
		m.paletteInput.Blur()
		return nil
	case matchesConfiguredAction(m.cfg, "picker.previous", msg.String()):
		if m.paletteCursor > 0 {
			m.paletteCursor--
		}
		return nil
	case matchesConfiguredAction(m.cfg, "picker.next", msg.String()) || matchesConfiguredAction(m.cfg, "picker.tab", msg.String()):
		if m.paletteCursor < len(items)-1 {
			m.paletteCursor++
		}
		return nil
	case matchesConfiguredAction(m.cfg, "picker.open", msg.String()):
		return m.activatePaletteItem()
	default:
		before := m.paletteInput.Value()
		next, cmd := m.paletteInput.Update(msg)
		m.paletteInput = next
		if before != next.Value() {
			m.paletteCursor = 0
			if m.paletteKind == paletteJump && strings.TrimSpace(next.Value()) != "" {
				query := next.Value()
				return tea.Batch(cmd, tea.Tick(220*time.Millisecond, func(time.Time) tea.Msg {
					return paletteQueryMsg{query: query, generation: m.paletteGeneration}
				}))
			}
			m.paletteRemote = nil
			m.paletteErr = nil
		}
		return cmd
	}
}

func (m *AppModel) activatePaletteItem() tea.Cmd {
	items := m.paletteItems()
	if m.paletteCursor < 0 || m.paletteCursor >= len(items) {
		return nil
	}
	chosen := items[m.paletteCursor]
	m.paletteShow = false
	m.paletteInput.Blur()
	if chosen.state != "" {
		m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
		return m.switchState(chosen.state, chosen.data, false)
	}
	return m.performAction(chosen.actionID)
}

// Size by rendered terminal rows, including wrapped headings and hints.
func (m AppModel) palettePageSize() int {
	for count := min(9, max(1, m.height-10)); count > 1; count-- {
		if lipgloss.Height(m.renderPaletteRows(count)) <= m.height {
			return count
		}
	}
	return 1
}

func (m AppModel) renderPalette() string {
	return m.renderPaletteRows(m.palettePageSize())
}

func (m AppModel) renderPaletteRows(visible int) string {
	title := "Jump to an issue, project or saved view"
	if m.paletteKind == paletteCommands {
		title = "Actions"
	}
	width := min(76, max(22, m.width-10))
	// Keep enough surrounding context visible even in narrow terminals.
	height := visible
	items := m.paletteItems()
	if m.paletteCursor >= len(items) {
		m.paletteCursor = 0
	}
	start := max(0, m.paletteCursor-height+1)
	lines := []string{
		lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(title),
		m.paletteInput.View(), "",
	}
	if len(items) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching destinations or actions."))
	}
	for i := start; i < len(items) && i < start+height; i++ {
		item := items[i]
		label := item.kind + "  " + item.label
		if item.actionID != "" {
			if hint := m.actionHint(item.actionID); hint != "" && hint != "Unbound" {
				label += " · " + hint
			}
		}
		display := truncateString(terminalLine(label), max(10, width-7))
		if i == m.paletteCursor {
			lines = append(lines, StyleSelected.Render("▸ "+display))
		} else {
			lines = append(lines, "  "+display)
		}
	}
	if m.paletteKind == paletteJump && m.paletteErr != nil {
		lines = append(lines, StyleSubtext.Render("Remote search unavailable; local results remain available."))
	}
	// Fit the dialog's *actual* content width. The close affordance must
	// remain visible even at 42 columns; retain paired Tab navigation next.
	budget := max(10, width-5)
	hint := m.actionHint("picker.open") + " Open · " + m.actionHint("picker.cancel") + " Back"
	prepend := func(part string) {
		if part != "" && ansi.StringWidth(part+" · "+hint) <= budget {
			hint = part + " · " + hint
		}
	}
	forward := m.actionHint("picker.tab")
	backward := m.actionHintForKey("picker.previous", "shift+tab")
	if forward != "" && forward != "Unbound" && backward != "" {
		prepend(forward + "/" + backward + " Next/Prev")
	} else if forward != "" && forward != "Unbound" {
		prepend(forward + " Next")
	}
	prepend(m.actionHint("picker.previous") + "/" + m.actionHint("picker.next") + " Move")
	prepend("Type to find")

	lines = append(lines, "", StyleHelp.Render(hint))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}

// The command palette invokes the same application actions as keyboard input.
// It does not enqueue synthetic key events that may be consumed by a later view.
func (m AppModel) refreshActionID() string {
	switch m.state {
	case stateDashboard:
		return "dashboard.refresh"
	case stateDetail:
		return "detail.refresh"
	case stateIssues:
		return "issues.refresh"
	case stateProjects:
		return "projects.refresh"
	case stateBoards:
		return "boards.refresh"
	case stateArticles:
		return "articles.refresh"
	default:
		return ""
	}
}

func (m *AppModel) performAction(id string) tea.Cmd {
	if m.state == stateGitHub && strings.HasPrefix(id, "github.") {
		next, cmd := m.github.performAction(id)
		m.github = next
		return cmd
	}
	switch id {
	case "issues.actionRecover", "dashboard.actionRecover", "detail.actionRecover":
		m.openQuickRecovery()
		return nil
	case "global.github":
		m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
		return m.switchState(stateGitHub, "", false)
	case "detail.review":
		if m.state != stateDetail {
			return nil
		}
		return m.openLinkedGitHub()
	case "global.jump":
		return m.openPalette(paletteJump)
	case "global.saved":
		return m.openSavedSearches()
	case "global.help":
		m.openHelp()
		return nil
	case "global.search":
		return m.openGlobalSearch()
	case "switch-server":
		m.welcome = newWelcomeModel(m.client, m.cfg, nil, "")
		m.welcome.checking = false
		m.welcome.loggedIn = false
		m.welcome.selectingServer = true
		m.welcome.err = nil
		m.welcome.pendingServer = nil
		m.history = nil
		return m.switchState(stateWelcome, "", false)
	}
	if m.state == stateDetail && strings.HasPrefix(id, "detail.") {
		if id == "detail.refresh" {
			delete(m.detailCache, m.stateData)
		}
		next, cmd := m.detail.performNormalAction(id)
		m.detail = next
		m.detail.updateViewportSizes()
		return cmd
	}
	if m.state == stateIssues && strings.HasPrefix(id, "issues.") {
		next, cmd := m.issues.performIssueAction(id)
		m.issues = next
		return cmd
	}
	if m.state == stateDashboard && id == "dashboard.actions" && m.actionAvailable(id) {
		m.dashboard.actionMode = true
		m.dashboard.actionCursor = 0
		m.dashboard.actionScroll = 0
		return nil
	}
	if m.state == stateDashboard && id == "dashboard.favourite" {
		if m.cfg == nil {
			m.status, m.isStatusErr = "No favourite view set yet.", true
			return nil
		}
		favView := m.cfg.GetFavoriteView(m.client.AccountStorageKey())
		if favView == "" {
			m.status, m.isStatusErr = "No favourite view set yet.", true
			return nil
		}
		m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
		return m.switchState(stateIssues, favView, false)
	}
	if m.state == stateDashboard && id == "dashboard.refresh" {
		m.dashboard.loadingIssues = true
		m.dashboard.loadingProj = true
		m.dashboard.loadingSaved = true
		m.dashboard.generation++
		m.dashboard.err, m.dashboard.issuesErr, m.dashboard.projectsErr, m.dashboard.savedErr = nil, nil, nil, nil
		return m.dashboard.loadDataCmd()
	}
	if m.state == stateProjects && id == "projects.refresh" {
		m.projects.loading, m.projects.err = true, nil
		return m.projects.loadProjectsCmd()
	}
	if m.state == stateBoards && id == "boards.refresh" {
		m.boards.loading, m.boards.err = true, nil
		m.boards.expanded = make(map[string]bool)
		m.boards.sprints = make(map[string][]ytcli.Sprint)
		m.boards.loadingSprints = make(map[string]bool)
		return m.boards.loadBoardsCmd()
	}
	if m.state == stateArticles && id == "articles.refresh" {
		m.articles.loading, m.articles.err = true, nil
		return m.articles.loadCmd()
	}
	switch m.state {
	case stateDashboard:
		var destination State
		var data string
		switch id {
		case "dashboard.create":
			destination = stateForm
			if m.dashboard.active == panelProjects && len(m.dashboard.projects) > 0 {
				data = m.dashboard.projects[m.dashboard.projectCursor].ShortName
			} else if m.dashboard.active == panelIssues {
				data = m.dashboard.selectedIssueProjectCode()
			}
		case "dashboard.projects":
			destination = stateProjects
		case "dashboard.boards":
			destination = stateBoards
		case "dashboard.articles":
			destination = stateArticles
		case "dashboard.mine":
			destination, data = stateIssues, "my-work"
		}
		if destination != "" {
			m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
			return m.switchState(destination, data, false)
		}
	case stateProjects:
		switch id {
		case "projects.find":
			m.projects.previousSearch = m.projects.searchInput.Value()
			m.projects.searchMode = true
			m.projects.searchInput.Focus()
		case "projects.create":
			if cursor := m.projects.table.Cursor(); cursor >= 0 && cursor < len(m.projects.visible) {
				m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
				return m.switchState(stateForm, m.projects.visible[cursor].ShortName, false)
			}
		}
	case stateBoards:
		if id == "boards.find" {
			m.boards.previousSearch = m.boards.searchInput.Value()
			m.boards.searchMode = true
			m.boards.searchInput.Focus()
		}
	case stateArticles:
		if id == "articles.find" {
			m.articles.searchActive = true
			m.articles.search.Focus()
		}
	case stateArticleDetail:
		switch id {
		case "article-detail.edit":
			m.articles.startEditor()
		case "article-detail.refresh":
			m.articles.loading = true
			return m.articles.loadDetailCmd(m.articles.article.IDReadable)
		}
	}
	return nil
}
