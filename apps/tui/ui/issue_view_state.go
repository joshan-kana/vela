package ui

import "fmt"

type issueViewState struct {
	filters    []issueFilter
	localFind  string
	selectedID string
	groupBy    string
	collapsed  map[string]bool
}

func issueViewKey(project, query string) string {
	return fmt.Sprintf("%q/%q", project, query)
}

func (m *issuesModel) rememberViewState() {
	if m.viewStates == nil {
		m.viewStates = map[string]issueViewState{}
	}
	selected := m.lastSelectedIssueID
	if cursor := m.table.Cursor(); cursor >= 0 && cursor < len(m.visibleIssueIDs) {
		selected = m.visibleIssueIDs[cursor]
	}
	collapsed := map[string]bool{}
	for group, folded := range m.groupCollapsed {
		collapsed[group] = folded
	}
	state := issueViewState{
		groupBy:    m.groupBy,
		collapsed:  collapsed,
		filters:    append([]issueFilter(nil), m.appliedFilters...),
		localFind:  m.searchInput.Value(),
		selectedID: selected,
	}
	m.viewStates[issueViewKey(m.projectCode, m.baseQuery)] = state
}

func (m *issuesModel) restoreViewState(project, query string) bool {
	state, found := m.viewStates[issueViewKey(project, query)]
	if !found {
		return false
	}
	m.baseQuery = query
	m.appliedFilters = append([]issueFilter(nil), state.filters...)
	m.query = m.fullIssueQuery()
	m.searchInput.SetValue(state.localFind)
	m.lastSelectedIssueID = state.selectedID
	m.groupBy = state.groupBy
	m.groupCollapsed = map[string]bool{}
	for group, folded := range state.collapsed {
		m.groupCollapsed[group] = folded
	}
	m.searchMode = false
	return true
}
