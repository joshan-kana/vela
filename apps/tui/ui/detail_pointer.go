package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// An item hit is anchored to the actual viewport content line and its
// scroll offset, including wrapped rows and relation-group headings.
func detailItemAt(y, top, offset, visible int, starts, heights []int) int {
	if y < top || y >= top+visible {
		return -1
	}
	line := y - top + offset
	for i := range starts {
		if i < len(heights) && line >= starts[i] && line < starts[i]+heights[i] {
			return i
		}
	}
	return -1
}

func (m AppModel) selectDetailSection(index int) (tea.Model, tea.Cmd) {
	m.detail.activeViewport = index
	m.detail.updateViewportSizes()
	m.detail.updateViewportScroll()
	return m, m.detail.loadMoreActivitiesIfNeeded()
}

// The pointer invokes the same operations as their keyboard counterparts.
// Only visible text and measured viewport rows are clickable.
func (m AppModel) clickDetail(x, y int) (tea.Model, tea.Cmd) {
	if m.detail.loading || m.detail.issue == nil || m.detail.mode != modeNormal {
		return m, nil
	}
	header := m.detail.metadataView()
	headerHeight := lipgloss.Height(header)
	if y < headerHeight {
		if y >= 0 && y < headerHeight {
			line := strings.Split(stripAnsi(header), "\n")[y]
			if at := strings.Index(line, "Parent: "); at >= 0 &&
				x >= ansi.StringWidth(line[:at]) && x < ansi.StringWidth(line) {
				next, cmd := m.detail.performNormalAction("detail.parent")
				m.detail = next
				return m, cmd
			}
			if at := strings.Index(line, "Subtasks: "); at >= 0 &&
				x >= ansi.StringWidth(line[:at]) && x < ansi.StringWidth(line) {
				return m.selectDetailSection(2)
			}
		}
		return m, nil
	}
	if y == headerHeight+1 {
		at := 0
		for i, label := range strings.Split(stripAnsi(m.detail.sectionTabs()), "   ") {
			end := at + ansi.StringWidth(label)
			if x >= at && x < end {
				return m.selectDetailSection(i)
			}
			at = end + 3
		}
		return m, nil
	}

	workTop := headerHeight + lipgloss.Height(m.detail.sectionTabs()) + 2
	reading := m.detail.readingPane()
	readingWidth := lipgloss.Width(reading)
	if !m.detail.compactLayout() && !m.detail.fullView {
		railLeft := readingWidth + 2
		railHeight := m.detail.height - headerHeight - 5
		railWidth := max(19, m.detail.width-readingWidth-7)
		rail := m.detail.propertiesRail(railWidth, railHeight)
		railLines := strings.Split(stripAnsi(rail), "\n")
		lineIndex := y - workTop
		if x >= railLeft && x < railLeft+lipgloss.Width(rail) &&
			lineIndex >= 0 && lineIndex < len(railLines) {
			line := railLines[lineIndex]
			if at := strings.Index(line, "Edit project fields"); at >= 0 {
				hintStart := ansi.StringWidth(line[:at])
				if x >= railLeft+hintStart-3 && x < railLeft+ansi.StringWidth(line)-1 {
					next, cmd := m.detail.performNormalAction("detail.field")
					m.detail = next
					return m, cmd
				}
			}
			entries := m.detail.visibleIssueProperties(railHeight)
			index := lineIndex - 3 // border, header, and header gap
			if index >= 0 && index < len(entries) && x >= railLeft+2 &&
				x < railLeft+lipgloss.Width(rail)-2 {
				return m.activateDetailProperty(entries[index])
			}
			return m, nil
		}
	}
	if x < 1 || x >= readingWidth-1 || y < workTop+1 ||
		y >= workTop+lipgloss.Height(reading)-1 {
		return m, nil
	}
	top := workTop + 1
	switch m.detail.activeViewport {
	case 1:
		index := detailItemAt(y, top, m.detail.commentsViewport.YOffset,
			m.detail.commentsViewport.Height, m.detail.commentsLineNumbers, m.detail.commentsHeights)
		if index >= 0 && index != m.detail.commentsCursor {
			m.detail.commentsCursor = index
			m.detail.updateViewportContents()
			return m, m.detail.loadMoreActivitiesIfNeeded()
		}
	case 2:
		index := detailItemAt(y, top, m.detail.linksViewport.YOffset,
			m.detail.linksViewport.Height, m.detail.linksLineNumbers, m.detail.linksHeights)
		if index >= 0 {
			if index == m.detail.linksCursor {
				next, cmd := m.detail.activateSelectedDetailItem()
				m.detail = next
				return m, cmd
			}
			m.detail.linksCursor = index
			m.detail.updateViewportContents()
		}
	case 3:
		index := detailItemAt(y, top, m.detail.attachmentsViewport.YOffset,
			m.detail.attachmentsViewport.Height, m.detail.attachmentsLineNumbers, m.detail.attachmentsHeights)
		if index >= 0 {
			if index == m.detail.attachmentsCursor {
				next, cmd := m.detail.activateSelectedDetailItem()
				m.detail = next
				return m, cmd
			}
			m.detail.attachmentsCursor = index
			m.detail.updateViewportContents()
		}
	}
	return m, nil
}

func (m AppModel) activateDetailProperty(item detailProperty) (tea.Model, tea.Cmd) {
	switch item.action {
	case "relations":
		return m.selectDetailSection(2)
	case "detail.parent":
		next, cmd := m.detail.performNormalAction(item.action)
		m.detail = next
		return m, cmd
	}
	if item.field == "" {
		return m, nil
	}
	next, cmd := m.detail.performNormalAction("detail.field")
	m.detail = next
	if m.detail.mode == modeFieldList {
		for _, field := range m.detail.projectFields {
			if strings.EqualFold(field.Name, item.field) {
				m.detail.chooseProjectField(field)
				break
			}
		}
	}
	return m, cmd
}
