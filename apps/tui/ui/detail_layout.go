package ui

import (
	"fmt"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"
)

func (m detailModel) issueProjectCode() string {
	if m.issue == nil || m.issue.Project == nil {
		return ""
	}
	code := m.issue.Project.ShortName
	if code == "" {
		code = m.issue.Project.ID
	}
	return code
}

func (m detailModel) hasActionView() bool {
	switch m.mode {
	case modeCommentInput, modeCommentEdit, modeAssignInput, modeStateSelect, modeDeleteAttachmentConfirm, modeDeleteLinkConfirm:
		return true
	default:
		return false
	}
}

// footerHelp renders the bottom help/status footer, wrapping long help text
// onto multiple lines so every action stays visible without overflowing.
func (m detailModel) compactLayout() bool {
	return m.width < 100 || m.height < 30
}

// Both rendering and pointer geometry must use the same physical pane width.
func (m detailModel) readingPane() string {
	viewports := []viewport.Model{m.descViewport, m.commentsViewport, m.linksViewport, m.attachmentsViewport}
	focused := viewports[max(0, min(len(viewports)-1, m.activeViewport))]
	if lines := focused.TotalLineCount(); lines+1 < focused.Height {
		focused.Height = max(3, lines+1)
		focused.SetYOffset(min(focused.YOffset, max(0, focused.TotalLineCount()-focused.Height)))
	}
	return StyleFocusBorder.Width(focused.Width + 2).Height(focused.Height).Render(focused.View())
}

func (m detailModel) footerHelp() string {
	if m.statusMessage != "" {
		return StyleStatusMessage.Render(" " + terminalLine(m.statusMessage) + " ")
	}
	switch m.mode {
	case modeFieldList:
		if m.width < 50 {
			return StyleHelp.Render(m.modalHint("field-picker.previous") + "/" + m.modalHint("field-picker.next") + " · " + m.modalHint("field-picker.select") + " Edit · " + m.modalHint("field-picker.cancel"))
		}
		if m.width < 70 {
			return StyleHelp.Render(m.modalHint("field-picker.previous") + "/" + m.modalHint("field-picker.next") + " Move · " + m.modalHint("field-picker.select") + " Edit · " + m.modalHint("field-picker.cancel"))
		}
		return StyleHelp.Render("Type to find · " + m.modalHint("field-picker.previous") + "/" + m.modalHint("field-picker.next") + " Move · " + m.modalHint("field-picker.select") + " Edit · " + m.modalHint("field-picker.cancel") + " Close")
	case modeFieldValue:
		return StyleHelp.Render("Type to find · " + m.modalHint("field-picker.previous") + "/" + m.modalHint("field-picker.next") + " Choose · " + m.modalHint("field-picker.select") + " Save · " + m.modalHint("field-picker.cancel") + " Back")
	case modeFieldText:
		return StyleHelp.Render(m.modalHint("field-picker.select") + " Save · " + m.modalHint("field-picker.cancel") + " Back")
	}
	if m.mode == modeTrackTime {
		if m.workRecoveryConfirm {
			if m.width < 55 {
				return StyleHelp.Render("Checked work log? y Acknowledge · Esc Keep")
			}
			return StyleHelp.Render("Inspect YouTrack work log · y Acknowledge · Esc Keep blocked")
		}
		if m.workIntentUnknown {
			if m.width < 55 {
				return StyleHelp.Render("Unknown · Verify work log · " + m.modalHint("work-entry.acknowledge") + " Ack · " + m.modalHint("work-entry.cancel"))
			}
			return StyleHelp.Render("Outcome unknown · Verify work log · " + m.modalHint("work-entry.acknowledge") + " Acknowledge · " + m.modalHint("work-entry.cancel") + " Back")
		}
		if m.trackTypePickerOpen {
			return StyleHelp.Render("Choose work type · " + m.modalHint("work-type.previous") + "/" +
				m.modalHint("work-type.next") + " Move · " +
				m.modalHint("work-type.select") + " Apply · " +
				m.modalHint("work-type.cancel") + " Back")
		}
		return StyleHelp.Render("Tab Fields · Enter Work Type · " + m.modalHint("work-entry.submit") + " Submit · " + m.modalHint("work-entry.cancel") + " Cancel")
	}
	if m.filepickerActive {
		if m.zoxide.active {
			return StyleHelp.Render(" Type to filter  [↑/↓] Move  [Enter] Jump to directory  [Esc] Back to browser ")
		}
		return StyleHelp.Render(" [j/k/↑/↓] Navigate  [Enter] Select  [h/Esc] Parent Dir  [s] Toggle Sort Type  [o] Toggle Sort Order  [z] zoxide  [q/Esc] Close picker ")
	}
	if m.compactLayout() {
		switch m.mode {
		case modeCommentInput, modeCommentEdit:
			return StyleHelp.Render("Enter Newline · " + m.modalHint("comment.submit") + " Submit · @ Mention · " + m.modalHint("comment.cancel") + " Save draft")
		case modeStateSelect:
			return StyleHelp.Render("←→ Choose · Enter Save · Esc Cancel")
		case modeAssignInput:
			return StyleHelp.Render("↑↓ Suggestions · Tab Select · Enter Save · Esc Cancel")
		}
	}
	if m.mode == modeCommentInput || m.mode == modeCommentEdit {
		mentionHelp := ""
		if m.mentionActive && len(m.mentionFiltered) > 0 {
			mentionHelp = "  [@] ↑/↓ Select  [Tab/Enter] Insert Mention  [Esc] Dismiss Popup"
		}
		return StyleHelp.Render("Enter Newline · " + m.modalHint("comment.submit") + " Submit · @ Mention" + mentionHelp + " · " + m.modalHint("comment.cancel") + " Save draft · " + m.modalHint("comment.attach") + " Attach · " + m.modalHint("comment.editor") + " Editor")
	}
	switch m.mode {
	case modeLinkTypeSelect:
		return StyleHelp.Render("Type to find relationship · " +
			m.modalHint("link-type.previous") + "/" + m.modalHint("link-type.next") +
			" Choose · " + m.modalHint("link-type.select") + " Next · " +
			m.modalHint("link-type.cancel") + " Cancel")
	case modeLinkIssueSearch:
		return StyleHelp.Render("Type to find issues · " +
			m.modalHint("link-target.previous") + "/" + m.modalHint("link-target.next") +
			" Choose · " + m.modalHint("link-target.select") + " Preview · " +
			m.modalHint("link-target.cancel") + " Previous")
	case modeLinkConfirm:
		return StyleHelp.Render(" Enter/y Create link · n/Esc Cancel ")
	}
	if m.activeViewport == 1 && m.mode == modeNormal {
		help := "Esc Back · Tab Sections · ↑↓ Browse activity · R Load earlier · c Comment · e Edit · ? Help"
		if m.activityError != "" {
			help = "Esc Back · Tab Sections · R Retry history · c Comment · ? Help"
		}
		return StyleHelp.Render(truncateCells(help, max(12, m.width-4)))
	}
	if m.mode == modeDeleteAttachmentConfirm || m.mode == modeDeleteLinkConfirm {
		return StyleHelp.Render(" [y] Confirm Delete  [n/Esc] Cancel ")
	}
	if m.mode == modeActionSelect {
		return StyleHelp.Render(" [↑/↓/j/k] Navigate  [Enter] Select Action  [0-9/Shortcut] Apply Action  [Esc/Space] Cancel ")
	}
	if m.mode == modeBoardsSelect {
		return StyleHelp.Render(" [↑/↓/k/j] Navigate  [Space] Toggle  [Enter] Save  [Esc] Cancel ")
	}
	enterAction := "Jump to Task"
	if m.activeViewport == 3 {
		enterAction = "Open Attachment"
	}
	if m.compactLayout() {
		help := "Esc Back · Tab Sections · i Fields · l Link · c Comment · ? Help"
		if m.width < 55 {
			help = "Esc Back · Tab Sections · ? Help"
		}
		if m.issue != nil && len(m.issue.Parents()) > 0 {
			help = "Esc Back · Tab Sections · p Parent · i Fields · l Link"
		}
		return StyleHelp.Render(truncateString(help, max(12, m.width-4)))
	}
	return StyleHelp.Render(truncateString("Esc Back · Tab Sections · ↑↓ Scroll · Enter "+enterAction+" · Space Actions · i Fields · l Link · c Comment · ? Help", max(18, m.width-4)))
}

func (m *detailModel) updateViewportSizes() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	// The application owns the persistent footer below the issue workspace.
	actionHeight := 0
	if m.hasActionView() {
		actionHeight = 6
		if m.mode == modeCommentInput || m.mode == modeCommentEdit {
			actionHeight = 10
			if m.mentionActive {
				actionHeight += min(5, len(m.mentionFiltered))
			}
		}
	}
	// Header, section tabs and footer have explicit budgets. The remaining
	// height belongs to the reading viewport, not permanent empty panels.
	reserved := 6
	if m.width < 55 && m.mode == modeNormal {
		reserved = 3
	}
	remaining := max(2, m.height-lipgloss.Height(m.metadataView())-actionHeight-reserved)
	bodyWidth := max(12, m.width-6)
	if !m.compactLayout() && !m.fullView {
		bodyWidth = max(25, (m.width-8)*2/3)
	}
	contentWidth := max(8, bodyWidth-4)
	contentHeight := max(2, remaining-2)
	descWidthChanged := m.descViewport.Width != contentWidth
	commentsWidthChanged := m.commentsViewport.Width != contentWidth
	linksWidthChanged := m.linksViewport.Width != contentWidth
	attachmentsWidthChanged := m.attachmentsViewport.Width != contentWidth
	for _, v := range []*viewport.Model{&m.descViewport, &m.commentsViewport, &m.linksViewport, &m.attachmentsViewport} {
		v.Width = contentWidth
		v.Height = contentHeight
	}
	// The composer receives a real viewport budget instead of being appended
	// below a fully sized issue reader in compact terminals.
	m.commentInput.SetWidth(max(8, m.width-14))
	if m.mode == modeCommentInput || m.mode == modeCommentEdit {
		m.commentInput.SetHeight(max(3, min(10, m.height-9)))
	}
	if m.issue != nil && (descWidthChanged || commentsWidthChanged || linksWidthChanged || attachmentsWidthChanged) {
		offsets := [4]int{m.descViewport.YOffset, m.commentsViewport.YOffset, m.linksViewport.YOffset, m.attachmentsViewport.YOffset}
		m.updateViewportContents()
		m.descViewport.SetYOffset(offsets[0])
		m.commentsViewport.SetYOffset(offsets[1])
		m.linksViewport.SetYOffset(offsets[2])
		m.attachmentsViewport.SetYOffset(offsets[3])
	}
}

func (m *detailModel) updateViewportContents() {
	if m.issue == nil {
		return
	}

	// Wrap description
	var descWrapped string
	if m.cfg != nil && m.cfg.RenderMarkdown {
		r, err := glamour.NewTermRenderer(
			markdownStyle(),
			glamour.WithWordWrap(m.descViewport.Width),
		)
		if err == nil {
			if out, err := r.Render(terminalText(m.issue.Description)); err == nil {
				descWrapped = out
			}
		}
	}
	if descWrapped == "" {
		descWrapped = lipgloss.NewStyle().Width(m.descViewport.Width).Render(terminalText(m.issue.Description))
	}
	m.descViewport.SetContent(descWrapped)

	// Format and wrap activities
	var commentsStr strings.Builder
	if len(m.activities) == 0 {
		commentsStr.WriteString("No comments or activities matching filters.")
		m.commentsLineNumbers = nil
		m.commentsHeights = nil
	} else {
		// Ensure commentsCursor is within bounds
		if m.commentsCursor < 0 {
			m.commentsCursor = 0
		}
		if m.commentsCursor >= len(m.activities) {
			m.commentsCursor = len(m.activities) - 1
		}

		m.commentsLineNumbers = make([]int, len(m.activities))
		m.commentsHeights = make([]int, len(m.activities))
		currentLine := 0

		for idx, act := range m.activities {
			if idx > 0 {
				commentsStr.WriteString("\n\n---\n\n")
				currentLine += 5
			}
			authorName := "System"
			if act.Author != nil {
				authorName = terminalLine(act.Author.DisplayName())
			}

			prefix := "  "
			if idx == m.commentsCursor && m.activeViewport == 1 {
				prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Render("➔ ")
			}

			headerText := ""
			bodyText := ""

			switch act.Type {
			case "CommentActivityItem":
				headerText = fmt.Sprintf("%s%s (%s) commented:",
					prefix,
					lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(authorName),
					StyleSubtext.Render(act.CreatedTime()),
				)
				bodyText = act.GetCommentText()

			case "WorkItemActivityItem":
				dur, desc := act.GetWorkItemDetails()
				headerText = fmt.Sprintf("%s%s (%s) logged work:",
					prefix,
					lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(authorName),
					StyleSubtext.Render(act.CreatedTime()),
				)
				if desc != "" {
					bodyText = fmt.Sprintf("Duration: %s\nDescription: %s", dur, desc)
				} else {
					bodyText = fmt.Sprintf("Duration: %s", dur)
				}

			case "VcsChangeActivityItem":
				rev, msgText, _ := act.GetVcsChangeDetails()
				headerText = fmt.Sprintf("%s%s (%s) linked VCS change:",
					prefix,
					lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(authorName),
					StyleSubtext.Render(act.CreatedTime()),
				)
				if msgText != "" {
					bodyText = fmt.Sprintf("Commit: %s\nMessage: %s", rev, msgText)
				} else {
					bodyText = fmt.Sprintf("Commit: %s", rev)
				}

			default:
				fieldName := "item"
				if act.Field != nil && act.Field.Name != "" {
					fieldName = act.Field.Name
				}
				headerText = fmt.Sprintf("%s%s (%s) updated %s:",
					prefix,
					lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(authorName),
					StyleSubtext.Render(act.CreatedTime()),
					lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Render(terminalLine(fieldName)),
				)
				addedVal, removedVal := act.GetCustomFieldChanges()
				if removedVal != "" && addedVal != "" {
					bodyText = fmt.Sprintf("Removed: %s\nAdded: %s", removedVal, addedVal)
				} else if addedVal != "" {
					bodyText = fmt.Sprintf("Added: %s", addedVal)
				} else if removedVal != "" {
					bodyText = fmt.Sprintf("Removed: %s", removedVal)
				} else {
					bodyText = "Updated field"
				}
			}

			commentBodyWidth := m.commentsViewport.Width - 2
			if commentBodyWidth < 1 {
				commentBodyWidth = 1
			}
			bodyText = terminalText(bodyText)
			bodyWrapped := lipgloss.NewStyle().Width(commentBodyWidth).Render(bodyText)
			if act.Type == "CommentActivityItem" && m.cfg != nil && m.cfg.RenderMarkdown {
				if renderer, err := glamour.NewTermRenderer(markdownStyle(), glamour.WithWordWrap(commentBodyWidth)); err == nil {
					if rendered, err := renderer.Render(bodyText); err == nil {
						bodyWrapped = strings.TrimRight(rendered, "\n")
					}
				}
			}
			bodyLines := strings.Split(bodyWrapped, "\n")
			for i, line := range bodyLines {
				bodyLines[i] = "  " + line
			}
			bodyIndented := strings.Join(bodyLines, "\n")

			row := headerText + "\n" + bodyIndented
			itemHeight := strings.Count(row, "\n") + 1

			m.commentsLineNumbers[idx] = currentLine
			m.commentsHeights[idx] = itemHeight

			commentsStr.WriteString(row)
			currentLine += itemHeight
		}
	}
	if m.activityError != "" {
		commentsStr.WriteString("\n\n" + StyleErrorMessage.Render("History failed to load · R Retry: "+terminalLine(m.activityError)))
	} else if m.activityLoading {
		commentsStr.WriteString("\n\n" + StyleSubtext.Render("Loading earlier history..."))
	} else if m.activityHasMore {
		commentsStr.WriteString("\n\n" + StyleSubtext.Render("More history available · R Load earlier"))
	}
	m.commentsViewport.SetContent(commentsStr.String())

	// Format and wrap links
	var linksStr strings.Builder

	// Create flat list for cursor matching and display grouping
	m.linkedIssues = nil
	for _, link := range m.issue.Links {
		if link.LinkType == nil {
			continue
		}

		relation := ""
		if link.Direction == "INWARD" {
			relation = link.LinkType.LocalizedTargetToSource
			if relation == "" {
				relation = link.LinkType.TargetToSource
			}
		} else {
			relation = link.LinkType.LocalizedSourceToTarget
			if relation == "" {
				relation = link.LinkType.SourceToTarget
			}
		}
		if relation == "" {
			relation = link.LinkType.LocalizedName
			if relation == "" {
				relation = link.LinkType.Name
			}
		}
		relation = strings.ToLower(strings.TrimSpace(relation))

		for _, linked := range link.Issues {
			m.linkedIssues = append(m.linkedIssues, linkedIssue{
				idReadable:    linked.IDReadable,
				summary:       linked.Summary,
				relation:      relation,
				state:         linked.State(),
				resolved:      linked.IsResolved(),
				linkID:        link.ID,
				targetIssueID: linked.ID,
			})
		}
	}

	// YouTrack also returns hierarchy separately from generic issue links.
	// Keep parent and subtasks navigable in Relations without duplicating
	// records already present in the links collection.
	linkedIDs := map[string]bool{}
	for _, linked := range m.linkedIssues {
		linkedIDs[linked.idReadable] = true
	}
	for _, relation := range []struct {
		name   string
		issues []ytcli.Issue
	}{
		{name: "parent", issues: m.issue.Parents()},
		{name: "subtask", issues: m.issue.Children()},
	} {
		for _, linked := range relation.issues {
			if linked.IDReadable == "" || linkedIDs[linked.IDReadable] {
				continue
			}
			linkedIDs[linked.IDReadable] = true
			m.linkedIssues = append(m.linkedIssues, linkedIssue{
				idReadable: linked.IDReadable, summary: linked.Summary,
				relation: relation.name, state: linked.State(),
				resolved: linked.IsResolved(), targetIssueID: linked.ID,
			})
		}
	}

	// Sort linkedIssues by relation first (matching the sorted relations order),
	// then by unresolved (open) status before resolved (closed) status,
	// and thirdly by ID to keep consistent layout
	sort.Slice(m.linkedIssues, func(i, j int) bool {
		a := m.linkedIssues[i]
		b := m.linkedIssues[j]
		if a.relation != b.relation {
			return a.relation < b.relation
		}
		aClosed := a.resolved
		bClosed := b.resolved
		if aClosed != bClosed {
			return !aClosed // unresolved (false) comes first
		}
		return a.idReadable < b.idReadable
	})

	if len(m.linkedIssues) == 0 {
		linksStr.WriteString("No linked issues.")
		m.linksLineNumbers = nil
		m.linksHeights = nil
	} else {
		// Ensure cursor is within bounds
		if m.linksCursor < 0 {
			m.linksCursor = 0
		}
		if m.linksCursor >= len(m.linkedIssues) {
			m.linksCursor = len(m.linkedIssues) - 1
		}

		m.linksLineNumbers = make([]int, len(m.linkedIssues))
		m.linksHeights = make([]int, len(m.linkedIssues))
		currentLine := 0

		// Find unique relations and sort them
		var relations []string
		relationMap := make(map[string]bool)
		for _, item := range m.linkedIssues {
			if !relationMap[item.relation] {
				relationMap[item.relation] = true
				relations = append(relations, item.relation)
			}
		}
		sort.Strings(relations)

		capitalize := func(s string) string {
			if len(s) == 0 {
				return ""
			}
			return strings.ToUpper(s[:1]) + s[1:]
		}

		for rIdx, rel := range relations {
			if rIdx > 0 {
				linksStr.WriteString("\n")
				currentLine++
			}
			header := capitalize(rel) + ":"
			headerWrapped := lipgloss.NewStyle().Width(m.linksViewport.Width).Render(lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(terminalLine(header)))
			linksStr.WriteString(headerWrapped + "\n")
			currentLine += strings.Count(headerWrapped, "\n") + 1

			for idx, item := range m.linkedIssues {
				if item.relation != rel {
					continue
				}

				prefix := "  "
				if idx == m.linksCursor && m.activeViewport == 2 {
					prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Render("➔ ")
				}

				idStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan))
				if idx == m.linksCursor && m.activeViewport == 2 {
					idStyle = idStyle.Bold(true).Underline(true)
				}

				stateStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext))
				isClosed := item.resolved

				if isClosed {
					stateStyle = stateStyle.Foreground(lipgloss.Color(ColorGreen)).Strikethrough(true)
					idStyle = idStyle.Strikethrough(true)
				}

				stateLabel := ""
				if item.state != "" {
					stateLabel = " " + stateStyle.Render("["+terminalLine(item.state)+"]")
				}

				row := fmt.Sprintf("%s%s: %s%s",
					prefix,
					idStyle.Render(terminalLine(item.idReadable)),
					terminalLine(item.summary),
					stateLabel,
				)
				wrapped := lipgloss.NewStyle().Width(m.linksViewport.Width).Render(row)
				itemHeight := strings.Count(wrapped, "\n") + 1

				m.linksLineNumbers[idx] = currentLine
				m.linksHeights[idx] = itemHeight
				linksStr.WriteString(wrapped + "\n")
				currentLine += itemHeight
			}
		}
	}
	m.linksViewport.SetContent(linksStr.String())

	// Format and wrap attachments
	var attachmentsStr strings.Builder
	if m.issue != nil {
		if len(m.issue.Attachments) == 0 {
			attachmentsStr.WriteString("No attachments.")
			m.attachmentsLineNumbers = nil
			m.attachmentsHeights = nil
		} else {
			// Ensure cursor is within bounds
			if m.attachmentsCursor < 0 {
				m.attachmentsCursor = 0
			}
			if m.attachmentsCursor >= len(m.issue.Attachments) {
				m.attachmentsCursor = len(m.issue.Attachments) - 1
			}

			m.attachmentsLineNumbers = make([]int, len(m.issue.Attachments))
			m.attachmentsHeights = make([]int, len(m.issue.Attachments))
			currentLine := 0

			for idx, att := range m.issue.Attachments {
				prefix := "  "
				if idx == m.attachmentsCursor && m.activeViewport == 3 {
					prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Render("➔ ")
				}

				nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan))
				if idx == m.attachmentsCursor && m.activeViewport == 3 {
					nameStyle = nameStyle.Bold(true).Underline(true)
				}

				sizeStr := ""
				if att.Size > 0 {
					sizeStr = " " + StyleSubtext.Render(fmt.Sprintf("(%s)", formatBytes(att.Size)))
				}

				row := fmt.Sprintf("%s%s%s",
					prefix,
					nameStyle.Render(terminalLine(att.Name)),
					sizeStr,
				)

				wrapped := lipgloss.NewStyle().Width(m.attachmentsViewport.Width).Render(row)
				itemHeight := strings.Count(wrapped, "\n") + 1

				m.attachmentsLineNumbers[idx] = currentLine
				m.attachmentsHeights[idx] = itemHeight
				attachmentsStr.WriteString(wrapped + "\n")
				currentLine += itemHeight
			}
		}
	}
	m.attachmentsViewport.SetContent(attachmentsStr.String())

	m.updateViewportScroll()
}

func (m *detailModel) updateViewportScroll() {
	if len(m.linkedIssues) > 0 && len(m.linksLineNumbers) == len(m.linkedIssues) && len(m.linksHeights) == len(m.linkedIssues) {
		selectedLine := m.linksLineNumbers[m.linksCursor]
		itemHeight := m.linksHeights[m.linksCursor]

		// When scrolling up, we want to make sure the header of the group is also visible if this is the first item in the group
		targetScrollLine := selectedLine
		if m.linksCursor > 0 {
			if m.linkedIssues[m.linksCursor].relation != m.linkedIssues[m.linksCursor-1].relation {
				// This is the first item in its group. Ensure its header (which is at selectedLine - 1) is visible.
				targetScrollLine = selectedLine - 1
				if targetScrollLine < 0 {
					targetScrollLine = 0
				}
			}
		} else {
			// First item of the whole list. Ensure the very first header (at line 0) is visible.
			targetScrollLine = 0
		}

		// Ensure the selected line (and its header when scrolling up, or its full height when scrolling down) is visible
		if targetScrollLine < m.linksViewport.YOffset {
			m.linksViewport.SetYOffset(targetScrollLine)
		} else if selectedLine+itemHeight > m.linksViewport.YOffset+m.linksViewport.Height {
			// Scroll down just enough to show the entire item
			m.linksViewport.SetYOffset(selectedLine + itemHeight - m.linksViewport.Height)
		}
	}

	if m.issue != nil && len(m.issue.Attachments) > 0 && len(m.attachmentsLineNumbers) == len(m.issue.Attachments) && len(m.attachmentsHeights) == len(m.issue.Attachments) {
		selectedLine := m.attachmentsLineNumbers[m.attachmentsCursor]
		itemHeight := m.attachmentsHeights[m.attachmentsCursor]

		if selectedLine < m.attachmentsViewport.YOffset {
			m.attachmentsViewport.SetYOffset(selectedLine)
		} else if selectedLine+itemHeight > m.attachmentsViewport.YOffset+m.attachmentsViewport.Height {
			m.attachmentsViewport.SetYOffset(selectedLine + itemHeight - m.attachmentsViewport.Height)
		}
	}

	if len(m.activities) > 0 && len(m.commentsLineNumbers) == len(m.activities) && len(m.commentsHeights) == len(m.activities) {
		selectedLine := m.commentsLineNumbers[m.commentsCursor]
		itemHeight := m.commentsHeights[m.commentsCursor]

		if itemHeight >= m.commentsViewport.Height {
			// A long comment cannot fit at once. Start at its author/date,
			// leaving deliberate scrolling to the user rather than landing
			// halfway through the body when navigating between comments.
			m.commentsViewport.SetYOffset(selectedLine)
		} else if selectedLine < m.commentsViewport.YOffset {
			m.commentsViewport.SetYOffset(selectedLine)
		} else if selectedLine+itemHeight > m.commentsViewport.YOffset+m.commentsViewport.Height {
			m.commentsViewport.SetYOffset(selectedLine + itemHeight - m.commentsViewport.Height)
		}
	}
}
