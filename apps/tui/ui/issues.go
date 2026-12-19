package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type projectCache struct {
	issues    []ytcli.Issue
	skip      int
	loadedAll bool
}

type issueField struct {
	title string
	width int
	value func(ytcli.Issue) string
}

type issuesModel struct {
	client              *ytcli.Client
	cfg                 *config.Config
	projectCode         string // empty if general search
	query               string
	workQueries         []string
	workMode            bool
	agileID             string
	sprintID            string
	boardName           string
	sprintName          string
	issues              []ytcli.Issue
	table               table.Model
	searchInput         textinput.Model
	searchMode          bool
	loading             bool
	loadingPage         bool
	pageErr             error
	generation          uint64
	err                 error
	spinner             spinner.Model
	width               int
	height              int
	skip                int
	pageSize            int
	maxIssues           int
	loadedAll           bool
	cache               map[string]projectCache
	fields              []issueField
	visibleFields       []issueField
	visibleIssueIDs     []string
	rowGroups           []string
	groupBy             string
	groupCollapsed      map[string]bool
	groupPickerOpen     bool
	groupPickerCursor   int
	groupPicker         textinput.Model
	lastSelectedIssueID string
	sortMode            bool
	sortActiveSection   int // 0: Column list, 1: Direction list
	sortColCursor       int
	sortDirCursor       int
	tempSortCol         string
	tempSortDir         string
	actionMode          bool
	actionCursor        int
	actionScroll        int
	loadingText         string
	columnsOpen         bool
	columnsSelected     map[string]bool
	columnsFilter       textinput.Model
	columnsCursor       int
	schemaFilterOpen    bool
	schemaFilterRequest uint64
	schemaFilterProject string
	schemaFilterStage   string
	schemaFilterInput   textinput.Model
	schemaFilterFields  []ytcli.ChoiceField
	schemaFilterField   ytcli.ChoiceField
	schemaFilterCursor  int
	schemaFilterChosen  map[string]bool
	schemaFilterErr     error
	baseQuery           string
	appliedFilters      []issueFilter
	viewStates          map[string]issueViewState
}

func newIssuesModel(client *ytcli.Client, cfg *config.Config) issuesModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))

	pageSize := config.DefaultPageSize
	maxIssues := config.DefaultMaxIssues
	var fieldNames []string

	if cfg != nil {
		pageSize = cfg.PageSize
		maxIssues = cfg.MaxIssues
		fieldNames = cfg.Fields
	}

	if len(fieldNames) == 0 {
		fieldNames = config.DefaultFields
	}

	var fields []issueField
	var columns []table.Column

	for _, name := range fieldNames {
		field := issueColumn(name)
		fields = append(fields, field)
		columns = append(columns, table.Column{Title: field.title, Width: field.width})
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
	)

	ts := table.DefaultStyles()
	ts.Header = ts.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(ColorOverlay)).
		BorderBottom(true).
		Bold(true)
	ts.Selected = ts.Selected.
		Foreground(lipgloss.Color(ColorBg)).
		Background(lipgloss.Color(ColorCyan)).
		Bold(true)
	t.SetStyles(ts)

	ti := textinput.New()
	ti.Placeholder = "Filter by ID or summary..."
	ti.Prompt = " 🔍 / "
	ti.Focus()

	m := issuesModel{
		client:      client,
		cfg:         cfg,
		table:       t,
		searchInput: ti,
		loading:     true,
		spinner:     s,
		pageSize:    pageSize,
		maxIssues:   maxIssues,
		skip:        0,
		cache:       make(map[string]projectCache),
		fields:      fields,
	}
	m.updateTableColumns()
	return m
}

type issuesDataMsg struct {
	projectCode string
	query       string
	skip        int
	generation  uint64
	issues      []ytcli.Issue
	allLoaded   bool
	workQueries []string
	err         error
}

func (m *issuesModel) cacheKey() string {
	// A cached page belongs to its exact server query and, for sprint pages,
	// the selected agile and sprint. Project alone cannot identify a view.
	if m.agileID != "" && m.sprintID != "" {
		return "sprint:" + issueViewKey(m.agileID, m.sprintID)
	}
	if m.workMode {
		return "work:" + issueViewKey(strings.Join(m.workQueries, "\x00"), m.query)
	}
	return "issues:" + issueViewKey(m.projectCode, m.query)
}

func (m issuesModel) loadIssuesCmd() tea.Cmd {
	client := m.client.Snapshot()
	if m.sprintID != "" && m.agileID != "" {
		agileID := m.agileID
		sprintID := m.sprintID
		query := m.query
		generation := m.generation
		return func() tea.Msg {
			issues, err := client.ListSprintIssues(agileID, sprintID)
			return issuesDataMsg{
				projectCode: "",
				query:       query,
				generation:  generation,
				skip:        0,
				issues:      issues,
				err:         err,
			}
		}
	}

	if m.workMode {
		baseQueries := append([]string(nil), m.workQueries...)
		filters := append([]issueFilter(nil), m.appliedFilters...)
		query, generation, limit, pageSize := m.query, m.generation, m.maxIssues, m.pageSize
		cfg := m.cfg
		return func() tea.Msg {
			if len(baseQueries) == 0 {
				views, err := client.ListSavedSearches()
				if err != nil && (cfg == nil || cfg.MyWorkQueries[client.AccountStorageKey()] == "") {
					return issuesDataMsg{query: query, generation: generation, err: fmt.Errorf("discover My Work searches: %w", err)}
				}
				baseQueries, _ = selectWorkQueries(cfg, client.AccountStorageKey(), views)
			}
			queries := make([]string, len(baseQueries))
			for i, base := range baseQueries {
				queries[i] = queryWithFilters(base, filters)
			}
			issues, err := fetchWorkIssues(client, queries, limit, pageSize)
			return issuesDataMsg{query: query, generation: generation, issues: issues, err: err, allLoaded: true, workQueries: baseQueries}
		}
	}
	projectCode := m.projectCode
	query := m.query
	skip := m.skip
	pageSize := m.pageSize
	generation := m.generation

	return func() tea.Msg {
		issues, err := client.ListIssueSummaries(projectCode, query, pageSize, skip)
		return issuesDataMsg{
			projectCode: projectCode,
			query:       query,
			skip:        skip,
			generation:  generation,
			issues:      issues,
			err:         err,
		}
	}
}

func (m *issuesModel) isVisible(issue ytcli.Issue) bool {
	if m.cfg == nil {
		return true
	}
	state := issue.State()
	// Check if state is in CustomStates
	inCustomStates := false
	projectCode := ""
	if issue.Project != nil {
		projectCode = issue.Project.ShortName
		if projectCode == "" {
			projectCode = issue.Project.ID
		}
	}
	if projectCode == "" {
		projectCode = m.effectiveProjectCode()
	}
	for _, cs := range m.cfg.GetCustomStates(projectCode) {
		if strings.EqualFold(cs, state) {
			inCustomStates = true
			break
		}
	}
	if inCustomStates {
		// Must be in FilteredStates
		found := false
		for _, fs := range m.cfg.GetFilteredStates(projectCode) {
			if strings.EqualFold(fs, state) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	priority := issue.Priority()
	// Check if priority is in CustomPriorities
	inCustomPriorities := false
	for _, cp := range m.cfg.GetCustomPriorities(projectCode) {
		if strings.EqualFold(cp, priority) {
			inCustomPriorities = true
			break
		}
	}
	if inCustomPriorities {
		// Must be in FilteredPriorities
		found := false
		for _, fp := range m.cfg.GetFilteredPriorities(projectCode) {
			if strings.EqualFold(fp, priority) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	return true
}

func compareIDs(idA, idB string) int {
	partsA := strings.SplitN(idA, "-", 2)
	partsB := strings.SplitN(idB, "-", 2)
	if len(partsA) == 2 && len(partsB) == 2 {
		if partsA[0] != partsB[0] {
			return strings.Compare(partsA[0], partsB[0])
		}
		var numA, numB int
		_, errA := fmt.Sscan(partsA[1], &numA)
		_, errB := fmt.Sscan(partsB[1], &numB)
		if errA == nil && errB == nil {
			if numA < numB {
				return -1
			}
			if numA > numB {
				return 1
			}
			return 0
		}
	}
	return strings.Compare(idA, idB)
}

func priorityIndex(p string, priorities []string) int {
	for i, pr := range priorities {
		if strings.EqualFold(pr, p) {
			return i
		}
	}
	return -1
}

func stateIndex(s string, states []string) int {
	for i, st := range states {
		if strings.EqualFold(st, s) {
			return i
		}
	}
	return -1
}

func (m *issuesModel) compareIssues(a, b ytcli.Issue, fieldTitle string) int {
	var valA, valB string
	var valueFn func(ytcli.Issue) string
	for _, f := range m.fields {
		if strings.EqualFold(f.title, fieldTitle) {
			valueFn = f.value
			break
		}
	}
	if valueFn == nil {
		return 0
	}
	valA = valueFn(a)
	valB = valueFn(b)

	titleLower := strings.ToLower(fieldTitle)
	if titleLower == "id" {
		return compareIDs(valA, valB)
	}

	if titleLower == "priority" && m.cfg != nil {
		projectCode := ""
		if a.Project != nil {
			projectCode = a.Project.ShortName
			if projectCode == "" {
				projectCode = a.Project.ID
			}
		}
		if projectCode == "" {
			projectCode = m.effectiveProjectCode()
		}
		priorities := m.cfg.GetCustomPriorities(projectCode)
		idxA := priorityIndex(valA, priorities)
		idxB := priorityIndex(valB, priorities)
		if idxA != -1 && idxB != -1 {
			if idxA < idxB {
				return -1
			}
			if idxA > idxB {
				return 1
			}
			return 0
		}
	}

	if titleLower == "state" && m.cfg != nil {
		projectCode := ""
		if a.Project != nil {
			projectCode = a.Project.ShortName
			if projectCode == "" {
				projectCode = a.Project.ID
			}
		}
		if projectCode == "" {
			projectCode = m.effectiveProjectCode()
		}
		states := m.cfg.GetCustomStates(projectCode)
		idxA := stateIndex(valA, states)
		idxB := stateIndex(valB, states)
		if idxA != -1 && idxB != -1 {
			if idxA < idxB {
				return -1
			}
			if idxA > idxB {
				return 1
			}
			return 0
		}
	}

	// Default case-insensitive string comparison
	return strings.Compare(strings.ToLower(valA), strings.ToLower(valB))
}

func (m *issuesModel) sortIssues() {
	if m.cfg == nil || m.cfg.SortColumn == "" {
		return
	}
	sort.SliceStable(m.issues, func(i, j int) bool {
		cmp := m.compareIssues(m.issues[i], m.issues[j], m.cfg.SortColumn)
		if strings.EqualFold(m.cfg.SortDirection, "desc") {
			return cmp > 0
		}
		return cmp < 0
	})
}

// Default columns adapt to the loaded server fields and the list's project
// scope. Explicitly selected columns remain in their saved order.
func (m *issuesModel) useContextualDefaultFields() {
	if len(m.issues) == 0 {
		return
	}
	if !m.cfg.AutoIssueFields() {
		return
	}
	projects := map[string]bool{}
	hasState, hasPriority, hasAssignee := false, false, false
	for _, issue := range m.issues {
		if issue.Project != nil {
			code := issue.Project.ShortName
			if code == "" {
				code = issue.Project.ID
			}
			if code != "" {
				projects[code] = true
			}
		}
		hasState = hasState || issue.State() != ""
		hasPriority = hasPriority || issue.Priority() != ""
		hasAssignee = hasAssignee || issue.HasCustomField("Assignee")
	}
	names := []string{"ID", "Summary"}
	if m.projectCode == "" && len(projects) > 1 {
		names = append(names, "Project")
	}
	if hasState {
		names = append(names, "State")
	}
	if hasPriority {
		names = append(names, "Priority")
	}
	if hasAssignee {
		names = append(names, "Assignee")
	}
	names = append(names, "Updated")
	if len(m.fields) == len(names) {
		same := true
		for i, field := range m.fields {
			if field.title != names[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	m.fields = nil
	for _, name := range names {
		m.fields = append(m.fields, issueColumn(name))
	}
	m.updateTableColumns()
}

func (m *issuesModel) updateTableColumns() {
	budget := m.width - 8
	if budget < 24 {
		budget = 24
	}
	m.visibleFields = nil
	// Keep identity and purpose visible before optional metadata. At compact
	// widths a fixed-width Summary column would otherwise disappear entirely.
	if budget < 60 {
		var idField, summaryField *issueField
		for _, current := range m.fields {
			field := current
			switch {
			case strings.EqualFold(field.title, "ID"):
				idField = &field
			case strings.EqualFold(field.title, "Summary"):
				summaryField = &field
			}
		}
		if idField != nil && summaryField != nil {
			idField.width = min(12, max(8, (budget-4)/3))
			summaryField.width = max(8, budget-idField.width-4)
			m.visibleFields = []issueField{*idField, *summaryField}
		}
	}
	used := 0
	if len(m.visibleFields) == 0 {
		for _, field := range m.fields {
			width := field.width
			if strings.EqualFold(field.title, "Summary") {
				width = 36
				if m.width >= 75 && m.width < 100 {
					for _, candidate := range m.fields {
						if strings.EqualFold(candidate.title, "State") {
							width = 30
							break
						}
					}
				}
			}
			if strings.EqualFold(field.title, "Assignee") {
				width = 16
			}
			if width+used+2 > budget {
				if len(m.visibleFields) == 0 {
					width = max(8, budget-2)
				} else {
					continue
				}
			}
			field.width = width
			used += width + 2
			m.visibleFields = append(m.visibleFields, field)
		}
	}
	if len(m.visibleFields) == 2 && used == 0 {
		used = m.visibleFields[0].width + m.visibleFields[1].width + 4
	}
	remaining := budget - used
	for i := range m.visibleFields {
		field := &m.visibleFields[i]
		if strings.EqualFold(field.title, "Summary") && remaining > 0 {
			extra := min(remaining, max(0, 55-field.width))
			field.width += extra
			remaining -= extra
		}
	}
	var columns []table.Column
	for _, f := range m.visibleFields {
		title := f.title
		if m.cfg != nil && strings.EqualFold(f.title, m.cfg.SortColumn) {
			if strings.EqualFold(m.cfg.SortDirection, "desc") {
				title += " ▼"
			} else {
				title += " ▲"
			}
		}
		columns = append(columns, table.Column{Title: title, Width: f.width})
	}
	// Bubbles renders existing rows immediately in SetColumns. Clear the old
	// rows first so a narrower layout cannot index a removed column.
	m.table.SetRows(nil)
	m.table.SetColumns(columns)
	m.table.SetWidth(budget)
}

func (m *issuesModel) updateTableRows() {
	m.useContextualDefaultFields()
	m.sortIssues()
	var visible []ytcli.Issue
	filterPhrase := m.searchInput.Value()
	for _, issue := range m.issues {
		if m.isVisible(issue) {
			if _, matched := fuzzyScore(filterPhrase, issue.IDReadable+" "+issue.Summary); matched {
				visible = append(visible, issue)
			}
		}
	}
	if m.groupBy != "" {
		rows, ids, groups := m.groupedRows(visible)
		m.visibleIssueIDs = ids
		m.rowGroups = groups
		m.table.SetRows(rows)
		return
	}
	rows := make([]table.Row, 0, len(visible))
	m.visibleIssueIDs = make([]string, 0, len(visible))
	m.rowGroups = nil
	for _, issue := range visible {
		row := table.Row{}
		for _, field := range m.visibleFields {
			row = append(row, terminalLine(field.value(issue)))
		}
		rows = append(rows, row)
		m.visibleIssueIDs = append(m.visibleIssueIDs, issue.IDReadable)
	}
	m.table.SetRows(rows)
}

func (m *issuesModel) updateTableHeight() {
	tableHeight := m.height - 6
	if m.err != nil {
		tableHeight--
	}
	if m.searchMode {
		tableHeight = m.height - 10
	}
	if tableHeight < 1 {
		tableHeight = 1
	}
	m.table.SetHeight(tableHeight)
}

func (m *issuesModel) invalidateCache(projectCode string) {
	delete(m.cache, projectCode)
}

func (m *issuesModel) restoreCursor() {
	if m.lastSelectedIssueID != "" {
		for i, id := range m.visibleIssueIDs {
			if id == m.lastSelectedIssueID {
				m.table.SetCursor(i)
				return
			}
		}
	}
	if len(m.table.Rows()) > 0 {
		m.table.SetCursor(0)
	}
}

func (m *issuesModel) currentViewData() string {
	if m.projectCode != "" {
		return m.projectCode
	}
	if strings.HasPrefix(m.query, "sprint:") {
		return m.query
	}
	if m.query != "" {
		return "query:" + m.query
	}
	return ""
}

func (m *issuesModel) effectiveProjectCode() string {
	if m.projectCode != "" {
		return m.projectCode
	}
	if len(m.issues) == 0 {
		return ""
	}
	var singleProject string
	for _, issue := range m.issues {
		if issue.Project != nil {
			code := issue.Project.ShortName
			if code == "" {
				code = issue.Project.ID
			}
			if code != "" {
				if singleProject == "" {
					singleProject = code
				} else if singleProject != code {
					return ""
				}
			}
		}
	}
	return singleProject
}

func (m *issuesModel) selectedIssueProjectCode() string {
	cursor := m.table.Cursor()
	if cursor >= 0 && cursor < len(m.visibleIssueIDs) {
		selectedID := m.visibleIssueIDs[cursor]
		for _, issue := range m.issues {
			if issue.IDReadable == selectedID && issue.Project != nil {
				code := issue.Project.ShortName
				if code == "" {
					code = issue.Project.ID
				}
				return code
			}
		}
	}
	return m.effectiveProjectCode()
}

func (m *issuesModel) moveActionCursor(delta int) {
	m.actionCursor = quickActionMove(m.actionCursor, delta, len(m.actionList()))
	m.actionScroll = quickActionStart(m.actionCursor, m.actionScroll, len(m.actionList()), m.height)
}

func (m issuesModel) actionMenu() quickActionMenu {
	return renderQuickActionMenu(m.actionList(), m.actionCursor, m.actionScroll, m.width, m.height, m.cfg, false)
}

func (m *issuesModel) runSelectedAction() tea.Cmd {
	actions := m.actionList()
	if m.actionCursor < 0 || m.actionCursor >= len(actions) {
		return nil
	}
	return m.runAction(actions[m.actionCursor])
}

func (m *issuesModel) runAction(action config.ActionConfig) tea.Cmd {
	if m.client == nil || m.cfg == nil || m.loading || len(m.visibleIssueIDs) == 0 {
		return nil
	}
	if err := config.ValidateActionShortcutConflicts(m.cfg.Actions, m.cfg.Keybindings); err != nil {
		m.err = err
		m.actionMode = false
		return nil
	}
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(m.visibleIssueIDs) || m.visibleIssueIDs[cursor] == "" {
		return nil
	}
	issueID := m.visibleIssueIDs[cursor]
	m.loading = true
	m.loadingText = "Running action..."
	client := m.client.Snapshot()
	return func() tea.Msg {
		err := executeAction(client, issueID, action)
		return actionFinishedMsg{generation: m.generation, err: err}
	}
}

func (m *issuesModel) actionList() []config.ActionConfig {
	if m.cfg == nil {
		return nil
	}
	return m.cfg.GetActions(m.selectedIssueProjectCode())
}

func (m *issuesModel) initProject(projectCode string, isBack bool) tea.Cmd {
	return m.initContext(projectCode, "", isBack)
}

func (m *issuesModel) initContext(projectCode string, query string, isBack bool) tea.Cmd {
	return m.initContextWithQueries(projectCode, query, nil, isBack)
}

func (m *issuesModel) initMyWork(queries []string, isBack bool) tea.Cmd {
	return m.initContextWithQueries("", "my-work", queries, isBack)
}

func (m *issuesModel) initContextWithQueries(projectCode, query string, queries []string, isBack bool) tea.Cmd {
	m.generation++
	m.loadingPage = false
	m.pageErr = nil
	if m.projectCode != "" || m.baseQuery != "" {
		m.rememberViewState()
	}
	m.projectCode = projectCode
	m.workQueries = append([]string(nil), queries...)
	m.workMode = query == "my-work"
	m.baseQuery = query
	m.query = query
	if isBack && m.restoreViewState(projectCode, query) {
		// The list retains its local find, selected item, and server filters.
	} else {
		m.appliedFilters = nil
		m.searchInput.SetValue("")
		m.searchMode = false
		m.lastSelectedIssueID = ""
		m.groupBy = ""
		m.groupCollapsed = nil
	}

	m.query = m.fullIssueQuery()
	m.agileID = ""
	m.sprintID = ""
	m.boardName = ""
	m.sprintName = ""

	if strings.HasPrefix(query, "sprint:") {
		parts := strings.SplitN(query, ":", 5)
		if len(parts) >= 5 {
			m.agileID = parts[1]
			m.sprintID = parts[2]
			m.boardName = parts[3]
			m.sprintName = parts[4]
		}
	}

	key := m.cacheKey()
	if cache, exists := m.cache[key]; exists {
		m.issues = cache.issues
		m.skip = cache.skip
		m.loadedAll = cache.loadedAll
		m.loading = false
		m.err = nil

		m.updateTableRows()
		if isBack {
			m.restoreCursor()
		} else {
			if len(m.table.Rows()) > 0 {
				m.table.SetCursor(0)
			}
		}
		// Cached rows are immediately interactive; load more near the bottom.
		return nil
	}

	m.issues = nil
	m.skip = 0
	m.loadedAll = false
	m.loadingPage = false
	m.pageErr = nil
	m.loading = true
	m.err = nil
	return m.loadIssuesCmd()
}

func (m issuesModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadIssuesCmd())
}

func (m issuesModel) Update(msg tea.Msg) (issuesModel, tea.Cmd) {
	m.updateTableHeight()
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case issuesDataMsg:
		if msg.generation != m.generation || msg.projectCode != m.projectCode || msg.query != m.query {
			return m, nil
		}
		m.loading = false
		m.loadingPage = false
		if msg.err != nil {
			if len(m.issues) > 0 {
				m.pageErr = msg.err
			} else {
				m.err = msg.err
			}
			return m, nil
		}
		m.err = nil
		m.pageErr = nil
		if m.workMode && len(msg.workQueries) > 0 {
			m.workQueries = append([]string(nil), msg.workQueries...)
		}
		if msg.skip == 0 {
			m.issues = msg.issues
		} else {
			m.issues = append(m.issues, msg.issues...)
		}
		m.skip = msg.skip + len(msg.issues)
		m.loadedAll = msg.allLoaded || len(msg.issues) < m.pageSize || (m.maxIssues > 0 && len(m.issues) >= m.maxIssues)
		m.cache[m.cacheKey()] = projectCache{issues: m.issues, skip: m.skip, loadedAll: m.loadedAll}
		m.updateTableRows()
		if msg.skip == 0 {
			m.restoreCursor()
		}
		return m, nil

	case issueFilterFieldsMsg:
		if !m.schemaFilterOpen || m.schemaFilterProject != msg.Project ||
			m.schemaFilterRequest != msg.Request {
			return m, nil
		}
		m.schemaFilterErr = msg.Err
		if msg.Err != nil {
			m.schemaFilterStage = "error"
		} else {
			m.schemaFilterFields = msg.Fields
			m.schemaFilterStage = "fields"
		}
		return m, nil
	case actionFinishedMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loading = false
		m.loadingText = ""
		m.actionMode = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		// Refresh issues list
		m.loading = true
		m.err = nil
		m.generation++
		m.loadingPage = false
		m.pageErr = nil
		m.skip = 0
		m.loadedAll = false
		m.issues = nil
		delete(m.cache, m.cacheKey())
		return m, m.loadIssuesCmd()

	case tea.KeyMsg:
		if m.loading && m.actionMode {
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
				for _, action := range m.actionList() {
					if msg.String() == action.Shortcut {
						return m, m.runAction(action)
					}
				}
			}
			return m, nil
		}

		if m.groupPickerOpen {
			return m, m.updateGroupPicker(msg)
		}
		if m.schemaFilterOpen {
			return m, m.updateSchemaFilter(msg)
		}
		if m.columnsOpen {
			return m, m.updateColumnPicker(msg)
		}
		if m.sortMode {
			return m.updateSortDialog(msg)
		}

		if m.searchMode {
			switch msg.String() {
			case "enter", "esc":
				m.searchMode = false
				m.searchInput.Blur()
				m.updateTableHeight()
				return m, nil
			}
			oldValue := m.searchInput.Value()
			m.searchInput, cmd = m.searchInput.Update(msg)
			if m.searchInput.Value() != oldValue {
				m.updateTableRows()
				m.table.SetCursor(0)
			}
			return m, cmd
		}

		if m.loading {
			return m, nil
		}

		switch msg.String() {
		case " ":
			return m.performIssueAction("issues.actions")
		case "esc", "backspace":
			return m, func() tea.Msg {
				return popStateMsg{}
			}
		case "/":
			return m.performIssueAction("issues.find")
		case "f":
			return m.performIssueAction("issues.favourite")
		case "g":
			return m.performIssueAction("issues.group")
		case "D":
			return m.performIssueAction("issues.columns")
		case "F":
			return m.performIssueAction("issues.filter")
		case "s":
			return m.performIssueAction("issues.sort")
		case "enter":
			if m.toggleSelectedGroup() {
				return m, nil
			}
			if len(m.table.Rows()) > 0 {
				cursor := m.table.Cursor()
				if cursor >= 0 && cursor < len(m.visibleIssueIDs) {
					issueKey := m.visibleIssueIDs[cursor]
					if issueKey == "" {
						return m, nil
					}
					m.lastSelectedIssueID = issueKey
					return m, func() tea.Msg {
						return pushStateMsg{state: stateDetail, data: issueKey}
					}
				}
			}
		case "ctrl+r":
			return m.performIssueAction("issues.clearFilters")
		case "n":
			return m.performIssueAction("issues.create")
		case "r":
			return m.performIssueAction("issues.refresh")
		case "R":
			return m.performIssueAction("issues.retry")
		}

		m.table, cmd = m.table.Update(msg)
		if !m.loadedAll && !m.loadingPage && !m.loading && m.pageErr == nil &&
			len(m.issues) > 0 && m.sprintID == "" &&
			m.table.Cursor() >= max(0, len(m.table.Rows())-min(6, m.pageSize/2)) {
			m.loadingPage = true
			return m, tea.Batch(cmd, m.loadIssuesCmd())
		}
		return m, cmd
	}
	return m, nil
}

// performIssueAction executes commands by their registered identity, so
// keyboard and command-palette activation cannot diverge.
func (m issuesModel) performIssueAction(id string) (issuesModel, tea.Cmd) {
	if m.loading || m.actionMode || m.groupPickerOpen || m.columnsOpen || m.schemaFilterOpen || m.sortMode || m.searchMode {
		return m, nil
	}
	switch id {
	case "issues.actions":
		if m.toggleSelectedGroup() {
			return m, nil
		}
		if len(m.table.Rows()) > 0 {
			cursor := m.table.Cursor()
			if cursor >= 0 && cursor < len(m.visibleIssueIDs) && len(m.actionList()) > 0 {
				m.actionMode = true
				m.actionCursor = 0
				m.actionScroll = 0
			}
		}
		return m, nil
	case "issues.find":
		m.searchMode = true
		m.searchInput.Focus()
		m.searchInput.SetValue("")
		m.updateTableRows()
		m.updateTableHeight()
		return m, nil
	case "issues.favourite":
		if m.cfg != nil {
			currentView := m.currentViewData()
			url := m.client.AccountStorageKey()
			previous := m.cfg.GetFavoriteView(url)
			if m.cfg.GetFavoriteView(url) == currentView {
				m.cfg.SetFavoriteView(url, "")
			} else {
				m.cfg.SetFavoriteView(url, currentView)
			}
			if err := config.SaveConfig(m.cfg); err != nil {
				m.cfg.SetFavoriteView(url, previous)
				m.err = fmt.Errorf("could not save favourite view: %w", err)
			}
		}
		return m, nil
	case "issues.group":
		m.openGroupPicker()
		return m, nil
	case "issues.columns":
		m.openColumnPicker()
		return m, nil
	case "issues.filter":
		return m, m.startSchemaFilter()

	case "issues.sort":
		if m.cfg != nil {
			m.err = nil
			m.sortMode = true
			m.sortActiveSection = 0
			m.tempSortCol = m.cfg.SortColumn
			if m.tempSortCol == "" && len(m.fields) > 0 {
				m.tempSortCol = m.fields[0].title
			}
			m.tempSortDir = m.cfg.SortDirection
			if m.tempSortDir == "" {
				m.tempSortDir = "asc"
			}

			m.sortColCursor = 0
			for idx, f := range m.fields {
				if strings.EqualFold(f.title, m.tempSortCol) {
					m.sortColCursor = idx
					break
				}
			}
			if strings.EqualFold(m.tempSortDir, "desc") {
				m.sortDirCursor = 1
			} else {
				m.sortDirCursor = 0
			}
		}
		return m, nil
	case "issues.clearFilters":
		if len(m.appliedFilters) > 0 {
			m.appliedFilters = nil
			return m, m.reloadWithFilters()
		}
		return m, nil
	case "issues.create":
		return m, func() tea.Msg {
			return pushStateMsg{state: stateForm, data: m.effectiveProjectCode()}
		}
	case "issues.refresh":
		m.generation++
		m.loading = true
		m.loadingPage = false
		m.err = nil
		m.pageErr = nil
		m.skip = 0
		m.loadedAll = false
		delete(m.cache, m.cacheKey())
		return m, m.loadIssuesCmd()
	case "issues.retry":
		if m.pageErr != nil && !m.loadedAll && !m.loadingPage {
			m.pageErr = nil
			m.loadingPage = true
			return m, m.loadIssuesCmd()
		}
		return m, nil
	}
	return m, nil
}

func (m issuesModel) View() string {
	if m.err != nil && len(m.issues) == 0 {
		return StyleErrorMessage.Render(terminalLine(fmt.Sprintf("Error: %v · r Retry", m.err)))
	}

	if m.loading && len(m.issues) == 0 {
		loadingMsg := " Loading issues..."
		if m.loadingText != "" {
			loadingMsg = " " + m.loadingText
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			lipgloss.JoinHorizontal(lipgloss.Center, m.spinner.View(), loadingMsg))
	}

	if m.sortMode && m.cfg != nil {
		behind := m
		behind.sortMode = false
		return centeredOverlay(behind.View(), m.sortDialogView(), m.width, m.height)
	}

	var statusSuffix string
	if len(m.issues) > 0 {
		visibleCount := 0
		for _, id := range m.visibleIssueIDs {
			if id != "" {
				visibleCount++
			}
		}
		if visibleCount != len(m.issues) {
			if !m.loadedAll {
				statusSuffix = fmt.Sprintf(" (Showing %d of %d loaded, more available...)", visibleCount, len(m.issues))
			} else {
				statusSuffix = fmt.Sprintf(" (Showing %d of %d loaded)", visibleCount, len(m.issues))
			}
		} else {
			if !m.loadedAll {
				statusSuffix = fmt.Sprintf(" (Loaded %d, more available...)", len(m.issues))
			} else {
				statusSuffix = fmt.Sprintf(" (Loaded %d)", len(m.issues))
			}
		}
	}

	if m.loadingPage {
		statusSuffix += " · Loading next page"
	}
	if m.pageErr != nil {
		statusSuffix += " · Load failed (R retry)"
	}
	if m.loading && len(m.issues) > 0 {
		statusSuffix += " · Refreshing"
	}
	var titleText string
	if m.projectCode != "" {
		titleText = fmt.Sprintf(" Issues in Project: %s%s ", m.projectCode, statusSuffix)
	} else if m.sprintID != "" {
		titleText = fmt.Sprintf(" Issues on Board: %s (Sprint: %s)%s ", m.boardName, m.sprintName, statusSuffix)
	} else if m.workMode {
		titleText = fmt.Sprintf(" My work%s ", statusSuffix)
	} else if m.query != "" {
		displayQuery := m.query
		if strings.HasPrefix(displayQuery, "Board ") || strings.HasPrefix(displayQuery, "Board:") {
			queryBody := displayQuery
			if strings.HasPrefix(queryBody, "Board ") {
				queryBody = strings.TrimPrefix(queryBody, "Board ")
			} else {
				queryBody = strings.TrimPrefix(queryBody, "Board:")
			}
			queryBody = strings.TrimSpace(queryBody)

			parts := strings.SplitN(queryBody, ":", 2)
			boardName := strings.TrimSpace(parts[0])
			if strings.HasPrefix(boardName, "{") && strings.HasSuffix(boardName, "}") {
				boardName = boardName[1 : len(boardName)-1]
			}

			if len(parts) > 1 {
				sprintName := strings.TrimSpace(parts[1])
				if strings.HasPrefix(sprintName, "{") && strings.HasSuffix(sprintName, "}") {
					sprintName = sprintName[1 : len(sprintName)-1]
				}
				titleText = fmt.Sprintf(" Issues on Board: %s (Sprint: %s)%s ", boardName, sprintName, statusSuffix)
			} else {
				titleText = fmt.Sprintf(" Issues on Board: %s%s ", boardName, statusSuffix)
			}
		} else if displayQuery == "reporter: me" {
			titleText = fmt.Sprintf(" Issues Created by Me%s ", statusSuffix)
		} else {
			titleText = fmt.Sprintf(" Issues matching: %s%s ", displayQuery, statusSuffix)
		}
	} else {
		titleText = fmt.Sprintf(" Issues%s ", statusSuffix)
	}
	url := m.client.AccountStorageKey()
	isFavorite := m.cfg != nil && m.cfg.GetFavoriteView(url) != "" && m.cfg.GetFavoriteView(url) == m.currentViewData()
	var starStr string
	if isFavorite {
		starStr = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorYellow)).Bold(true).Render("★ ")
	}
	titleTextStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(truncateString(terminalLine(titleText), m.width-8))
	title := lipgloss.NewStyle().MarginBottom(1).Render(starStr + titleTextStyled)
	if m.err != nil && len(m.issues) > 0 {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleErrorMessage.Render(truncateString(terminalLine(m.err.Error()), max(5, m.width-4))))
	}
	m.updateTableHeight()

	var searchBar string
	if m.searchMode {
		searchBar = "\n" + lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorCyan)).
			Width(m.width-4).
			Render(m.searchInput.View())
	}

	if m.groupBy != "" {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleSubtext.Render(terminalLine("Grouped by "+m.groupBy)+" · Space/Enter Toggle"))
	}
	if applied := m.appliedFilterSummary(); applied != "" {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleSubtext.Render(truncateString(terminalLine("Filters: "+applied), m.width-8)))
	}
	tableStr := m.table.View()
	view := lipgloss.JoinVertical(lipgloss.Left, title, tableStr, searchBar)

	if m.actionMode {
		view = centeredOverlay(view, m.actionMenu().popup, m.width, m.height)
	}

	if m.groupPickerOpen {
		popup := m.renderGroupPicker()
		view = centeredOverlay(view, popup, m.width, m.height)
	}
	if m.schemaFilterOpen {
		popup := m.renderSchemaFilter()
		view = centeredOverlay(view, popup, m.width, m.height)
	}
	if m.columnsOpen {
		popup := m.renderColumnPicker()
		view = centeredOverlay(view, popup, m.width, m.height)
	}

	return view
}
