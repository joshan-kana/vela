package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"
)

var ActivityFilterOptions = []string{"Comments", "Spent Time", "VCS Changes", "Change History"}

var ActivitySortOrderOptions = []string{"asc", "desc"}

var ActivitySortOrderLabels = []string{"Ascending", "Descending"}

func activityFilterPanelItemCount() int {
	return len(ActivityFilterOptions) + len(ActivitySortOrderOptions)
}

func isActivitySortOption(cursor int) bool {
	return cursor >= len(ActivityFilterOptions) && cursor < activityFilterPanelItemCount()
}

func activitySortOptionIndex(cursor int) int {
	if !isActivitySortOption(cursor) {
		return -1
	}
	return cursor - len(ActivityFilterOptions)
}

func sortActivitiesByDate(activities []ytcli.ActivityItem, order string) {
	sort.SliceStable(activities, func(i, j int) bool {
		ti := activities[i].TimestampMs()
		tj := activities[j].TimestampMs()
		if strings.EqualFold(order, "desc") {
			return ti > tj
		}
		return ti < tj
	})
}

func mapFiltersToCategories(filters []string) []string {
	var categories []string
	for _, f := range filters {
		switch f {
		case "Comments":
			categories = append(categories, "CommentsCategory")
		case "Spent Time":
			categories = append(categories, "WorkItemCategory")
		case "VCS Changes":
			categories = append(categories, "VcsChangeCategory")
		case "Change History":
			categories = append(categories, "CustomFieldCategory", "SummaryCategory", "DescriptionCategory", "LinksCategory", "SprintCategory", "AttachmentsCategory")
		}
	}
	return categories
}

func (m detailModel) updateActivityFilterMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		return m, nil
	case "up", "k":
		m.filterCursor--
		if m.filterCursor < 0 {
			m.filterCursor = activityFilterPanelItemCount() - 1
		}
		return m, nil
	case "down", "j":
		m.filterCursor++
		if m.filterCursor >= activityFilterPanelItemCount() {
			m.filterCursor = 0
		}
		return m, nil
	case " ":
		if isActivitySortOption(m.filterCursor) {
			idx := activitySortOptionIndex(m.filterCursor)
			if idx >= 0 && idx < len(ActivitySortOrderOptions) {
				m.tempActivitySortOrder = ActivitySortOrderOptions[idx]
			}
			return m, nil
		}
		f := ActivityFilterOptions[m.filterCursor]
		m.tempFilters[f] = !m.tempFilters[f]
		return m, nil
	case "enter":
		if m.cfg != nil {
			var newFilters []string
			for _, f := range ActivityFilterOptions {
				if m.tempFilters[f] {
					newFilters = append(newFilters, f)
				}
			}
			previousFilters, previousOrder := m.cfg.ActivityFilters, m.cfg.ActivitySortOrder
			m.cfg.ActivityFilters = newFilters
			m.cfg.ActivitySortOrder = m.tempActivitySortOrder
			if err := config.SaveConfig(m.cfg); err != nil {
				m.cfg.ActivityFilters, m.cfg.ActivitySortOrder = previousFilters, previousOrder
				m.err = fmt.Errorf("could not save activity preferences: %w", err)
				m.errPopupShow = true
				return m, nil
			}
			m.loading = true
			m.loadingText = "Filtering activities..."
			m.commentsCursor = 0
			m.mode = modeNormal
			return m, m.beginDetailLoad()
		}
		m.mode = modeNormal
		return m, nil
	}
	return m, nil

}
