package ui

import (
	"strings"

	"github.com/joshan-kana/vela/apps/tui/config"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Pointer coordinates are terminal cells. Ignore the persistent footer and
// inactive child controls so clicks cannot leak through overlays or editors.
func (m AppModel) handleMouse(event tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.quickRecovery != nil && !m.helpShow {
		return m, m.clickQuickRecovery(event)
	}
	if event.Button == tea.MouseButtonWheelUp || event.Button == tea.MouseButtonWheelDown {
		if event.Y < 0 || event.Y >= m.height-2 {
			return m, nil
		}
		direction := tea.KeyDown
		delta := 1
		if event.Button == tea.MouseButtonWheelUp {
			direction = tea.KeyUp
			delta = -1
		}
		cmds := make([]tea.Cmd, 0, 3)
		for range 3 {
			var cmd tea.Cmd
			if m.state == stateForm && !m.form.projectPickerOpen && !m.form.choiceOpen &&
				!m.form.dateOpen && !m.form.filepickerActive && !m.helpShow &&
				!m.paletteShow && !m.savedShow && !m.searchShow && m.quickRecovery == nil {
				m.form.scrollAt(event.X-2, event.Y, delta)
			} else {
				cmd = m.scrollWithPointer(direction)
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)
	}
	if event.Button != tea.MouseButtonLeft || event.Action != tea.MouseActionPress ||
		event.Y < 0 || event.Y >= m.height-2 || event.X < 2 || event.X >= m.width-2 {
		return m, nil
	}
	if m.paletteShow || m.savedShow || m.searchShow || m.helpShow {
		return m.clickGlobalOverlay(event.X, event.Y)
	}
	if m.state == stateDashboard && m.dashboard.actionMode {
		return m.clickDashboardAction(event.X-2, event.Y)
	}
	if m.state == stateIssues && m.issues.actionMode {
		return m.clickIssuesAction(event.X-2, event.Y)
	}
	if m.state == stateDetail && m.detail.mode == modeActionSelect {
		return m.clickDetailAction(event.X-2, event.Y)
	}
	if m.state == stateForm && (m.form.projectPickerOpen || m.form.choiceOpen || m.form.dateOpen) {
		return m.clickFormPicker(event.X, event.Y)
	}
	if m.state == stateDetail && (m.detail.mode == modeFieldList || m.detail.mode == modeFieldValue) {
		return m.clickFieldPicker(event.X, event.Y)
	}
	if m.state == stateIssues && m.issues.sortMode {
		m.issues.clickSortDialog(event.X-2, event.Y)
		return m, nil
	}
	if m.state == stateWelcome {
		return m.clickWelcome(event.X, event.Y)
	}
	if m.state == stateForm {
		return m.clickForm(event.X, event.Y)
	}
	if m.childOwnsKeyboard() || m.isAnyInputFocused() {
		return m, nil
	}
	x := event.X - 2
	switch m.state {
	case stateDashboard:
		return m.clickDashboard(x, event.Y)
	case stateDetail:
		return m.clickDetail(x, event.Y)
	case stateProjects:
		return m.clickTableList(event.X, event.Y, m.projects.View(), m.projects.table)
	case stateBoards:
		return m.clickTableList(event.X, event.Y, m.boards.View(), m.boards.table)
	case stateIssues:
		return m.clickTableList(event.X, event.Y, m.issues.View(), m.issues.table)
	case stateGitHub:
		if m.github.pull == nil || m.github.busy || m.github.confirm != "" || m.github.composer != reviewNoComposer || m.github.findActive {
			return m, nil
		}
		if pane, ok := m.github.pointerTab(x, event.Y, m.actionHint); ok {
			return m, m.github.showPane(pane)
		}
		return m.clickGitHubList(event.Y)
	}
	return m, nil
}

// The scroll wheel is independent of keyboard remappings. It uses the owner
// of the active input, never a fabricated shortcut that could be rebound to a
// different action, and cannot escape a modal into the view behind it.
func (m *AppModel) scrollWithPointer(direction tea.KeyType) tea.Cmd {
	step := 1
	if direction == tea.KeyUp {
		step = -1
	}
	move := func(cursor *int, count int) {
		*cursor = max(0, min(max(0, count-1), *cursor+step))
	}
	key := tea.KeyMsg{Type: direction}
	if m.helpShow {
		if direction == tea.KeyUp {
			m.helpScroll = max(0, m.helpScroll-1)
		} else {
			m.helpScroll = min(max(0, m.helpScrollMax()), m.helpScroll+1)
		}
		return nil
	}
	if m.quickRecovery != nil {
		m.scrollQuickRecovery(step)
		return nil
	}
	if m.paletteShow {
		move(&m.paletteCursor, len(m.paletteItems()))
		return nil
	}
	if m.savedShow {
		if !m.savedLoading && m.savedErr == nil {
			move(&m.savedCursor, len(m.filteredSavedSearches()))
		}
		return nil
	}
	if m.searchShow {
		if !m.searchLoading && m.searchErr == nil {
			move(&m.searchCursor, len(m.searchResults))
		}
		return nil
	}
	if m.state == stateDashboard && m.dashboard.actionMode {
		if m.dashboard.loadingText == "" {
			m.dashboard.moveActionCursor(step)
		}
		return nil
	}
	if m.state == stateIssues && m.issues.actionMode {
		if !m.issues.loading {
			m.issues.moveActionCursor(step)
		}
		return nil
	}
	if m.state == stateDetail && m.detail.mode == modeActionSelect {
		if !m.detail.loading {
			m.detail.moveActionCursor(step)
		}
		return nil
	}
	if m.state == stateForm {
		if m.form.errPopupShow || m.form.discardPrompt || m.form.confirmRetry {
			return nil
		}
		switch {
		case m.form.projectPickerOpen:
			move(&m.form.projectPickerCursor, len(m.form.filteredProjects()))
			return nil
		case m.form.choiceOpen:
			move(&m.form.choiceCursor, len(m.form.filteredChoiceOptions()))
			return nil
		case m.form.dateOpen:
			if step < 0 {
				m.form.applyCalendarAction("calendar.previousWeek")
			} else {
				m.form.applyCalendarAction("calendar.nextWeek")
			}
			return nil
		}
	}
	if m.state == stateDetail {
		if m.detail.errPopupShow || m.detail.commentRetryConfirm || m.detail.attachmentRecoveryConfirm {
			return nil
		}
		if m.detail.mode == modeTrackTime && m.detail.trackTypePickerOpen {
			move(&m.detail.trackTypePickerCursor, len(m.detail.filteredWorkTypes()))
			return nil
		}
		switch m.detail.mode {
		case modeFieldList:
			move(&m.detail.fieldCursor, len(m.detail.filteredProjectFields()))
			return nil
		case modeFieldValue:
			move(&m.detail.fieldValueCursor, len(m.detail.filteredEditValues()))
			return nil
		case modeLinkTypeSelect:
			move(&m.detail.linkTypeCursor, len(m.detail.filteredLinkTypes()))
			return nil
		case modeLinkIssueSearch:
			move(&m.detail.linkTargetCursor, len(m.detail.linkTargets))
			return nil
		}
	}
	if m.state == stateIssues && m.issues.sortMode {
		m.issues.sortMove(step)
		return nil
	}
	if m.state == stateIssues && m.issues.groupPickerOpen {
		move(&m.issues.groupPickerCursor, len(m.issues.groupChoices()))
		return nil
	}
	if m.state == stateIssues && m.issues.columnsOpen {
		move(&m.issues.columnsCursor, len(m.issues.filteredColumnNames()))
		return nil
	}
	if m.state == stateIssues && m.issues.schemaFilterOpen {
		if m.issues.schemaFilterStage != "loading" && m.issues.schemaFilterErr == nil {
			count := len(m.issues.filterChoices())
			if m.issues.schemaFilterStage == "values" {
				count = len(m.issues.filteredFieldValues())
			}
			move(&m.issues.schemaFilterCursor, count)
		}
		return nil
	}
	if m.state == stateWelcome {
		if m.welcome.selectingServer && !m.welcome.checking && !m.welcome.loggedIn && m.welcome.err == nil {
			move(&m.welcome.selectedServerIndex, len(m.welcome.servers)+1)
		}
		return nil
	}
	var cmd tea.Cmd
	switch m.state {
	case stateDashboard:
		m.dashboard, cmd = m.dashboard.Update(key)
	case stateProjects:
		m.projects, cmd = m.projects.Update(key)
	case stateBoards:
		m.boards, cmd = m.boards.Update(key)
	case stateIssues:
		m.issues, cmd = m.issues.Update(key)
	case stateDetail:
		m.detail, cmd = m.detail.Update(key)
	case stateForm:
		m.form, cmd = m.form.Update(key)
	case stateGitHub:
		m.github, cmd = m.github.update(key)
	case stateArticles, stateArticleDetail:
		m.articles, cmd = m.articles.Update(key, m.state == stateArticleDetail)
	}
	return cmd
}

// Action rows use the same popup geometry as the renderer. A first click
// selects a row; clicking the already selected row activates it.
func (m AppModel) clickDashboardAction(x, y int) (tea.Model, tea.Cmd) {
	if m.dashboard.loadingText != "" {
		return m, nil
	}
	menu := m.dashboard.actionMenu()
	rowStart := selectedPopupRowStart(menu.popup, m.dashboard.actionCursor, menu.first)
	count := min(len(m.dashboard.actionList())-menu.first, m.dashboard.actionPageSize())
	index, ok := modalRowAt(x, y, m.dashboard.width, m.dashboard.height,
		menu.popup, rowStart, menu.first, count)
	if !ok {
		return m, nil
	}
	if index != m.dashboard.actionCursor {
		m.dashboard.actionCursor = index
		return m, nil
	}
	return m, m.dashboard.runSelectedAction()
}

func (m AppModel) clickIssuesAction(x, y int) (tea.Model, tea.Cmd) {
	if m.issues.loading || m.issues.loadingText != "" {
		return m, nil
	}
	menu := m.issues.actionMenu()
	firstRow := selectedPopupRowStart(menu.popup, m.issues.actionCursor, menu.first)
	index, ok := modalRowAt(x, y, m.issues.width, m.issues.height, menu.popup, firstRow, menu.first, menu.count)
	if !ok {
		return m, nil
	}
	if index != m.issues.actionCursor {
		m.issues.actionCursor = index
		m.issues.actionScroll = quickActionStart(index, menu.first, len(m.issues.actionList()), m.issues.height)
		return m, nil
	}
	return m, m.issues.runSelectedAction()
}

func (m AppModel) clickDetailAction(x, y int) (tea.Model, tea.Cmd) {
	if m.detail.loading {
		return m, nil
	}
	menu := m.detail.actionMenu()
	row := selectedPopupRowStart(menu.popup, m.detail.actionCursor, menu.first)
	index, ok := modalRowAt(x, y, m.detail.width, m.detail.height, menu.popup, row, menu.first, menu.count)
	if !ok {
		return m, nil
	}
	if index != m.detail.actionCursor {
		m.detail.actionCursor = index
		m.detail.actionScroll = quickActionStart(index, menu.first, len(m.detailActionList())+1, m.detail.height)
		return m, nil
	}
	var actions []config.ActionConfig
	if m.detail.cfg != nil {
		actions = m.detail.cfg.GetActions(m.detail.issueProjectCode())
	}
	next, cmd := m.detail.runSelectedIssueAction(actions, m.client)
	m.detail = next
	return m, cmd
}

func (m AppModel) detailActionList() []config.ActionConfig {
	if m.detail.cfg == nil {
		return nil
	}
	return m.detail.cfg.GetActions(m.detail.issueProjectCode())
}

// The welcome screen is a complete terminal surface rather than a child frame.
// Match its visible controls before changing focus or submitting credentials.
func (m AppModel) clickWelcome(x, y int) (tea.Model, tea.Cmd) {
	w := &m.welcome
	if w.checking || w.loggedIn {
		return m, nil
	}
	lines := strings.Split(stripAnsi(w.View()), "\n")
	if y < 0 || y >= len(lines) {
		return m, nil
	}
	if w.err != nil {
		w.err = nil
		return m, nil
	}
	if w.selectingServer {
		start, visible := w.serverChoiceWindow()
		row := 0
		for i, line := range lines {
			marker := "🌐 "
			if strings.Contains(line, "➕ Connect to another YouTrack") {
				marker = "➕ "
			}
			at := strings.Index(line, marker)
			if at < 0 || row >= visible {
				continue
			}
			if i == y && x >= ansi.StringWidth(line[:at])-2 && x < m.width-2 {
				selected := start + row
				if selected != w.selectedServerIndex {
					w.selectedServerIndex = selected
					return m, nil
				}
				wUpdated, cmd := w.Update(tea.KeyMsg{Type: tea.KeyEnter})
				m.welcome = wUpdated
				return m, cmd
			}
			row++
		}
		return m, nil
	}
	line := lines[y]
	clicked := func(label string) bool {
		index := strings.Index(line, label)
		if index < 0 {
			return false
		}
		start := ansi.StringWidth(line[:index])
		return x >= start && x < start+ansi.StringWidth(label)
	}
	switch {
	case strings.Contains(line, "Base URL:") && x >= ansi.StringWidth(line[:strings.Index(line, "Base URL:")]):
		w.focusIndex = 0
		w.tokenInput.Blur()
		w.urlInput.Focus()
	case strings.Contains(line, "API Token:") && x >= ansi.StringWidth(line[:strings.Index(line, "API Token:")]):
		w.focusIndex = 1
		w.urlInput.Blur()
		w.tokenInput.Focus()
	case clicked("[Enter] Login") || clicked("[Enter] Save & Login"):
		updated, cmd := w.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m.welcome = updated
		return m, cmd
	}
	return m, nil
}

// The dashboard uses the same three sections and row offsets in both its
// compact and wide renders. Selecting a new row previews it; clicking the
// selected row again follows it, without executing a write.
func matchesVisibleLabel(line, label string) bool {
	if !strings.HasPrefix(line, label) {
		return false
	}
	return len(line) == len(label) || line[len(label)] == ' ' || line[len(label)] == '\t'
}

func (m AppModel) clickDashboard(x, y int) (tea.Model, tea.Cmd) {
	if m.dashboard.actionMode {
		return m, nil
	}
	panels := []activePanel{panelIssues, panelSaved, panelProjects}
	from, to := 0, m.dashboard.width
	if m.dashboard.width >= 100 {
		availableWidth := max(20, m.dashboard.width-6)
		navWidth := min(23, max(15, availableWidth/5))
		if x < navWidth {
			if y >= 6 && y <= 8 {
				m.dashboard.active = panels[y-6]
			}
			if y == 10 {
				return m, m.performAction("dashboard.articles")
			}
			if y == 11 {
				return m, m.performAction("dashboard.boards")
			}
			return m, nil
		}
		from = navWidth + 2
		if x < from {
			return m, nil
		}
		mainWidth := max(20, availableWidth-navWidth-3)
		if mainWidth >= 75 {
			to = from + max(33, (mainWidth*57)/100)
		}
	} else {
		if y == 3 {
			at := 0
			for _, panel := range panels {
				label := m.dashboard.panelLabel(panel)
				if panel == m.dashboard.active {
					label = "[" + label + "]"
				}
				end := at + ansi.StringWidth(label)
				if x >= at && x < end {
					m.dashboard.active = panel
					return m, nil
				}
				at = end + 2
			}
			return m, nil
		}
		if y == 4 {
			if x < 10 {
				return m, m.performAction("dashboard.articles")
			}
			if x >= 13 && x < 25 {
				return m, m.performAction("dashboard.boards")
			}
			return m, nil
		}
	}
	if x >= to {
		return m, nil
	}
	rendered := strings.Split(m.dashboard.View(), "\n")
	if y < 0 || y >= len(rendered) {
		return m, nil
	}
	line := strings.TrimSpace(stripAnsi(ansi.Cut(rendered[y], from, to)))
	line = strings.TrimSpace(strings.TrimPrefix(line, "▸"))
	var cursor *int
	var labels []string
	var offset int
	switch m.dashboard.active {
	case panelIssues:
		cursor, offset = &m.dashboard.issueCursor, m.dashboard.issueScrollOffset
		for _, issue := range m.dashboard.issues {
			labels = append(labels, issue.IDReadable)
		}
	case panelSaved:
		cursor, offset = &m.dashboard.savedCursor, m.dashboard.savedScrollOffset
		for _, search := range m.dashboard.searches {
			labels = append(labels, search.Name)
		}
	case panelProjects:
		cursor, offset = &m.dashboard.projectCursor, m.dashboard.projectScrollOffset
		for _, project := range m.dashboard.projects {
			labels = append(labels, project.ShortName)
		}
	}
	if cursor == nil || line == "" {
		return m, nil
	}
	found := -1
	for i := offset; i < len(labels) && i < offset+max(1, m.dashboard.height-6); i++ {
		label := labels[i]
		if label == "" {
			continue
		}
		displayed := truncateString(label, max(10, to-from-4))
		if matchesVisibleLabel(line, label) || strings.HasPrefix(line, displayed) && len(displayed) < len(label) {
			if found != -1 {
				return m, nil
			}
			found = i
		}
	}
	if found < 0 {
		return m, nil
	}
	if found != *cursor {
		*cursor = found
		m.dashboard.updateScrollOffsets()
		return m, nil
	}
	var cmd tea.Cmd
	m.dashboard, cmd = m.dashboard.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return m, cmd
}

func (m githubModel) pointerTab(x, y int, hint func(string) string) (reviewPane, bool) {
	short := []string{"Info", "Files", "Commits", "Threads", "CI", "Talk", "Draft"}
	ids := []string{"github.overview", "github.files", "github.commits", "github.threads", "github.checks", "github.conversation", "github.draft"}
	first := 0
	last := len(ids)
	if m.width-5 < 95 {
		if y != 2 && y != 3 {
			return 0, false
		}
		if y == 2 {
			last = 3
		} else {
			first = 3
		}
	} else if y != 2 {
		return 0, false
	}
	at := 0
	for i := first; i < last; i++ {
		name := reviewPaneNames[i]
		if m.width-5 < 70 {
			name = short[i]
		}
		label := hint(ids[i]) + " " + name
		if reviewPane(i) == m.pane {
			label = "[" + label + "]"
		}
		end := at + ansi.StringWidth(label)
		if x >= at && x < end {
			return reviewPane(i), true
		}
		at = end + 2
	}
	return 0, false
}

// The content viewport follows the same header, error and selection budgets
// as githubModel.view. Only visible records can be chosen by pointer.
func (m AppModel) clickGitHubList(y int) (tea.Model, tea.Cmd) {
	g := &m.github
	if g.inThread || g.pane == reviewOverview || g.pane == reviewConversation {
		return m, nil
	}
	header := 4
	if g.width-5 < 95 {
		header++
	}
	if g.err != nil {
		header++
	}
	if g.authErr != nil {
		header++
	}
	if g.busy || g.uncertain != "" {
		header++
	}
	if g.status != "" {
		header++
	}
	if g.pane == reviewDraft && g.draft.HeadSHA != "" && g.pull != nil && g.draft.HeadSHA != g.pull.Head.SHA && len(g.draft.Pending) > 0 {
		header++
	}
	if g.loading != "" {
		header++
	}
	if g.findActive || (g.filterQuery != "" && !g.inDiff && !g.inThread) {
		header++
	}
	available := max(1, max(3, g.height)-header-1)
	count := g.paneCount()
	selected := g.selected
	if g.inDiff && g.pane == reviewFiles {
		count = 2 + len(g.diff)
		selected += 2
	}
	if count == 0 || y < header || y >= header+available {
		return m, nil
	}
	scroll := g.scroll
	if selected >= 0 {
		scroll = max(0, selected-available+1)
	}
	scroll = min(scroll, max(0, count-available))
	position := scroll + y - header
	if position < 0 || position >= count {
		return m, nil
	}
	if g.inDiff {
		if position < 2 {
			return m, nil
		}
		position -= 2
	}
	if position != g.selected {
		g.selected = position
		return m, nil
	}
	var cmd tea.Cmd
	m.github, cmd = m.github.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	return m, cmd
}

// A click targets an actual rendered row, not an inferred table offset.
// Using visible text avoids moving a cursor to a hidden record when scrolling,
// filtering, grouping, or resizing changed the table's viewport.
func visibleTableRow(model table.Model, view string, y int) (int, bool) {
	rows := strings.Split(view, "\n")
	if y < 0 || y >= len(rows) || len(model.Columns()) == 0 {
		return 0, false
	}
	line := strings.TrimSpace(stripAnsi(rows[y]))
	if line == "" {
		return 0, false
	}
	matched := -1
	for index, row := range model.Rows() {
		if len(row) == 0 || strings.TrimSpace(row[0]) == "" {
			continue
		}
		label := strings.TrimSpace(row[0])
		// Avoid interpreting a prefix of another ID as a matching row.
		if matchesVisibleLabel(line, label) {
			if matched >= 0 {
				return 0, false
			}
			matched = index
		}
	}
	return matched, matched >= 0
}

func (m AppModel) clickTableList(x, y int, view string, model table.Model) (tea.Model, tea.Cmd) {
	if x >= model.Width()+2 || y < 0 {
		return m, nil
	}
	row, ok := visibleTableRow(model, view, y)
	if !ok {
		return m, nil
	}
	switch m.state {
	case stateProjects:
		if row == m.projects.table.Cursor() {
			return m, m.projectsEnter()
		}
		m.projects.table.SetCursor(row)
	case stateBoards:
		if row == m.boards.table.Cursor() {
			return m, m.boardsEnter()
		}
		m.boards.table.SetCursor(row)
	case stateIssues:
		if row == m.issues.table.Cursor() {
			return m, m.issuesEnter()
		}
		m.issues.table.SetCursor(row)
	}
	return m, nil
}

func (m *AppModel) projectsEnter() tea.Cmd {
	var cmd tea.Cmd
	m.projects, cmd = m.projects.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return cmd
}
func (m *AppModel) boardsEnter() tea.Cmd {
	var cmd tea.Cmd
	m.boards, cmd = m.boards.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return cmd
}
func (m *AppModel) issuesEnter() tea.Cmd {
	var cmd tea.Cmd
	m.issues, cmd = m.issues.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return cmd
}
