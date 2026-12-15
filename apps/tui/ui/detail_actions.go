package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"
	"time"
)

// activateSelectedDetailItem is the shared operation for both Enter and
// clicking an already selected relation or attachment.
func (m detailModel) activateSelectedDetailItem() (detailModel, tea.Cmd) {
	if m.mode != modeNormal || m.loading || m.issue == nil {
		return m, nil
	}
	switch m.activeViewport {
	case 2:
		if m.linksCursor >= 0 && m.linksCursor < len(m.linkedIssues) {
			target := m.linkedIssues[m.linksCursor].idReadable
			if target != "" {
				return m, func() tea.Msg { return pushStateMsg{state: stateDetail, data: target} }
			}
		}
	case 3:
		if m.attachmentsCursor >= 0 && m.attachmentsCursor < len(m.issue.Attachments) {
			attachment := m.issue.Attachments[m.attachmentsCursor]
			m.loading = true
			m.loadingText = fmt.Sprintf("Downloading and opening %s...", attachment.Name)
			return m, m.downloadAndOpenFileCmd(attachment)
		}
	}
	return m, nil
}

// performNormalAction owns issue-detail commands for both keyboard and palette.
// The caller keeps modal, loading and account state consistent with the view.
func (m detailModel) performNormalAction(id string) (detailModel, tea.Cmd) {
	if m.mode != modeNormal || m.loading || m.issue == nil {
		return m, nil
	}
	client := m.client.Snapshot()
	switch id {
	case "detail.openLinks":
		return m.openRelatedURLs(client)
	case "detail.yank":
		m.mode = modeYank
		return m, nil
	case "detail.delete":
		if m.activeViewport == 3 && len(m.issue.Attachments) > 0 {
			m.mode = modeDeleteAttachmentConfirm
		} else if m.activeViewport == 2 && m.selectedLinkCanDelete() {
			m.mode = modeDeleteLinkConfirm
		}
		return m, nil
	case "detail.quickActions":
		m.mode = modeActionSelect
		m.actionCursor = 0
		m.actionScroll = 0
		return m, nil
	case "detail.activityFilter":
		if m.activeViewport == 1 && m.cfg != nil {
			m.mode = modeFilterSelect
			m.filterCursor = 0
			m.tempFilters = make(map[string]bool)
			for _, filter := range m.cfg.ActivityFilters {
				m.tempFilters[filter] = true
			}
			m.tempActivitySortOrder = m.cfg.ActivitySortOrder
			if !strings.EqualFold(m.tempActivitySortOrder, "asc") {
				m.tempActivitySortOrder = "desc"
			}
		}
		return m, nil
	case "detail.toggleMarkdown":
		if m.cfg == nil {
			return m, nil
		}
		m.cfg.RenderMarkdown = !m.cfg.RenderMarkdown
		if err := config.SaveConfig(m.cfg); err != nil {
			m.cfg.RenderMarkdown = !m.cfg.RenderMarkdown
			m.err = fmt.Errorf("could not save Markdown preference: %w", err)
			m.errPopupShow = true
			return m, nil
		}
		m.updateViewportContents()
		return m, nil
	case "detail.scrollDown":
		return m.scrollIssueContent(1), nil
	case "detail.scrollUp":
		return m.scrollIssueContent(-1), nil
	case "detail.work":
		m.mode = modeTrackTime
		m.trackTimeDate = time.Now()
		m.trackTimeDateInput.SetValue(m.trackTimeDate.Format("2006-01-02"))
		m.trackTimeDurationInput.SetValue("")
		m.trackTimeTypeIndex = 0
		m.trackTimeCommentInput.SetValue("")
		m.trackTimeActiveField = 1 // Focus Time Spent first
		m.trackTimeError = ""
		m.workRecoveryConfirm = false
		m.loadWorkIntent()
		if m.workIntentUnknown {
			m.trackTimeError = m.workIntentError
		}
		m.updateTrackTimeFocus()
		return m, nil
	case "detail.attachmentRecover":
		if m.attachmentUnknown {
			m.attachmentRecoveryConfirm = true
			m.statusMessage = "Checked attachments? y Acknowledge · Esc Keep"
		}
		return m, nil
	case "detail.attach":
		m.filepickerActive = true
		h := m.height - 14
		if h < 4 {
			h = 4
		}
		m.filepicker.SetHeight(h)
		return m, m.filepicker.Init()
	case "detail.editor":
		if m.activeViewport == 0 && m.issue != nil {
			return m, m.openEditorCmd(m.issue.Description, true)
		}
		if m.activeViewport == 1 && len(m.activities) > 0 && m.commentsCursor >= 0 && m.commentsCursor < len(m.activities) {
			act := m.activities[m.commentsCursor]
			if act.Type == "CommentActivityItem" {
				return m, m.openEditorCmd(act.GetCommentText(), true)
			} else if act.Type == "VcsChangeActivityItem" {
				_, msgText, _ := act.GetVcsChangeDetails()
				return m, m.openEditorCmd(msgText, true)
			}
		}
		return m, nil
	case "detail.parent":
		if parents := m.issue.Parents(); len(parents) > 0 {
			parent := parents[0].IDReadable
			if parent != "" {
				return m, func() tea.Msg { return pushStateMsg{state: stateDetail, data: parent} }
			}
		}
		m.statusMessage = "This issue has no parent task"
		return m, nil
	case "detail.comment":
		m.mode = modeCommentInput
		m.commentInput.Placeholder = "Add a comment..."
		m.commentInitialText = ""
		m.commentInput.SetValue("")
		m.commentInput.Focus()
		m.pastedCommentImages = nil
		m.resetMentionState()
		m.openCommentDraft("")
		m.updateViewportSizes()
		return m, m.loadUsersForCommentCmd()
	case "detail.state":
		if len(m.projectFields) == 0 {
			m.statusMessage = "Project fields are still loading or unavailable"
			return m, nil
		}
		for _, field := range m.projectFields {
			if field.IssueType == "StateIssueCustomField" {
				m.openFieldInspector()
				m.chooseProjectField(field)
				return m, nil
			}
		}
		m.statusMessage = "This project has no editable State field"
		return m, nil

	case "detail.history":
		if m.activeViewport == 1 {
			if cmd := m.retryActivityPage(); cmd != nil {
				return m, cmd
			}
			m.statusMessage = "No additional activity to load"
			return m, nil
		}
		return m, nil

	case "detail.boards":
		// Initial detail loading already discovers the field and sprint data.
		// Only incomplete metadata requires a background query; never perform
		// network I/O in a Bubble Tea key handler.
		if len(m.boardsOptions) > 0 && (m.boardsFieldName != "" || m.boardsUsesAgile) {
			m.openBoardsPicker()
			return m, nil
		}
		m.loading = true
		m.loadingText = "Loading board options..."
		m.boardsPending = true
		request := m.nextAuxRequest()
		issue := *m.issue
		preferred := m.boardsFieldName
		if preferred == "" && m.cfg != nil && issue.Project != nil {
			preferred = m.cfg.GetBoardsFieldName(issue.Project.ShortName)
		}
		return m, func() tea.Msg {
			result := boardsLoadedMsg{request: request, fieldName: preferred}
			if issue.Project != nil {
				info, err := client.GetBoardsFieldInfoForIssue(issue.IDReadable, issue.Project.ID, issue.Project.ShortName)
				if err != nil {
					result.err = err
					return result
				}
				if info != nil {
					result.options = info.Options
					result.usesAgile = info.UsesAgileSprints
					result.agileID = info.AgileID
					if info.FieldName != "" {
						result.fieldName = info.FieldName
					}
				}
			}
			if result.usesAgile {
				sprints, err := client.GetIssueSprints(issue.IDReadable)
				if err != nil {
					result.err = err
					return result
				}
				for _, sprint := range sprints {
					if !sprint.Archived && sprint.Name != "" && sprint.MatchesAgile(result.agileID) {
						result.values = append(result.values, sprint.Name)
					}
				}
				if result.fieldName == "" {
					result.fieldName = ytcli.BoardsFieldLabel()
				}
			} else if result.fieldName == "" || len(result.options) > 0 {
				meta, err := client.ResolveBoardsFieldFromIssue(issue.IDReadable, result.options)
				if err == nil && meta != nil {
					result.fieldName = meta.Name
				}
			}
			return result
		}
	case "detail.field":
		if len(m.projectFields) == 0 {
			m.statusMessage = "Project field metadata unavailable; press e to edit the issue"
			return m, nil
		}
		m.openFieldInspector()
		return m, nil
	case "detail.link":
		if len(m.linkTypes) > 0 {
			m.openLinkTypePicker()
			m.mode = modeLinkTypeSelect
			return m, nil
		}
		m.loading = true
		m.loadingText = "Loading issue relationships..."
		request := m.nextAuxRequest()
		return m, func() tea.Msg {
			types, err := client.ListIssueLinkTypes()
			return issueLinkTypesLoadedMsg{request: request, types: types, err: err}
		}
	case "detail.assign":
		m.mode = modeAssignInput
		m.textInput.Placeholder = "Type name to search or enter freely..."
		m.textInput.SetValue("")
		m.textInput.Focus()
		m.assignUsers = nil
		m.assignFiltered = nil
		m.assignCursor = 0
		// Load project members asynchronously.
		var projectCode string
		if m.issue != nil && m.issue.Project != nil {
			projectCode = m.issue.Project.ShortName
		}
		pc := projectCode
		request := m.nextAuxRequest()
		return m, func() tea.Msg {
			var users []ytcli.User
			if pc != "" {
				users, _ = client.ListProjectMembers(pc)
			}
			if len(users) == 0 {
				users, _ = client.ListUsers()
			}
			return usersForAssignLoadedMsg{request: request, users: users}
		}
	case "detail.clone":
		// Clone issue (pushes form pre-filled)
		return m, func() tea.Msg {
			return pushStateMsg{state: stateForm, data: "clone:" + m.issue.IDReadable}
		}
	case "detail.estimate":
		// Edit estimation (opens small modal popup)
		m.mode = modeEditEstimation
		m.estimationError = ""
		estVal := ""
		if m.issue != nil {
			estVal = m.issue.ExtractStringField("Estimation")
		}
		m.estimationInput.SetValue(terminalLine(estVal))
		m.estimationInput.CursorEnd()
		m.estimationInput.Focus()
		return m, nil
	case "detail.edit":
		if m.activeViewport == 1 && len(m.activities) > 0 && m.commentsCursor >= 0 && m.commentsCursor < len(m.activities) {
			act := m.activities[m.commentsCursor]
			if act.Type == "CommentActivityItem" {
				m.mode = modeCommentEdit
				m.commentInput.Placeholder = "Edit comment..."
				m.commentInput.SetValue(terminalText(act.GetCommentText()))
				m.commentInitialText = m.commentInput.Value()
				m.commentInput.Focus()
				m.pastedCommentImages = nil
				m.resetMentionState()
				m.openCommentDraft(act.GetCommentID())
				return m, m.loadUsersForCommentCmd()
			}
		}
		// Edit issue (pushes form pre-filled)
		return m, func() tea.Msg {
			return pushStateMsg{state: stateForm, data: "edit:" + m.issue.IDReadable}
		}
	case "detail.refresh":
		m.loading = true
		m.err = nil
		return m, m.beginDetailLoad()
	}
	return m, nil
}

func (m detailModel) actionMenu() quickActionMenu {
	var actions []config.ActionConfig
	if m.cfg != nil {
		actions = m.cfg.GetActions(m.issueProjectCode())
	}
	return renderQuickActionMenu(actions, m.actionCursor, m.actionScroll, m.width, m.height, m.cfg, true)
}

func (m *detailModel) moveActionCursor(delta int) {
	total := 1
	if m.cfg != nil {
		total += len(m.cfg.GetActions(m.issueProjectCode()))
	}
	m.actionCursor = quickActionMove(m.actionCursor, delta, total)
	m.actionScroll = quickActionStart(m.actionCursor, m.actionScroll, total, m.height)
}

func (m detailModel) updateIssueActionMode(msg tea.KeyMsg, client *ytcli.Client) (detailModel, tea.Cmd) {
	var actions []config.ActionConfig
	if m.cfg != nil {
		actions = m.cfg.GetActions(m.issueProjectCode())
	}
	switch {
	case matchesConfiguredAction(m.cfg, "dashboard-actions.cancel", msg.String()):
		m.mode = modeNormal
		return m, nil
	case matchesConfiguredAction(m.cfg, "dashboard-actions.previous", msg.String()):
		m.moveActionCursor(-1)
		return m, nil
	case matchesConfiguredAction(m.cfg, "dashboard-actions.next", msg.String()):
		m.moveActionCursor(1)
		return m, nil
	case matchesConfiguredAction(m.cfg, "dashboard-actions.open", msg.String()):
		return m.runSelectedIssueAction(actions, client)
	default:
		if matchesConfiguredAction(m.cfg, "detail-actions.fullView", msg.String()) {
			m.actionCursor = len(actions)
			return m.runSelectedIssueAction(actions, client)
		}
		for index, action := range actions {
			if msg.String() == action.Shortcut {
				m.actionCursor = index
				return m.runSelectedIssueAction(actions, client)
			}
		}
	}
	return m, nil
}

func (m detailModel) runSelectedIssueAction(actions []config.ActionConfig, client *ytcli.Client) (detailModel, tea.Cmd) {
	if m.actionCursor == len(actions) {
		m.fullView = !m.fullView
		m.mode = modeNormal
		m.updateViewportSizes()
		m.updateViewportContents()
		return m, nil
	}
	if m.actionCursor < 0 || m.actionCursor >= len(actions) || client == nil || m.issue == nil {
		return m, nil
	}
	if err := config.ValidateActionShortcutConflicts(m.cfg.Actions, m.cfg.Keybindings); err != nil {
		m.err = err
		m.mode = modeNormal
		return m, nil
	}
	m.loading = true
	m.loadingText = "Running action..."
	action := actions[m.actionCursor]
	issueID := m.issue.IDReadable
	snapshot := client.Snapshot()
	return m, func() tea.Msg {
		err := executeAction(snapshot, issueID, action)
		return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: snapshot.GetConfiguredBaseURL(), err: err}
	}
}

// openRelatedURLs presents links from the active issue, activity, and attachments.
func (m detailModel) openRelatedURLs(client *ytcli.Client) (detailModel, tea.Cmd) {
	var urls []string
	seen := make(map[string]bool)

	var baseURL string
	if m.client != nil {
		baseURL = client.GetConfiguredBaseURL()
	}
	if baseURL != "" {
		if !strings.HasSuffix(baseURL, "/") {
			baseURL += "/"
		}
	}

	// 1. Check description for any URL
	if m.issue != nil && m.issue.Description != "" {
		descUrls := extractURLs(m.issue.Description)
		for _, u := range descUrls {
			if !seen[u] {
				seen[u] = true
				urls = append(urls, u)
			}
		}
	}

	// 1b. Check all activities (comments and VCS changes) for URLs
	for _, act := range m.activities {
		if act.Type == "CommentActivityItem" {
			commentText := act.GetCommentText()
			if commentText != "" {
				for _, u := range extractURLs(commentText) {
					if !seen[u] {
						seen[u] = true
						urls = append(urls, u)
					}
				}
				for _, u := range m.extractVCSChangeURLs(commentText) {
					if !seen[u] {
						seen[u] = true
						urls = append(urls, u)
					}
				}
			}
		} else if act.Type == "VcsChangeActivityItem" {
			_, msgText, vcsURL := act.GetVcsChangeDetails()
			if msgText != "" {
				for _, u := range extractURLs(msgText) {
					if !seen[u] {
						seen[u] = true
						urls = append(urls, u)
					}
				}
				for _, u := range m.extractVCSChangeURLs(msgText) {
					if !seen[u] {
						seen[u] = true
						urls = append(urls, u)
					}
				}
			}
			if vcsURL != "" {
				if !seen[vcsURL] {
					seen[vcsURL] = true
					urls = append(urls, vcsURL)
				}
			}
		}
	}

	// 2. Add all tasks from Links section
	if m.issue != nil && baseURL != "" {
		for _, link := range m.issue.Links {
			for _, linked := range link.Issues {
				linkedURL := baseURL + "issue/" + linked.IDReadable
				if !seen[linkedURL] {
					seen[linkedURL] = true
					urls = append(urls, linkedURL)
				}
			}
		}
	}

	// 3. Add all attachment URLs
	if m.issue != nil && baseURL != "" {
		for _, att := range m.issue.Attachments {
			var attURL string
			if strings.HasPrefix(att.URL, "http://") || strings.HasPrefix(att.URL, "https://") {
				attURL = att.URL
			} else {
				trimmedURL := strings.TrimPrefix(att.URL, "/")
				attURL = baseURL + trimmedURL
			}
			if !seen[attURL] {
				seen[attURL] = true
				urls = append(urls, attURL)
			}
		}
	}

	// 4. Skip URLs pointing to the ticket we are currently viewing
	var filtered []string
	for _, u := range urls {
		if id, ok := m.youTrackIssueID(u); ok && m.issueKey != "" && strings.EqualFold(id, m.issueKey) {
			continue
		}
		filtered = append(filtered, u)
	}
	urls = filtered

	// 5. Sort so YouTrack issue links on this server appear first
	sort.SliceStable(urls, func(i, j int) bool {
		_, iIsYT := m.youTrackIssueID(urls[i])
		_, jIsYT := m.youTrackIssueID(urls[j])
		return iIsYT && !jIsYT
	})

	if len(urls) == 0 {
		m.statusMessage = "No URLs found to open!"
		m.statusMessageID++
		currentID := m.statusMessageID
		return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
			return clearStatusMsg{id: currentID}
		})
	} else {
		m.openUrls = urls
		m.openUrlCursor = 0
		m.mode = modeOpenUrlSelect
		return m, nil
	}
}

func (m detailModel) scrollIssueContent(direction int) detailModel {
	switch m.activeViewport {
	case 0:
		if direction < 0 {
			m.descViewport.ScrollUp(1)
		} else {
			m.descViewport.ScrollDown(1)
		}
	case 1:
		if direction < 0 {
			m.commentsViewport.ScrollUp(1)
		} else {
			m.commentsViewport.ScrollDown(1)
		}
	case 2:
		m.linksCursor = max(0, min(max(0, len(m.linkedIssues)-1), m.linksCursor+direction))
		m.updateViewportContents()
	case 3:
		m.attachmentsCursor = max(0, min(max(0, len(m.issue.Attachments)-1), m.attachmentsCursor+direction))
		m.updateViewportContents()
	}
	return m
}
