package ui

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"regexp"
	"strings"
)

func (m detailModel) View() string {
	if m.err != nil && m.issue == nil {
		return StyleErrorMessage.Render(terminalLine(fmt.Sprintf("Error: %v", m.err)))
	}

	if m.commentRetryConfirm {
		behind := m
		behind.commentRetryConfirm = false
		body := []string{
			StyleTitle.Render("Comment outcome unknown"),
			"",
			"The server may already have saved this comment.",
			"Check the issue activity before creating another.",
			"",
			StyleHelp.Render("y Retry deliberately · Esc Keep draft"),
		}
		width := min(65, max(18, m.width-10))
		popup := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).Padding(1, 1).Width(width).
			Render(strings.Join(body, "\n"))
		return centeredOverlay(behind.View(), popup, m.width, m.height)
	}
	if m.loading {
		txt := terminalLine(m.loadingText)
		if txt == "" {
			txt = "Loading issue details..."
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			lipgloss.JoinHorizontal(lipgloss.Center, m.spinner.View(), " "+txt))
	}

	if m.mode == modeFieldList || m.mode == modeFieldValue || m.mode == modeFieldText {
		popup := m.renderFieldInspector()
		behind := m
		behind.mode = modeNormal
		return centeredOverlay(behind.View(), popup, m.width, m.height)
	}
	if m.mode == modeLinkTypeSelect || m.mode == modeLinkIssueSearch || m.mode == modeLinkConfirm {
		// Width includes only text; the border and padding add six cells.
		popupWidth := max(12, min(64, m.width-10))
		rowWidth := max(8, popupWidth-4)
		maxRows := max(1, min(12, m.height-12))
		var content []string
		switch m.mode {
		case modeLinkTypeSelect:
			content = append(content, StyleTitle.Render("Choose relationship"), m.linkTypeFilter.View(), "")
			choices := m.filteredLinkTypes()
			limit := maxRows
			first := max(0, m.linkTypeCursor-limit+1)
			for i := first; i < len(choices) && i < first+limit; i++ {
				label := choices[i].SourceToTarget
				if label == "" {
					label = choices[i].Name
				}
				prefix := "  "
				if i == m.linkTypeCursor {
					prefix = "▸ "
				}
				content = append(content, prefix+truncateCells(terminalLine(label), rowWidth-2))
			}
		case modeLinkIssueSearch:
			content = append(content, StyleTitle.Render("Find the target issue"), m.linkSearch.View(), "")
			if m.linkSearching {
				content = append(content, StyleSubtext.Render("Searching YouTrack..."))
			}
			if m.linkSearchError != "" {
				content = append(content, StyleErrorMessage.Render(terminalLine(m.linkSearchError)))
			}
			limit := maxRows
			first := max(0, m.linkTargetCursor-limit+1)
			for i := first; i < len(m.linkTargets) && i < first+limit; i++ {
				label := truncateCells(terminalLine(m.linkTargets[i].IDReadable+"  "+m.linkTargets[i].Summary), rowWidth-2)
				if i == m.linkTargetCursor {
					content = append(content, StyleSelected.Render("▸ "+label))
				} else {
					content = append(content, "  "+label)
				}
			}
			if len(m.linkTargets) >= 100 {
				content = append(content, StyleSubtext.Render("Showing first 100 results · refine the search"))
			}
		case modeLinkConfirm:
			if len(m.linkTypes) > 0 && len(m.linkTargets) > 0 {
				relation := m.selectedLinkType
				label := relation.SourceToTarget
				if label == "" {
					label = relation.Name
				}
				target := m.linkTargets[m.linkTargetCursor]
				content = append(content, StyleTitle.Render("Confirm relationship"),
					truncateString(terminalLine(m.issue.IDReadable+" "+label+" "+target.IDReadable), max(18, m.width-10)),
					truncateString(terminalLine(target.Summary), max(18, m.width-10)))
			}
		}
		hint := m.modalHint("link-type.previous") + "/" + m.modalHint("link-type.next") +
			" Move · " + m.modalHint("link-type.select") + " Continue · " +
			m.modalHint("link-type.cancel") + " Back"
		if m.mode == modeLinkIssueSearch {
			hint = m.modalHint("link-target.previous") + "/" + m.modalHint("link-target.next") +
				" Move · " + m.modalHint("link-target.select") + " Preview · " +
				m.modalHint("link-target.cancel") + " Back"
		}
		if m.mode == modeLinkConfirm {
			hint = "Enter/y Create · Esc Back"
		} else if m.width < 70 {
			next, selectKey, back := "link-type.next", "link-type.select", "link-type.cancel"
			if m.mode == modeLinkIssueSearch {
				next, selectKey, back = "link-target.next", "link-target.select", "link-target.cancel"
			}
			hint = m.modalHint(next) + " Move · " + m.modalHint(selectKey) + " · " + m.modalHint(back) + " Back"
		}
		content = append(content, "", StyleHelp.Render(hint))
		popup := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Padding(1, 2).Width(popupWidth).Render(strings.Join(content, "\n"))
		behind := m
		behind.mode = modeNormal
		return centeredOverlay(behind.View(), popup, m.width, m.height)
	}

	// At compact sizes editing takes precedence over reading. Rendering
	// both regions vertically hides the cursor and can wrap the border.
	if (m.mode == modeCommentInput || m.mode == modeCommentEdit) && m.compactLayout() {
		title := "Add comment"
		if m.mode == modeCommentEdit {
			title = "Edit comment"
		}
		return lipgloss.Place(max(1, m.width-4), m.height, lipgloss.Center, lipgloss.Center,
			m.renderCommentActionView(StyleTitle.Render(title)))
	}

	metaView := m.metadataView()

	// The selected section owns the reading area. Wide layouts add
	// contextual properties without reserving an empty reading panel.
	reading := m.readingPane()
	workArea := reading
	if !m.compactLayout() && !m.fullView {
		railWidth := max(19, m.width-lipgloss.Width(reading)-7)
		rail := m.propertiesRail(railWidth, m.height-lipgloss.Height(metaView)-5)
		workArea = lipgloss.JoinHorizontal(lipgloss.Top, reading, "  ", rail)
	}
	splitView := lipgloss.JoinVertical(lipgloss.Left, m.sectionTabs(), "", workArea)

	// 3. Lower Action overlay
	var actionView string
	switch m.mode {
	case modeCommentInput:
		titleText := "Add comment"
		if !m.compactLayout() {
			titleText = "Add comment (Enter newline, " + m.modalHint("comment.submit") + " submit, " + m.modalHint("comment.cancel") + " save draft)"
		}
		title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render(titleText)
		actionView = m.renderCommentActionView(title)
	case modeCommentEdit:
		titleText := "Edit comment"
		if !m.compactLayout() {
			titleText = "Edit comment (Enter newline, " + m.modalHint("comment.submit") + " submit, " + m.modalHint("comment.cancel") + " save draft)"
		}
		title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render(titleText)
		actionView = m.renderCommentActionView(title)
	case modeAssignInput:
		var titleStr string
		if len(m.assignUsers) == 0 {
			titleStr = " Assign Issue — loading suggestions... (or type to enter freely (also 'me', or 'unassigned'), Esc to cancel) "
		} else if len(m.assignFiltered) > 0 {
			titleStr = " Assign Issue — ↑/↓ Select, Tab/Enter Apply, or type freely (also 'me', or 'unassigned'), Esc to cancel "
		} else {
			titleStr = " Assign Issue — type name, 'me', or 'unassigned', Esc to cancel "
		}
		title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render(titleStr)
		var parts []string
		parts = append(parts, title, " ", m.textInput.View())
		if len(m.assignFiltered) > 0 {
			parts = append(parts, "")
			visible := max(1, m.height-12)
			first := max(0, min(m.assignCursor-visible+1, len(m.assignFiltered)-visible))
			for i := first; i < len(m.assignFiltered) && i < first+visible; i++ {
				u := m.assignFiltered[i]
				label := u.FullName
				if label == "" {
					label = u.Login
				} else if u.Login != "" {
					label = fmt.Sprintf("%s (%s)", u.FullName, u.Login)
				}
				if i == m.assignCursor {
					parts = append(parts, lipgloss.NewStyle().
						Foreground(lipgloss.Color(ColorCyan)).
						Bold(true).
						Render("  ▶ "+terminalLine(label)))
				} else {
					parts = append(parts, lipgloss.NewStyle().
						Foreground(lipgloss.Color(ColorSubtext)).
						Render("    "+terminalLine(label)))
				}
			}
		}
		actionView = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorCyan)).
			Width(m.width - 4).
			Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
	case modeStateSelect:
		var optsStr strings.Builder
		for idx, opt := range m.stateOptions {
			if idx > 0 {
				optsStr.WriteString("  ")
			}
			if idx == m.stateCursor {
				optsStr.WriteString(StyleSelected.Render(" " + terminalLine(opt) + " "))
			} else {
				optsStr.WriteString(" " + terminalLine(opt) + " ")
			}
		}
		titleText := "Change status"
		if !m.compactLayout() {
			titleText = "Select State (Left/Right choose, Enter save, Esc cancel)"
		}
		title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render(titleText)
		actionView = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorCyan)).
			Width(m.width - 4).
			Render(lipgloss.JoinVertical(lipgloss.Left, title, " ", optsStr.String()))
	case modeLinkTypeSelect:
		var lines []string
		lines = append(lines, StyleTitle.Render("Choose relationship"))
		for i, kind := range m.linkTypes {
			label := kind.SourceToTarget
			if label == "" {
				label = kind.Name
			}
			prefix := "  "
			if i == m.linkTypeCursor {
				prefix = "▸ "
			}
			lines = append(lines, prefix+terminalLine(label))
		}
		actionView = strings.Join(lines, "\n")
	case modeLinkIssueSearch:
		actionView = lipgloss.JoinVertical(lipgloss.Left,
			StyleTitle.Render("Find issue to link"), m.linkSearch.View(), StyleErrorMessage.Render(terminalLine(m.linkSearchError)))
	case modeLinkConfirm:
		target := m.linkTargets[m.linkTargetCursor]
		kind := m.selectedLinkType
		label := kind.SourceToTarget
		if label == "" {
			label = kind.Name
		}
		actionView = lipgloss.JoinVertical(lipgloss.Left,
			StyleTitle.Render("Confirm relationship"),
			truncateString(terminalLine(m.issue.IDReadable+" "+label+" "+target.IDReadable+" · "+target.Summary), max(20, m.width-8)),
			"Enter/y Create link · Esc Cancel")
	case modeDeleteAttachmentConfirm:
		var attName string
		if m.issue != nil && len(m.issue.Attachments) > 0 && m.attachmentsCursor >= 0 && m.attachmentsCursor < len(m.issue.Attachments) {
			attName = m.issue.Attachments[m.attachmentsCursor].Name
		}
		title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true).Render(" Delete Attachment ")
		prompt := fmt.Sprintf(" Are you sure you want to delete attachment %s? (y/n) ", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true).Render(terminalLine(attName)))
		actionView = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorRed)).
			Width(m.width - 4).
			Render(lipgloss.JoinVertical(lipgloss.Left, title, " ", prompt))
	case modeDeleteLinkConfirm:
		var linkTarget string
		if m.issue != nil && len(m.linkedIssues) > 0 && m.linksCursor >= 0 && m.linksCursor < len(m.linkedIssues) {
			linkTarget = m.linkedIssues[m.linksCursor].idReadable
		}
		title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true).Render(" Delete Link ")
		prompt := fmt.Sprintf(" Are you sure you want to delete link to %s? (y/n) ", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true).Render(terminalLine(linkTarget)))
		actionView = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorRed)).
			Width(m.width - 4).
			Render(lipgloss.JoinVertical(lipgloss.Left, title, " ", prompt))
	}

	var parts []string
	parts = append(parts, metaView)
	parts = append(parts, "")
	parts = append(parts, splitView)
	view := lipgloss.JoinVertical(lipgloss.Left, parts...)
	if actionView != "" {
		// Foreground editors must remain visible even if the properties rail
		// fills the screen. Compose the editor over the reading context.
		return centeredOverlay(view, actionView, m.width-1, m.height)
	}

	if m.mode == modeActionSelect {
		view = centeredOverlay(view, m.actionMenu().popup, m.width, m.height)
	}

	if m.mode == modeYank {
		lines := []string{
			lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Yank Options:"),
			fmt.Sprintf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("[i]"), lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("ID")),
			fmt.Sprintf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("[s]"), lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("ID & Summary")),
			fmt.Sprintf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("[d]"), lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("Description")),
			fmt.Sprintf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("[u]"), lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("URLs")),
		}

		if m.activeViewport == 1 && len(m.activities) > 0 && m.commentsCursor >= 0 && m.commentsCursor < len(m.activities) {
			act := m.activities[m.commentsCursor]
			if act.Type == "CommentActivityItem" {
				lines = append(lines, fmt.Sprintf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("[c]"), lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("Comment")))
			} else if act.Type == "VcsChangeActivityItem" {
				lines = append(lines, fmt.Sprintf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("[c]"), lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("VCS Change")))
			}
		}

		popupContent := lipgloss.JoinVertical(lipgloss.Left, lines...)
		popup := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).
			Background(lipgloss.Color(ColorSurface)).
			Padding(0, 1).
			Render(popupContent)

		popupWidth := lipgloss.Width(popup)
		x := (m.width - 4) - popupWidth
		if x < 0 {
			x = 0
		}
		// Overlay starting at row 0 (aligned with title), col x
		view = overlayLines(view, popup, x, 0)
	}

	if m.mode == modeYankUrlSelect {
		var lines []string
		lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Select URL to yank:"))
		maxLen := m.width - 10
		if maxLen < 20 {
			maxLen = 20
		}
		for idx, u := range m.yankUrls {
			displayURL := u
			if len(displayURL) > maxLen {
				displayURL = displayURL[:maxLen-3] + "..."
			}
			// If it's the selected one, highlight it
			if idx == m.yankUrlCursor {
				lines = append(lines, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("> "+displayURL))
			} else {
				lines = append(lines, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("  "+displayURL))
			}
		}
		popupContent := lipgloss.JoinVertical(lipgloss.Left, lines...)
		popup := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).
			Background(lipgloss.Color(ColorSurface)).
			Padding(0, 1).
			Render(popupContent)

		popupWidth := lipgloss.Width(popup)
		x := (m.width - 4) - popupWidth
		if x < 0 {
			x = 0
		}
		// Overlay starting at row 0 (aligned with title), col x
		view = overlayLines(view, popup, x, 0)
	}

	if m.mode == modeOpenUrlSelect {
		var lines []string
		lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Select URL to open:"))
		maxLen := m.width - 10
		if maxLen < 20 {
			maxLen = 20
		}
		for idx, u := range m.openUrls {
			prefix := "[Link]"
			if _, ok := m.youTrackIssueID(u); ok {
				prefix = "[YouTrack]"
			}
			displayURL := fmt.Sprintf("%s %s", prefix, u)
			if len(displayURL) > maxLen {
				displayURL = displayURL[:maxLen-3] + "..."
			}
			// If it's the selected one, highlight it
			if idx == m.openUrlCursor {
				lines = append(lines, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("> "+displayURL))
			} else {
				lines = append(lines, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render("  "+displayURL))
			}
		}
		popupContent := lipgloss.JoinVertical(lipgloss.Left, lines...)
		popup := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).
			Background(lipgloss.Color(ColorSurface)).
			Padding(0, 1).
			Render(popupContent)

		popupWidth := lipgloss.Width(popup)
		x := (m.width - 4) - popupWidth
		if x < 0 {
			x = 0
		}
		// Overlay starting at row 0 (aligned with title), col x
		view = overlayLines(view, popup, x, 0)
	}

	if m.mode == modeTrackTime {
		if m.width < 72 || m.height < 26 {
			// On a compact terminal the issue body is already a full-screen
			// viewport. Rendering a second ANSI-composited layer over it can
			// split styled input cells after a resize. Give the form the space.
			contentWidth := max(12, m.width-8)
			m.trackTimeDateInput.Width = max(8, min(18, contentWidth-13))
			m.trackTimeDurationInput.Width = max(8, min(18, contentWidth-13))
			m.trackTimeCommentInput.SetWidth(max(8, contentWidth-2))
			m.trackTimeCommentInput.SetHeight(1)

			focus := func(index int) string {
				if m.trackTimeActiveField == index {
					return "▸ "
				}
				return "  "
			}
			workType := "(Default)"
			if !m.trackTypesLoaded {
				workType = "Loading project types..."
			}
			if m.trackTypesError != "" {
				workType = "Project types unavailable"
			}
			types := m.workTypeNames()
			if m.trackTypesLoaded && m.trackTypesError == "" &&
				m.trackTimeTypeIndex > 0 && m.trackTimeTypeIndex < len(types) {
				workType = types[m.trackTimeTypeIndex]
			}
			header := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).
				Bold(true).Render(truncateCells("Track Time · "+m.issue.IDReadable, contentWidth))
			lines := []string{header}
			if m.height >= 18 {
				lines = append(lines, "")
			}
			lines = append(lines,
				truncateCells(focus(0)+"Date: "+m.trackTimeDateInput.View(), contentWidth),
				truncateCells(focus(1)+"Duration: "+m.trackTimeDurationInput.View(), contentWidth),
				truncateCells(focus(2)+"Work Type: "+workType+" · Enter", contentWidth-2))
			if m.height >= 18 {
				lines = append(lines, "")
			}
			lines = append(lines, "  Comment:",
				truncateCells(m.trackTimeCommentInput.View(), contentWidth))
			if m.workIntentUnknown {
				lines = append(lines, truncateCells("Unknown · Check log · "+m.modalHint("work-entry.acknowledge")+" Ack", contentWidth))
			}
			if m.trackTimeError != "" {
				lines = append(lines, truncateCells(StyleErrorMessage.Render(terminalLine(m.trackTimeError)), contentWidth))
			}
			if m.height >= 18 {
				lines = append(lines, "")
			}
			lines = append(lines, StyleHelp.Render(truncateCells("Tab Next · "+m.modalHint("work-entry.submit")+" Save · "+m.modalHint("work-entry.cancel"), contentWidth-2)))
			popup := lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(ColorViolet)).
				Background(lipgloss.Color(ColorSurface)).
				Padding(0, 1).
				Width(contentWidth).
				Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
			if m.trackTypePickerOpen {
				popup = m.renderWorkTypePicker()
			}
			return lipgloss.Place(max(12, m.width-2), max(3, m.height-1),
				lipgloss.Center, lipgloss.Center, popup)

		} else {
			m.trackTimeCommentInput.SetHeight(3)
			// Left column: Date, Time Spent, Type
			var leftColParts []string

			// Date field
			leftColParts = append(leftColParts, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface)).Render("Date (YYYY-MM-DD):"))
			leftColParts = append(leftColParts, renderTrackTimeField(m.trackTimeDateInput.View(), m.trackTimeActiveField == 0, 20))
			leftColParts = append(leftColParts, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))

			// Time Spent field
			leftColParts = append(leftColParts, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface)).Render("Time Spent (e.g. 1w 1d 1h 1m):"))
			leftColParts = append(leftColParts, renderTrackTimeField(m.trackTimeDurationInput.View(), m.trackTimeActiveField == 1, 20))
			leftColParts = append(leftColParts, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))

			// Work Type dropdown
			leftColParts = append(leftColParts, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface)).Render("Work Type:"))
			workTypes := m.workTypeNames()
			workTypeVal := "(Default) · Enter"
			if m.trackTimeTypeIndex > 0 && m.trackTimeTypeIndex < len(workTypes) {
				workTypeVal = truncateCells(terminalLine(workTypes[m.trackTimeTypeIndex]), 12) + " · Enter"
			}

			workTypeStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Background(lipgloss.Color(ColorSurface)).Render(workTypeVal)
			leftColParts = append(leftColParts, renderTrackTimeField(workTypeStyled, m.trackTimeActiveField == 2, 20))

			leftCol := lipgloss.JoinVertical(lipgloss.Left, leftColParts...)

			// Right column: Calendar
			rightCol := renderCalendar(m.trackTimeDate)

			// Side-by-side:
			upperSide := lipgloss.JoinHorizontal(lipgloss.Top, leftCol, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render("    "), rightCol)

			typeOptsList := truncateCells(renderTrackTimeDropdownOptions(workTypes, m.trackTimeTypeIndex), min(86, m.width-20))

			// Comment textarea
			commentLabel := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface)).Render("Comment:")
			m.trackTimeCommentInput.SetWidth(43)
			commentBox := renderTrackTimeField(m.trackTimeCommentInput.View(), m.trackTimeActiveField == 3, 44)

			dateHelp := lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(" ")
			if m.trackTimeActiveField == 0 {
				dateHelp = StyleHelp.Background(lipgloss.Color(ColorSurface)).Render(" [←/→ or h/l] Day -/+1   [↑/↓ or k/j] Week -/+1 ")
			}

			var errLine string
			if m.trackTimeError != "" {
				errLine = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Background(lipgloss.Color(ColorSurface)).Bold(true).Render("⚠️  " + terminalLine(m.trackTimeError))
			} else {
				errLine = lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(" ")
			}

			popupBodyParts := []string{
				lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Render("⏱️  Track Time - " + m.issue.IDReadable),
				lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""),
				upperSide,
				lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""),
				typeOptsList,
				lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""),
				commentLabel,
				commentBox,
				lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""),
				errLine,
				lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""),
				StyleHelp.Background(lipgloss.Color(ColorSurface)).Render(" [Tab/Shift-Tab] Navigate   [Ctrl+s] Submit   [Esc] Cancel "),
				dateHelp,
			}

			popupContent := lipgloss.JoinVertical(lipgloss.Left, popupBodyParts...)

			popup := lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(ColorViolet)).
				Background(lipgloss.Color(ColorSurface)).
				Padding(1, 2).
				Render(popupContent)

			view = centeredOverlay(view, popup, m.width, m.height)
		}
	}

	if m.mode == modeFilterSelect {
		var filterLines []string
		filterLines = append(filterLines, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Render("🔍  Filter Comments & Activity Stream"))
		filterLines = append(filterLines, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))

		for idx, f := range ActivityFilterOptions {
			checked := "[ ]"
			if m.tempFilters[f] {
				checked = "[x]"
			}
			item := fmt.Sprintf("  %s %s ", checked, f)
			if idx == m.filterCursor {
				itemStyled := lipgloss.NewStyle().
					Foreground(lipgloss.Color(ColorBg)).
					Background(lipgloss.Color(ColorCyan)).
					Bold(true).
					Render(item)
				filterLines = append(filterLines, itemStyled)
			} else {
				itemStyled := lipgloss.NewStyle().
					Foreground(lipgloss.Color(ColorText)).
					Background(lipgloss.Color(ColorSurface)).
					Render(item)
				filterLines = append(filterLines, itemStyled)
			}
		}

		filterLines = append(filterLines, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))
		filterLines = append(filterLines, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Render(" SORT BY DATE"))
		filterLines = append(filterLines, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))

		for idx, label := range ActivitySortOrderLabels {
			order := ActivitySortOrderOptions[idx]
			selected := "( )"
			if strings.EqualFold(order, m.tempActivitySortOrder) {
				selected = "(*)"
			}
			item := fmt.Sprintf("  %s %s ", selected, label)
			cursor := len(ActivityFilterOptions) + idx
			if cursor == m.filterCursor {
				item = lipgloss.NewStyle().
					Foreground(lipgloss.Color(ColorBg)).
					Background(lipgloss.Color(ColorCyan)).
					Bold(true).
					Render(item)
			} else {
				item = lipgloss.NewStyle().
					Foreground(lipgloss.Color(ColorText)).
					Background(lipgloss.Color(ColorSurface)).
					Render(item)
			}
			filterLines = append(filterLines, item)
		}

		filterLines = append(filterLines, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))
		filterLines = append(filterLines, StyleHelp.Background(lipgloss.Color(ColorSurface)).Render(" [↑↓/k/j] Navigate   [Space] Toggle/Select   [Enter] Save   [Esc] Cancel "))

		popupContent := lipgloss.JoinVertical(lipgloss.Left, filterLines...)
		popup := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).
			Background(lipgloss.Color(ColorSurface)).
			Padding(1, 2).
			Render(popupContent)

		popupWidth := lipgloss.Width(popup)
		popupHeight := strings.Count(popup, "\n") + 1
		x := (m.width - popupWidth) / 2
		y := (m.height - popupHeight) / 2
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		view = overlayLines(view, popup, x, y)
	}

	if m.mode == modeBoardsSelect {
		var boardsLines []string
		boardsLines = append(boardsLines, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Render("📋  Select Boards - "+m.issue.IDReadable))
		boardsLines = append(boardsLines, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))

		for idx, opt := range m.boardsOptions {
			checked := "[ ]"
			if m.tempBoards[opt] {
				checked = "[x]"
			}
			item := fmt.Sprintf("  %s %s ", checked, terminalLine(opt))
			if idx == m.boardsCursor {
				itemStyled := lipgloss.NewStyle().
					Foreground(lipgloss.Color(ColorBg)).
					Background(lipgloss.Color(ColorCyan)).
					Bold(true).
					Render(item)
				boardsLines = append(boardsLines, itemStyled)
			} else {
				itemStyled := lipgloss.NewStyle().
					Foreground(lipgloss.Color(ColorText)).
					Background(lipgloss.Color(ColorSurface)).
					Render(item)
				boardsLines = append(boardsLines, itemStyled)
			}
		}

		boardsLines = append(boardsLines, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))
		boardsLines = append(boardsLines, StyleHelp.Background(lipgloss.Color(ColorSurface)).Render(" [↑↓/k/j] Navigate   [Space] Toggle   [Enter] Save   [Esc] Cancel "))

		popupContent := lipgloss.JoinVertical(lipgloss.Left, boardsLines...)
		popup := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).
			Background(lipgloss.Color(ColorSurface)).
			Padding(1, 2).
			Render(popupContent)

		popupWidth := lipgloss.Width(popup)
		popupHeight := strings.Count(popup, "\n") + 1
		x := (m.width - popupWidth) / 2
		y := (m.height - popupHeight) / 2
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		view = overlayLines(view, popup, x, y)
	}

	if m.mode == modeEditEstimation {
		var estParts []string
		title := "Estimation - " + m.issue.IDReadable
		estParts = append(estParts, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Render("⏱️  "+title))
		estParts = append(estParts, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))
		estParts = append(estParts, lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface)).Render("Estimation (e.g. 1w 1d 1h 1m):"))
		estParts = append(estParts, renderTrackTimeField(m.estimationInput.View(), true, 24))
		estParts = append(estParts, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))

		var errLine string
		if m.estimationError != "" {
			errLine = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Background(lipgloss.Color(ColorSurface)).Bold(true).Render("⚠️  " + terminalLine(m.estimationError))
		} else {
			errLine = lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render("Leave empty to clear estimation.")
		}

		estParts = append(estParts, errLine)
		estParts = append(estParts, lipgloss.NewStyle().Background(lipgloss.Color(ColorSurface)).Render(""))
		estParts = append(estParts, StyleHelp.Background(lipgloss.Color(ColorSurface)).Render(" [Enter] Save   [Esc] Cancel "))

		popupContent := lipgloss.JoinVertical(lipgloss.Left, estParts...)
		popup := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorViolet)).
			Background(lipgloss.Color(ColorSurface)).
			Padding(1, 2).
			Render(popupContent)

		popupWidth := lipgloss.Width(popup)
		popupHeight := strings.Count(popup, "\n") + 1
		x := (m.width - popupWidth) / 2
		y := (m.height - popupHeight) / 2
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		view = overlayLines(view, popup, x, y)
	}

	if m.filepickerActive {
		view = overlayFilepickerPopups(view, m.renderFilePickerPopup(), m.zoxide.render(m.width, m.height), m.width, m.height)
	}

	if m.trackTypePickerOpen {
		popup := m.renderWorkTypePicker()
		view = overlayLines(view, popup, max(0, (m.width-lipgloss.Width(popup))/2), max(0, (m.height-lipgloss.Height(popup))/2))
	}
	if m.errPopupShow && m.err != nil {
		// Clip or pad base view to m.height lines to prevent terminal scrolling
		lines := strings.Split(view, "\n")
		if len(lines) > m.height {
			lines = lines[:m.height]
			view = strings.Join(lines, "\n")
		} else if len(lines) < m.height {
			for len(lines) < m.height {
				lines = append(lines, "")
			}
			view = strings.Join(lines, "\n")
		}

		errorPopup := m.renderErrorPopup()
		popupWidth := lipgloss.Width(errorPopup)
		popupHeight := strings.Count(errorPopup, "\n") + 1
		x := (m.width - popupWidth) / 2
		y := (m.height - popupHeight) / 2
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		view = overlayLines(view, errorPopup, x, y)
	}

	return view
}

func (m detailModel) renderErrorPopup() string {
	titleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true)
	title := titleStyle.Render("⚠  Error")

	divider := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorOverlay)).Render(strings.Repeat("─", 56))

	errMsg := ""
	if m.err != nil {
		errMsg = terminalText(m.err.Error())
	}

	// Wrap long error messages
	const maxLineLen = 56
	var wrappedLines []string
	for len(errMsg) > maxLineLen {
		wrappedLines = append(wrappedLines, errMsg[:maxLineLen])
		errMsg = errMsg[maxLineLen:]
	}
	wrappedLines = append(wrappedLines, errMsg)

	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText))
	var errLines []string
	for _, l := range wrappedLines {
		errLines = append(errLines, errStyle.Render(l))
	}

	footer := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Italic(true).Render("[y] Copy to clipboard  [any] Dismiss")

	popupContent := lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		divider,
		"",
		lipgloss.JoinVertical(lipgloss.Left, errLines...),
		"",
		divider,
		"",
		footer,
	)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorRed)).
		Background(lipgloss.Color(ColorSurface)).
		Padding(1, 2).
		Width(60).
		Render(popupContent)
}

func (m detailModel) renderFilePickerPopup() string {
	var fpView strings.Builder
	fpView.WriteString(lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(ColorViolet)).
		Background(lipgloss.Color(ColorSurface)).
		Render("📂  Select File to Attach") + "\n\n")

	fpView.WriteString(lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorSubtext)).
		Background(lipgloss.Color(ColorSurface)).
		Render("Dir: "+terminalLine(m.filepicker.CurrentDirectory)) + "\n\n")

	fpView.WriteString(m.filepicker.View())

	sortInfo := fmt.Sprintf("Sort: %s (%s)  [s] Toggle Type  [o] Toggle Order  [z] zoxide", m.filepicker.SortBy.String(), m.filepicker.SortOrder.String())
	fpView.WriteString(lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorCyan)).
		Background(lipgloss.Color(ColorSurface)).
		Render(sortInfo) + "\n")

	popupContent := fpView.String()

	popup := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Background(lipgloss.Color(ColorSurface)).
		Padding(1, 2).
		Render(popupContent)

	return popup
}

var urlRegex = regexp.MustCompile(`https?://[a-zA-Z0-9-._~:/?#\[\]@!$&'\*+,;=%]+`)
