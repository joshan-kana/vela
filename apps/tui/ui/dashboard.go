package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type activePanel int

const (
	panelIssues activePanel = iota
	panelSaved
	panelProjects
)

type dashboardModel struct {
	client              *ytcli.Client
	cfg                 *config.Config
	issues              []ytcli.Issue
	projects            []ytcli.Project
	searches            []ytcli.SavedSearch
	workQueries         []string
	workLabel           string
	savedCursor         int
	savedScrollOffset   int
	savedErr            error
	active              activePanel
	issueCursor         int
	projectCursor       int
	issueScrollOffset   int
	projectScrollOffset int
	loadingIssues       bool
	loadingProj         bool
	loadingSaved        bool
	issuesErr           error
	projectsErr         error
	generation          uint64
	err                 error
	actionErr           error
	actionIssue         string
	spinner             spinner.Model
	width               int
	height              int
	actionMode          bool
	actionCursor        int
	actionScroll        int
	loadingText         string
}

func newDashboardModel(client *ytcli.Client, cfg *config.Config) dashboardModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))
	return dashboardModel{
		client:        client,
		cfg:           cfg,
		active:        panelIssues,
		loadingIssues: true,
		loadingProj:   true,
		loadingSaved:  true,
		spinner:       s,
	}
}

type dashboardDataMsg struct {
	issues   []ytcli.Issue
	projects []ytcli.Project
	searches []ytcli.SavedSearch
	savedErr error
	err      error
}

func (m dashboardModel) selectedIssueProjectCode() string {
	if m.issueCursor < 0 || m.issueCursor >= len(m.issues) || m.issues[m.issueCursor].Project == nil {
		return ""
	}
	code := m.issues[m.issueCursor].Project.ShortName
	if code == "" {
		code = m.issues[m.issueCursor].Project.ID
	}
	return code
}

func (m dashboardModel) actionList() []config.ActionConfig {
	if m.cfg == nil {
		return nil
	}
	return m.cfg.GetActions(m.selectedIssueProjectCode())
}

type dashboardActionFinishedMsg struct {
	generation uint64
	issue      string
	err        error
}

type dashboardIssuesMsg struct {
	generation uint64
	issues     []ytcli.Issue
	err        error
}
type dashboardProjectsMsg struct {
	generation uint64
	projects   []ytcli.Project
	err        error
}
type dashboardSavedMsg struct {
	generation uint64
	searches   []ytcli.SavedSearch
	err        error
}

// Work and saved-search results are resolved together to avoid showing a
// temporary hardcoded issue set before the server's My Work view is known.
type dashboardWorkMsg struct {
	generation uint64
	queries    []string
	label      string
	issues     []ytcli.Issue
	issuesErr  error
	searches   []ytcli.SavedSearch
	savedErr   error
}

func selectWorkQueries(cfg *config.Config, accountKey string, searches []ytcli.SavedSearch) ([]string, string) {
	if cfg != nil && accountKey != "" {
		if query := strings.TrimSpace(cfg.MyWorkQueries[accountKey]); query != "" {
			return []string{query}, "Configured work view"
		}
	}
	for _, search := range searches {
		if strings.EqualFold(strings.TrimSpace(search.Name), "My work") && strings.TrimSpace(search.Query) != "" {
			return []string{strings.TrimSpace(search.Query)}, search.Name
		}
	}
	return []string{"for: me #Unresolved"}, "YouTrack · assigned unresolved"
}

func (m dashboardModel) resolveWorkQueries(searches []ytcli.SavedSearch) ([]string, string) {
	account := ""
	if m.client != nil {
		account = m.client.AccountStorageKey()
	}
	return selectWorkQueries(m.cfg, account, searches)
}

func (m dashboardModel) currentWorkQueries() []string {
	if len(m.workQueries) > 0 {
		return append([]string(nil), m.workQueries...)
	}
	if (m.loadingSaved || m.savedErr != nil) && len(m.searches) == 0 {
		// Missing discovery data is not evidence of no saved searches.
		// Let the standalone list retry discovery rather than falling back.
		return nil
	}
	queries, _ := m.resolveWorkQueries(m.searches)
	return queries
}

func (m dashboardModel) loadDataCmd() tea.Cmd {
	client := m.client.Snapshot()
	generation := m.generation
	return tea.Batch(
		func() tea.Msg {
			views, savedErr := client.ListSavedSearches()
			queries, label := m.resolveWorkQueries(views)
			if savedErr != nil && (m.cfg == nil || strings.TrimSpace(m.cfg.MyWorkQueries[client.AccountStorageKey()]) == "") {
				return dashboardWorkMsg{generation: generation, searches: views, savedErr: savedErr,
					issuesErr: fmt.Errorf("discover My Work searches: %w", savedErr)}
			}
			issues, issuesErr := fetchWorkIssues(client, queries, 100, 42)
			return dashboardWorkMsg{generation: generation, queries: queries, label: label,
				issues: issues, issuesErr: issuesErr, searches: views, savedErr: savedErr}
		},
		func() tea.Msg {
			projects, err := client.ListProjects()
			return dashboardProjectsMsg{generation: generation, projects: projects, err: err}
		},
	)
}

func (m dashboardModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadDataCmd())
}

func (m dashboardModel) Update(msg tea.Msg) (res dashboardModel, retCmd tea.Cmd) {
	defer func() {
		res.updateScrollOffsets()
	}()
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case dashboardWorkMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loadingIssues, m.loadingSaved = false, false
		m.issuesErr, m.savedErr = msg.issuesErr, msg.savedErr
		m.workQueries, m.workLabel = append([]string(nil), msg.queries...), msg.label
		if msg.issuesErr == nil {
			m.issues = msg.issues
			m.issueCursor = min(max(0, m.issueCursor), max(0, len(m.issues)-1))
		}
		if msg.savedErr == nil {
			m.searches = alphabeticalSavedSearches(msg.searches)
			m.savedCursor = min(max(0, m.savedCursor), max(0, len(m.searches)-1))
		}
		return m, nil
	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case dashboardIssuesMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loadingIssues = false
		m.issuesErr = msg.err
		if msg.err == nil {
			m.issues = msg.issues
			if m.issueCursor >= len(m.issues) {
				m.issueCursor = max(0, len(m.issues)-1)
			}
		}
		return m, nil
	case dashboardProjectsMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loadingProj = false
		m.projectsErr = msg.err
		if msg.err == nil {
			m.projects = msg.projects
			if m.projectCursor >= len(m.projects) {
				m.projectCursor = max(0, len(m.projects)-1)
			}
		}
		return m, nil
	case dashboardSavedMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loadingSaved = false
		m.savedErr = msg.err
		if msg.err == nil {
			m.searches = alphabeticalSavedSearches(msg.searches)
			if m.savedCursor >= len(m.searches) {
				m.savedCursor = max(0, len(m.searches)-1)
			}
		}
		return m, nil
	case dashboardDataMsg:
		m.loadingIssues = false
		m.loadingProj = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.issues = msg.issues
		m.searches = alphabeticalSavedSearches(msg.searches)
		m.savedErr = msg.savedErr
		m.projects = msg.projects
		if len(m.issues) == 0 {
			if len(m.searches) > 0 {
				m.active = panelSaved
			} else {
				m.active = panelProjects
			}
		}
		// Clamp cursors
		if m.issueCursor >= len(m.issues) {
			m.issueCursor = 0
		}
		if m.projectCursor >= len(m.projects) {
			m.projectCursor = 0
		}
		if m.savedCursor >= len(m.searches) {
			m.savedCursor = 0
		}
		if len(m.projects) > m.projectCursor && m.projects[m.projectCursor].ShortName == "" {
			m.projectCursor = 0
		}
		return m, nil

	case dashboardActionFinishedMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loadingIssues = false
		m.loadingProj = false
		m.loadingText = ""
		m.actionMode = false
		m.actionErr = msg.err
		m.actionIssue = msg.issue
		if msg.err != nil {
			return m, nil
		}
		m.loadingIssues = true
		m.loadingProj = true
		m.err = nil
		return m, m.loadDataCmd()

	case tea.KeyMsg:
		if m.loadingText == "Running action..." {
			return m, nil
		}
		if m.actionMode && m.cfg != nil {
			switch {
			case matchesConfiguredAction(m.cfg, "dashboard-actions.cancel", msg.String()):
				m.actionMode = false
				return m, nil
			case matchesConfiguredAction(m.cfg, "dashboard-actions.previous", msg.String()):
				m.moveActionCursor(-1)
				return m, nil
			case matchesConfiguredAction(m.cfg, "dashboard-actions.next", msg.String()):
				m.moveActionCursor(1)
				return m, nil
			case matchesConfiguredAction(m.cfg, "dashboard-actions.open", msg.String()):
				return m, m.runSelectedAction()
			default:
				// Project-configured action shortcuts remain independent of navigation.
				for _, act := range m.actionList() {
					if msg.String() == act.Shortcut {
						return m, m.runAction(act)
					}
				}
			}
			return m, nil
		}

		if m.err != nil {
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "r":
				m.loadingIssues = true
				m.loadingProj = true
				m.loadingSaved = true
				m.generation++
				m.err = nil
				m.issuesErr = nil
				m.projectsErr = nil
				m.savedErr = nil
				return m, m.loadDataCmd()
			}
			return m, nil
		}
		switch msg.String() {
		case "tab", "shift+tab":
			panels := []activePanel{panelIssues, panelSaved, panelProjects}
			next := 0
			for i, panel := range panels {
				if panel == m.active {
					next = i
					break
				}
			}
			if msg.String() == "tab" {
				next = (next + 1) % len(panels)
			} else {
				next = (next + len(panels) - 1) % len(panels)
			}
			m.active = panels[next]
			return m, nil
		case "m":
			return m, func() tea.Msg { return pushStateMsg{state: stateIssues, data: "my-work"} }
		case "pgup", "pgdown", "home", "end", "G":
			step := max(1, (m.height-8)/2)
			var direction, limit int
			if m.active == panelIssues && len(m.issues) > 0 {
				limit = len(m.issues)
				if msg.String() == "pgup" {
					direction = -step
				} else if msg.String() == "pgdown" {
					direction = step
				}
				if msg.String() == "home" {
					m.issueCursor = 0
				} else if msg.String() == "end" || msg.String() == "G" {
					m.issueCursor = limit - 1
				} else {
					m.issueCursor = max(0, min(limit-1, m.issueCursor+direction))
				}
			} else if m.active == panelSaved && len(m.searches) > 0 {
				limit = len(m.searches)
				if msg.String() == "pgup" {
					direction = -step
				} else if msg.String() == "pgdown" {
					direction = step
				}
				if msg.String() == "home" {
					m.savedCursor = 0
				} else if msg.String() == "end" || msg.String() == "G" {
					m.savedCursor = limit - 1
				} else {
					m.savedCursor = max(0, min(limit-1, m.savedCursor+direction))
				}
			} else if m.active == panelProjects && len(m.projects) > 0 {
				limit = len(m.projects)
				if msg.String() == "pgup" {
					direction = -step
				} else if msg.String() == "pgdown" {
					direction = step
				}
				if msg.String() == "home" {
					m.projectCursor = 0
				} else if msg.String() == "end" || msg.String() == "G" {
					m.projectCursor = limit - 1
				} else {
					m.projectCursor = max(0, min(limit-1, m.projectCursor+direction))
				}
				for m.projectCursor > 0 && m.projects[m.projectCursor].ShortName == "" {
					m.projectCursor--
				}
			}
			return m, nil
		case "up", "k":
			if m.active == panelIssues && len(m.issues) > 0 {
				m.issueCursor--
				if m.issueCursor < 0 {
					m.issueCursor = len(m.issues) - 1
				}
			} else if m.active == panelSaved && len(m.searches) > 0 {
				m.savedCursor--
				if m.savedCursor < 0 {
					m.savedCursor = len(m.searches) - 1
				}
			} else if m.active == panelProjects && len(m.projects) > 0 {
				m.projectCursor--
				if m.projectCursor < 0 {
					m.projectCursor = len(m.projects) - 1
				}
				// Skip separator line if selected
				if m.projects[m.projectCursor].ShortName == "" {
					m.projectCursor--
					if m.projectCursor < 0 {
						m.projectCursor = len(m.projects) - 1
					}
				}
			}
		case "down", "j":
			if m.active == panelIssues && len(m.issues) > 0 {
				m.issueCursor++
				if m.issueCursor >= len(m.issues) {
					m.issueCursor = 0
				}
			} else if m.active == panelSaved && len(m.searches) > 0 {
				m.savedCursor++
				if m.savedCursor >= len(m.searches) {
					m.savedCursor = 0
				}
			} else if m.active == panelProjects && len(m.projects) > 0 {
				m.projectCursor++
				if m.projectCursor >= len(m.projects) {
					m.projectCursor = 0
				}
				// Skip separator line if selected
				if m.projects[m.projectCursor].ShortName == "" {
					m.projectCursor++
					if m.projectCursor >= len(m.projects) {
						m.projectCursor = 0
					}
				}
			}
		case "enter":
			if m.active == panelIssues && len(m.issues) > 0 {
				// Push issue details screen
				selectedIssue := m.issues[m.issueCursor]
				return m, func() tea.Msg {
					return pushStateMsg{state: stateDetail, data: selectedIssue.IDReadable}
				}
			} else if m.active == panelSaved && len(m.searches) > 0 {
				selected := m.searches[m.savedCursor]
				return m, func() tea.Msg { return pushStateMsg{state: stateIssues, data: "query:" + selected.Query} }
			} else if m.active == panelProjects && len(m.projects) > 0 {
				// Push issues list screen filtered by project
				selectedProj := m.projects[m.projectCursor]
				return m, func() tea.Msg {
					return pushStateMsg{state: stateIssues, data: selectedProj.ShortName}
				}
			}
		case " ":
			if m.active == panelIssues && len(m.issues) > 0 && len(m.actionList()) > 0 {
				m.actionMode = true
				m.actionCursor = 0
			}
			return m, nil
		case "r":
			m.loadingIssues = true
			m.loadingProj = true
			m.loadingSaved = true
			m.generation++
			m.issuesErr = nil
			m.projectsErr = nil
			m.savedErr = nil
			m.err = nil
			return m, m.loadDataCmd()
		case "n":
			var initialProj string
			if m.active == panelProjects && len(m.projects) > 0 {
				initialProj = m.projects[m.projectCursor].ShortName
			}
			if m.active == panelIssues {
				initialProj = m.selectedIssueProjectCode()
			}
			return m, func() tea.Msg {
				return pushStateMsg{state: stateForm, data: initialProj}
			}
		case "p":
			// Switch to projects full screen
			return m, func() tea.Msg {
				return pushStateMsg{state: stateProjects}
			}
		case "a":
			return m, func() tea.Msg { return pushStateMsg{state: stateArticles} }
		case "b":
			// Switch to agile boards full screen
			return m, func() tea.Msg {
				return pushStateMsg{state: stateBoards}
			}
		}
	}
	return m, nil
}

func (m dashboardModel) panelLabel(panel activePanel) string {
	switch panel {
	case panelIssues:
		return fmt.Sprintf("Work (%d)", len(m.issues))
	case panelSaved:
		return fmt.Sprintf("Views (%d)", len(m.searches))
	default:
		return fmt.Sprintf("Projects (%d)", len(m.projects))
	}
}

func (m dashboardModel) sectionLines(width, height int) []string {
	lines := []string{}
	appendSelected := func(index, selected int, label string) {
		label = truncateString(terminalLine(label), max(10, width-4))
		if index == selected {
			lines = append(lines, StyleSelected.Render("▸ "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	switch m.active {
	case panelIssues:
		lines = append(lines, StyleTitle.Render("My work"))
		if label := strings.TrimSpace(m.workLabel); label != "" && !strings.EqualFold(label, "My work") {
			lines = append(lines, StyleSubtext.Render(terminalLine(label)))
		}
		lines = append(lines, "")
		if m.issuesErr != nil {
			return append(lines, StyleErrorMessage.Render("Could not load issues · r Retry"))
		}
		if m.loadingIssues && len(m.issues) == 0 {
			return append(lines, StyleSubtext.Render("Loading My work..."))
		}
		if len(m.issues) == 0 {
			return append(lines, StyleSubtext.Render("No issues match your My work view."))
		}
		shown := max(1, height-4)
		first := calculateScrollOffset(m.issueCursor, m.issueScrollOffset, shown, len(m.issues))
		for i := first; i < len(m.issues) && i < first+shown; i++ {
			issue := m.issues[i]
			appendSelected(i, m.issueCursor, issue.IDReadable+"  "+issue.Summary)
		}
		if len(m.issues) > shown {
			lines = append(lines, StyleSubtext.Render(fmt.Sprintf("%d of %d · ↑↓ Scroll", m.issueCursor+1, len(m.issues))))
		}
	case panelSaved:
		lines = append(lines, StyleTitle.Render("Saved views"), StyleSubtext.Render("Queries from YouTrack"), "")
		if m.loadingSaved && len(m.searches) == 0 {
			return append(lines, StyleSubtext.Render("Loading saved views..."))
		}
		if m.savedErr != nil {
			return append(lines, StyleErrorMessage.Render("Could not load saved views · r Retry"))
		}
		if len(m.searches) == 0 {
			return append(lines, StyleSubtext.Render("No saved views."))
		}
		shown := max(1, height-4)
		first := calculateScrollOffset(m.savedCursor, m.savedScrollOffset, shown, len(m.searches))
		for i := first; i < len(m.searches) && i < first+shown; i++ {
			appendSelected(i, m.savedCursor, m.searches[i].Name)
		}
		if len(m.searches) > shown {
			lines = append(lines, StyleSubtext.Render(fmt.Sprintf("%d of %d · ↑↓ Scroll", m.savedCursor+1, len(m.searches))))
		}
	case panelProjects:
		lines = append(lines, StyleTitle.Render("Projects"), StyleSubtext.Render("Accessible YouTrack projects"), "")
		if m.projectsErr != nil {
			return append(lines, StyleErrorMessage.Render("Could not load projects · r Retry"))
		}
		if m.loadingProj && len(m.projects) == 0 {
			return append(lines, StyleSubtext.Render("Loading projects..."))
		}
		if len(m.projects) == 0 {
			return append(lines, StyleSubtext.Render("No accessible projects."))
		}
		shown := max(1, height-4)
		first := calculateScrollOffset(m.projectCursor, m.projectScrollOffset, shown, len(m.projects))
		for i := first; i < len(m.projects) && i < first+shown; i++ {
			project := m.projects[i]
			appendSelected(i, m.projectCursor, project.ShortName+"  "+project.Name)
		}
		if len(m.projects) > shown {
			lines = append(lines, StyleSubtext.Render(fmt.Sprintf("%d of %d · ↑↓ Scroll", m.projectCursor+1, len(m.projects))))
		}
	}
	return lines
}

func (m dashboardModel) previewLines(width int) []string {
	lines := []string{StyleTitle.Render("Selected"), ""}
	switch m.active {
	case panelIssues:
		if m.issueCursor >= 0 && m.issueCursor < len(m.issues) {
			issue := m.issues[m.issueCursor]
			lines = append(lines, StyleNormal.Bold(true).Render(terminalLine(issue.IDReadable)))
			if summary := strings.TrimSpace(issue.Summary); summary != "" {
				wrapped := strings.Split(ansi.Wrap(terminalLine(summary), max(12, width-2), " "), "\n")
				if len(wrapped) > 3 {
					wrapped = append(wrapped[:2], truncateString(wrapped[2], max(12, width-5))+"...")
				}
				lines = append(lines, wrapped...)
			}
			if issue.Project != nil {
				lines = append(lines, StyleSubtext.Render(terminalLine("Project · "+issue.Project.Name)))
			}
			if state := issue.State(); state != "" {
				lines = append(lines, StyleSubtext.Render(terminalLine("State · "+state)))
			}
			if priority := issue.Priority(); priority != "" {
				lines = append(lines, StyleSubtext.Render(terminalLine("Priority · "+priority)))
			}
			if assigned := issue.Assignee(); assigned != "" {
				lines = append(lines, StyleSubtext.Render(terminalLine("Assignee · "+assigned)))
			}
			hints := []string{
				configuredActionHint(m.cfg, "navigation.open") + " Open",
				configuredActionHint(m.cfg, "dashboard.create") + " New",
			}
			if len(m.actionList()) > 0 {
				hints = append(hints, configuredActionHint(m.cfg, "dashboard.actions")+" Actions")
			}
			lines = append(lines, "", StyleHelp.Render(strings.Join(hints, " · ")))
		}
	case panelSaved:
		if m.savedCursor >= 0 && m.savedCursor < len(m.searches) {
			item := m.searches[m.savedCursor]
			lines = append(lines, StyleNormal.Bold(true).Render(truncateString(terminalLine(item.Name), width-2)), "", StyleSubtext.Render(truncateString(terminalLine(item.Query), width-2)), "", StyleHelp.Render(configuredActionHint(m.cfg, "navigation.open")+" Open · "+configuredActionHint(m.cfg, "global.saved")+" Browse all"))
		}
	case panelProjects:
		if m.projectCursor >= 0 && m.projectCursor < len(m.projects) {
			project := m.projects[m.projectCursor]
			lines = append(lines, StyleNormal.Bold(true).Render(truncateString(terminalLine(project.Name), width-2)), StyleSubtext.Render(terminalLine(project.ShortName)), "", StyleHelp.Render(configuredActionHint(m.cfg, "navigation.open")+" Issues · "+configuredActionHint(m.cfg, "dashboard.create")+" New issue"))
		}
	}
	return lines
}

func (m dashboardModel) View() string {
	if m.err != nil {
		return StyleErrorMessage.Render(terminalLine(fmt.Sprintf("Could not load your workspace: %v · r Retry", m.err)))
	}
	availableWidth := max(20, m.width-6)
	availableHeight := max(3, m.height-4)
	wide := m.width >= 100
	var body string
	if wide {
		navWidth := min(23, max(15, availableWidth/5))
		mainWidth := max(20, availableWidth-navWidth-3)
		nav := []string{StyleTitle.Render("Workspace"), ""}
		for _, panel := range []activePanel{panelIssues, panelSaved, panelProjects} {
			label := truncateString(m.panelLabel(panel), navWidth-3)
			if panel == m.active {
				nav = append(nav, StyleSelected.Render("▸ "+label))
			} else {
				nav = append(nav, "  "+label)
			}
		}
		nav = append(nav, "", "  a  Knowledge base", "  b  Agile boards")
		right := m.sectionLines(mainWidth, availableHeight)
		if mainWidth >= 75 {
			listWidth := max(33, (mainWidth*57)/100)
			previewWidth := max(20, mainWidth-listWidth-3)
			list := lipgloss.NewStyle().Width(listWidth).Render(strings.Join(m.sectionLines(listWidth, availableHeight), "\n"))
			preview := lipgloss.NewStyle().Width(previewWidth).Render(strings.Join(m.previewLines(previewWidth), "\n"))
			body = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(navWidth).Render(strings.Join(nav, "\n")), "  ", list, "   ", preview)
		} else {
			body = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(navWidth).Render(strings.Join(nav, "\n")), "   ", strings.Join(right, "\n"))
		}
	} else {
		nav := []string{}
		for _, panel := range []activePanel{panelIssues, panelSaved, panelProjects} {
			label := m.panelLabel(panel)
			if panel == m.active {
				nav = append(nav, StyleSelected.Render("["+label+"]"))
			} else {
				nav = append(nav, label)
			}
		}
		tabs := lipgloss.JoinHorizontal(lipgloss.Left, strings.Join(nav, "  "))
		body = lipgloss.JoinVertical(lipgloss.Left, tabs, StyleSubtext.Render("a Articles · b Agile"), "", strings.Join(m.sectionLines(availableWidth, availableHeight-3), "\n"))
	}
	if m.actionErr != nil && m.active == panelIssues &&
		m.issueCursor >= 0 && m.issueCursor < len(m.issues) &&
		m.issues[m.issueCursor].IDReadable == m.actionIssue {
		hint := configuredActionHint(m.cfg, "dashboard.actionRecover")
		body = lipgloss.JoinVertical(lipgloss.Left,
			StyleErrorMessage.Render(truncateString(terminalLine(
				"Quick action failed for "+m.actionIssue+": "+m.actionErr.Error()+" · "+hint+" Recover"),
				max(10, m.width-8))),
			body)
	}
	result := lipgloss.JoinVertical(lipgloss.Left, StyleTitle.Render("Home"), "", body)
	if m.actionMode {
		result = centeredOverlay(result, m.actionPopup(), m.width, m.height)
	}
	return result
}

func (m *dashboardModel) runSelectedAction() tea.Cmd {
	actions := m.actionList()
	if m.actionCursor < 0 || m.actionCursor >= len(actions) {
		m.actionMode = false
		return nil
	}
	return m.runAction(actions[m.actionCursor])
}

func (m *dashboardModel) runAction(action config.ActionConfig) tea.Cmd {
	if m.loadingText != "" || len(m.issues) == 0 || m.active != panelIssues || m.client == nil || m.cfg == nil {
		m.actionMode = false
		return nil
	}
	if err := config.ValidateActionShortcutConflicts(m.cfg.Actions, m.cfg.Keybindings); err != nil {
		m.actionMode = false
		m.actionErr = err
		m.actionIssue = m.issues[m.issueCursor].IDReadable
		return nil
	}
	issueID := m.issues[m.issueCursor].IDReadable
	m.loadingIssues = true
	m.loadingProj = true
	m.loadingText = "Running action..."
	m.actionErr = nil
	m.actionIssue = issueID
	client := m.client.Snapshot()
	return func() tea.Msg {
		err := executeAction(client, issueID, action)
		return dashboardActionFinishedMsg{generation: m.generation, issue: issueID, err: err}
	}
}

// Every surface renders the same height-bounded action menu.
type dashboardActionMenu = quickActionMenu

func (m dashboardModel) actionPageSize() int {
	return quickActionPageSize(m.height)
}

func (m dashboardModel) visibleActionStart() int {
	return quickActionStart(m.actionCursor, m.actionScroll, len(m.actionList()), m.height)
}

func (m *dashboardModel) moveActionCursor(delta int) {
	m.actionCursor = quickActionMove(m.actionCursor, delta, len(m.actionList()))
	m.actionScroll = m.visibleActionStart()
}

func (m dashboardModel) actionMenu() dashboardActionMenu {
	return renderQuickActionMenu(m.actionList(), m.actionCursor, m.actionScroll, m.width, m.height, m.cfg, false)
}

func (m dashboardModel) actionPopup() string {
	return m.actionMenu().popup
}

func truncateString(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return ansi.Truncate(s, maxLen, "")
	}
	return ansi.Truncate(s, maxLen, "...")
}

func (m *dashboardModel) updateScrollOffsets() {
	panelHeight := m.height - 4
	maxVisibleIssues := panelHeight - 4
	if maxVisibleIssues < 1 {
		maxVisibleIssues = 1
	}
	m.issueScrollOffset = calculateScrollOffset(m.issueCursor, m.issueScrollOffset, maxVisibleIssues, len(m.issues))

	maxVisibleProjects := panelHeight - 4
	if maxVisibleProjects < 1 {
		maxVisibleProjects = 1
	}
	m.projectScrollOffset = calculateScrollOffset(m.projectCursor, m.projectScrollOffset, maxVisibleProjects, len(m.projects))
}

func calculateScrollOffset(cursor, offset, maxVisible, total int) int {
	if total <= maxVisible {
		return 0
	}
	if cursor < offset {
		return cursor
	}
	if cursor >= offset+maxVisible {
		return cursor - maxVisible + 1
	}
	return offset
}
