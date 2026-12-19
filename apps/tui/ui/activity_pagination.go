package ui

import (
	tea "github.com/charmbracelet/bubbletea"
)

func (m *detailModel) loadMoreActivitiesIfNeeded() tea.Cmd {
	if m.activeViewport != 1 || !m.activityHasMore || m.activityLoading ||
		m.client == nil || m.issue == nil || m.activityError != "" ||
		m.commentsCursor < max(0, len(m.activities)-4) {
		return nil
	}
	return m.loadMoreActivities()
}

func (m *detailModel) loadMoreActivities() tea.Cmd {
	if !m.activityHasMore || m.activityLoading || m.client == nil {
		return nil
	}
	issue := m.issueKey
	epoch := m.activityEpoch
	cursor := m.activityCursor
	reverse := m.activityReverse
	categories := []string{"CommentsCategory"}
	if m.cfg != nil {
		categories = mapFiltersToCategories(m.cfg.ActivityFilters)
	}
	client := m.client.Snapshot()
	m.activityLoading = true
	return func() tea.Msg {
		page, err := client.ListActivityPage(issue, categories, cursor, reverse)
		return additionalActivityMsg{issueKey: issue, epoch: epoch, cursor: cursor, page: page, err: err}
	}
}

func (m *detailModel) retryActivityPage() tea.Cmd {
	if !m.activityHasMore || m.activityLoading {
		return nil
	}
	m.activityError = ""
	return m.loadMoreActivities()
}
