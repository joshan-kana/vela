package ui

import (
	"fmt"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (m detailModel) Update(msg tea.Msg) (res detailModel, cmd tea.Cmd) {
	// Commands retain their selected account even when the visible client switches.
	client := m.client.Snapshot()
	defer func() {
		res.updateViewportSizes()
	}()

	if m.filepickerActive {
		zres := applyFilepickerZoxide(m.zoxide, m.filepicker, msg)
		m.zoxide = zres.Overlay
		m.filepicker = zres.Picker
		if zres.Handled {
			if zres.Jumped && m.cfg != nil {
				if err := saveFilepickerPreferences(m.cfg, m.filepicker.SortBy.String(), m.filepicker.SortOrder.String(), m.filepicker.CurrentDirectory); err != nil {
					m.err = fmt.Errorf("could not save file picker preferences: %w", err)
					m.errPopupShow = true
				}
			}
			return m, zres.Cmd
		}
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.String() == "esc" || msg.String() == "q" {
				m.filepickerActive = false
				m.zoxide = m.zoxide.close()
				if m.cfg != nil {
					if err := saveFilepickerPreferences(m.cfg, m.filepicker.SortBy.String(), m.filepicker.SortOrder.String(), m.filepicker.CurrentDirectory); err != nil {
						m.err = fmt.Errorf("could not save file picker preferences: %w", err)
						m.errPopupShow = true
					}
				}
				return m, nil
			}
			var fpCmd tea.Cmd
			m.filepicker, fpCmd = m.filepicker.Update(msg)
			if didSelect, path := m.filepicker.DidSelectFile(msg); didSelect {
				m.filepickerActive = false
				m.zoxide = m.zoxide.close()
				if m.cfg != nil {
					if err := saveFilepickerPreferences(m.cfg, m.filepicker.SortBy.String(), m.filepicker.SortOrder.String(), m.filepicker.CurrentDirectory); err != nil {
						m.err = fmt.Errorf("could not save file picker preferences: %w", err)
						m.errPopupShow = true
					}
				}
				filename := fmt.Sprintf("file-%s-%s", time.Now().Format("20060102-150405"), filepath.Base(path))
				if m.mode == modeNormal {
					issueID, key, version := m.issue.IDReadable, m.issueKey, m.requestVersion
					m.loading = true
					return m, func() tea.Msg {
						_, err := uploadSelectedFiles(client, issueID, []SelectedFile{{Name: filename, Path: path}})
						return detailActionFinishedMsg{requestKey: key, requestVersion: version,
							requestServer: client.GetConfiguredBaseURL(), err: err}
					}
				} else {
					m.pastedCommentImages = append(m.pastedCommentImages, SelectedFile{
						Name: filename,
						Path: path,
					})
					ext := strings.ToLower(filepath.Ext(path))
					isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".bmp" || ext == ".webp"
					var markdownRef string
					if isImage {
						markdownRef = fmt.Sprintf("![%s](%s)", filename, filename)
					} else {
						markdownRef = fmt.Sprintf("[%s](%s)", filename, filename)
					}
					if m.mode == modeCommentInput || m.mode == modeCommentEdit {
						m.commentInput.InsertString(markdownRef)
					} else {
						m.textInput = insertAtCursor(m.textInput, markdownRef)
					}
					return m, nil
				}
			}
			return m, fpCmd
		default:
			var fpCmd tea.Cmd
			m.filepicker, fpCmd = m.filepicker.Update(msg)
			return m, fpCmd
		}
	}

	switch msg := msg.(type) {
	case clearStatusMsg:
		if msg.id == m.statusMessageID {
			m.statusMessage = ""
		}
		return m, nil

	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case editorFinishedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			if msg.tempPath != "" {
				_ = os.Remove(msg.tempPath)
			}
			return m, tea.ClearScreen
		}
		if msg.tempPath != "" {
			defer func() { _ = os.Remove(msg.tempPath) }()
			if !msg.readOnly {
				content, err := os.ReadFile(msg.tempPath)
				if err != nil {
					m.err = err
					m.errPopupShow = true
					return m, tea.ClearScreen
				}
				m.commentInput.SetValue(terminalText(string(content)))
			}
		}
		return m, tea.ClearScreen

	case detailBaseMsg:
		if !m.matchesRequest(msg.requestKey, msg.requestVersion, msg.requestServer) {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.issue = msg.issue
		m.loadPendingUploads()
		m.activities = nil
		m.activityEpoch++
		m.activityCursor = ""
		m.activityHasMore = false
		m.activityLoading = false
		m.activityError = ""
		m.stateOptions = nil
		m.projectFields = nil
		m.projectFieldsErr = nil
		m.boardsOptions = nil
		m.trackTimeTypes = nil
		m.boardsValues = nil
		m.boardsHasField = false
		m.updateViewportSizes()
		m.updateViewportContents()
		return m, m.loadDetailExtrasCmd(msg.issue)
	case detailExtrasMsg:
		if !m.matchesRequest(msg.data.requestKey, msg.data.requestVersion, msg.data.requestServer) || m.issue == nil {
			return m, nil
		}
		if msg.activityErr != nil {
			m.activityError = msg.activityErr.Error()
			m.statusMessage = "Activity could not be loaded: " + msg.activityErr.Error()
		}
		m.projectFieldsErr = msg.projectFieldsErr
		msg.data.err = nil
		return m.Update(msg.data)
	case detailDataMsg:
		if !m.matchesRequest(msg.requestKey, msg.requestVersion, msg.requestServer) {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			if m.issue != nil {
				m.errPopupShow = true
			}
			return m, nil
		}
		m.issue = msg.issue
		m.loadPendingUploads()
		m.activities = msg.activities
		reverse := m.cfg == nil || !strings.EqualFold(m.cfg.ActivitySortOrder, "asc")
		m.activityReverse = reverse
		m.activityCursor, m.activityHasMore = msg.activityPage.NextCursor(reverse)
		m.activityLoading = false
		// The separate extras call may have failed even when issue details
		// succeeded. Preserve that error for the Activity section.
		m.projectFields = msg.projectFields
		sortOrder := "desc"
		if m.cfg != nil && m.cfg.ActivitySortOrder != "" {
			sortOrder = m.cfg.ActivitySortOrder
		}
		sortActivitiesByDate(m.activities, sortOrder)
		m.trackTimeTypes = msg.trackTimeTypes
		m.trackTypesLoaded = true
		m.trackTypesError = msg.trackTypesError
		m.boardsOptions = msg.boardsOptions
		m.boardsFieldName = msg.boardsFieldName
		m.boardsHasField = msg.boardsHasField
		m.boardsUsesAgile = msg.boardsUsesAgile
		m.boardsAgileID = msg.boardsAgileID
		m.boardsValues = msg.boardsValues

		// A project without a State field must not receive invented choices.
		m.stateOptions = msg.stateOptions

		// Initialize viewports and set content
		m.updateViewportSizes()
		m.updateViewportContents()

		return m, nil

	case additionalActivityMsg:
		if msg.issueKey != m.issueKey || msg.epoch != m.activityEpoch ||
			msg.cursor != m.activityCursor || !m.activityLoading {
			return m, nil
		}
		m.activityLoading = false
		if msg.err != nil {
			m.activityError = msg.err.Error()
			return m, nil
		}
		m.activityError = ""
		next, hasMore := msg.page.NextCursor(m.activityReverse)
		if hasMore && next == m.activityCursor {
			m.activityError = "YouTrack returned the same activity page cursor; cannot continue"
			return m, nil
		}
		m.activityCursor, m.activityHasMore = next, hasMore
		seen := map[string]bool{}
		for _, item := range m.activities {
			if item.ID != "" {
				seen[item.ID] = true
			}
		}
		for _, item := range msg.page.Activities {
			if item.ID != "" && seen[item.ID] {
				continue
			}
			m.activities = append(m.activities, item)
			if item.ID != "" {
				seen[item.ID] = true
			}
		}
		order := "desc"
		if !m.activityReverse {
			order = "asc"
		}
		sortActivitiesByDate(m.activities, order)
		m.updateViewportContents()
		return m, nil
	case usersForAssignLoadedMsg:
		if !m.matchesAuxRequest(msg.request) || m.mode != modeAssignInput {
			return m, nil
		}
		m.assignUsers = msg.users
		// Pre-populate suggestions (empty query shows all up to 8).
		m.assignFiltered = m.filterAssignUsers(m.textInput.Value())
		m.assignCursor = 0
		return m, nil

	case usersForMentionLoadedMsg:
		if !m.matchesAuxRequest(msg.request) || (m.mode != modeCommentInput && m.mode != modeCommentEdit) {
			return m, nil
		}
		m.mentionUsers = msg.users
		m.updateMentionSuggestions()
		return m, nil

	case issueLinkQueryMsg:
		if !m.matchesAuxRequest(msg.request) || m.mode != modeLinkIssueSearch || strings.TrimSpace(m.linkSearch.Value()) != msg.query {
			return m, nil
		}
		return m, m.searchLinkTargetsCmd(msg.query)
	case linkResultMsg:
		if !m.matchesAuxRequest(msg.request) || m.mode != modeLinkIssueSearch || strings.TrimSpace(m.linkSearch.Value()) != msg.query {
			return m, nil
		}
		m.linkSearching = false
		m.linkTargets = nil
		m.linkTargetCursor = 0
		m.linkResultQuery = msg.query
		if msg.err != nil {
			m.linkSearchError = msg.err.Error()
			return m, nil
		}
		for _, candidate := range msg.targets {
			if m.issue != nil && candidate.ID != m.issue.ID && candidate.IDReadable != m.issue.IDReadable {
				m.linkTargets = append(m.linkTargets, candidate)
			}
		}
		rankLinkTargets(m.linkTargets, msg.query)
		if len(m.linkTargets) == 0 {
			m.linkSearchError = "No matching issues"
		}
		return m, nil
	case boardsLoadedMsg:
		if !m.matchesAuxRequest(msg.request) || !m.boardsPending {
			return m, nil
		}
		m.boardsPending = false
		m.loading = false
		m.loadingText = ""
		// The complete issue load may have resolved the field while this
		// fallback query was pending. Its current metadata takes precedence.
		if len(m.boardsOptions) > 0 && (m.boardsFieldName != "" || m.boardsUsesAgile) {
			m.openBoardsPicker()
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			return m, nil
		}
		m.boardsOptions = msg.options
		m.boardsFieldName = msg.fieldName
		m.boardsUsesAgile = msg.usesAgile
		m.boardsAgileID = msg.agileID
		m.boardsValues = msg.values
		m.boardsHasField = m.boardsFieldName != "" || len(m.boardsOptions) > 0 || m.boardsUsesAgile
		m.openBoardsPicker()
		return m, nil
	case issueLinkTypesLoadedMsg:
		if !m.matchesAuxRequest(msg.request) || !m.loading {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			return m, nil
		}
		m.linkTypes = expandLinkDirections(msg.types)
		if len(m.linkTypes) == 0 {
			m.statusMessage = "No issue relationship types are configured"
			return m, nil
		}
		m.openLinkTypePicker()
		m.mode = modeLinkTypeSelect
		return m, nil
	case detailPendingUploadResultMsg:
		if !m.matchesAuxRequest(msg.request) {
			return m, nil
		}
		m.loading = false
		remaining := remainingImages(m.pendingUploads, msg.uploaded)
		if err := savePendingAttachments(m.client, m.issueKey, remaining, &m.pendingUploadsRevision); err != nil {
			m.err = fmt.Errorf("could not preserve pending attachments: %w", err)
			m.errPopupShow = true
			return m, nil
		}
		m.pendingUploads = remaining
		_, uncertain, intentErr := readAttachmentIntent(m.client, m.issueKey)
		m.attachmentUnknown = uncertain || intentErr != nil
		if intentErr != nil {
			m.pendingUploadError = intentErr.Error()
		}
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			m.pendingUploadError = msg.err.Error()
			if m.attachmentUnknown {
				m.statusMessage = "Attachment outcome unknown · Inspect issue attachments · u Acknowledge"
			}
			return m, nil
		}
		m.pendingUploadError = ""
		m.statusMessage = "Pending attachments uploaded successfully"
		return m, m.beginDetailLoad()
	case detailActionFinishedMsg:
		if !m.matchesRequest(msg.requestKey, msg.requestVersion, msg.requestServer) {
			return m, nil
		}
		m.loading = false
		if msg.workEntry {
			if msg.err == nil || ytcli.DefinitelyRejected(msg.err) {
				if err := clearWorkIntent(m.client, m.issueKey, m.workIntentID); err != nil {
					m.workIntentUnknown = true
					m.workIntentError = "Work entry may have been recorded but its recovery marker could not be cleared: " + err.Error()
					m.trackTimeError = m.workIntentError
					return m, nil
				}
				m.workIntentUnknown = false
				m.workIntentError = ""
			} else {
				m.workIntentUnknown = true
				m.workIntentError = "Work entry outcome unknown; check YouTrack's work log before retrying."
			}
			if msg.err != nil {
				m.trackTimeError = m.workIntentError
				if !m.workIntentUnknown {
					m.trackTimeError = msg.err.Error()
				}
				return m, nil
			}
		}
		if msg.comment {
			// Attachments uploaded successfully remain in YouTrack even if
			// the comment itself fails. Do not attempt those uploads again.
			if len(msg.uploaded) > 0 {
				m.pastedCommentImages = remainingImages(m.pastedCommentImages, msg.uploaded)
			}
			if msg.err != nil {
				m.commentUncertain = msg.commentAttempted && !ytcli.DefinitelyRejected(msg.err)
				m.showCommentDraftError(m.persistCommentDraft())
				m.err = msg.err
				m.errPopupShow = true
				return m, nil
			}
			m.commentUncertain = false
			if err := m.clearCommentDraft(); err != nil {
				m.commentUncertain = true
				m.commentDraftWarning = fmt.Sprintf("Comment saved, but draft cleanup failed: %v", err)
			}
			m.commentInput.SetValue("")
			m.commentInitialText = ""
			m.pastedCommentImages = nil
			m.resetMentionState()
		}
		m.mode = modeNormal
		m.commentInput.Blur()
		m.estimationInput.Blur()
		m.textInput.Blur()
		if msg.err != nil {
			intent, pending, recoveryErr := readAttachmentIntent(m.client, m.issueKey)
			m.attachmentIntentID = intent.AttemptID
			m.attachmentUnknown = pending || recoveryErr != nil
			m.err = msg.err
			m.errPopupShow = true
			if m.attachmentUnknown {
				m.statusMessage = "Upload unknown · Check attachments · " + m.modalHint("detail.attachmentRecover") + " Ack"
			}
			return m, nil
		}
		m.isModified = true
		// Reload issue data
		m.loading = true
		return m, m.beginDetailLoad()

	case openFileFinishedMsg:
		if !m.matchesRequest(msg.request.key, msg.request.version, msg.request.server) {
			return m, nil
		}
		m.loading = false
		m.loadingText = ""
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			return m, nil
		}
		m.statusMessage = fmt.Sprintf("Opened %s!", msg.fileName)
		m.statusMessageID++
		currentID := m.statusMessageID
		return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
			return clearStatusMsg{id: currentID}
		})

	case popupFinishedMsg:
		if !m.matchesRequest(msg.request.key, msg.request.version, msg.request.server) {
			return m, nil
		}
		m.loading = false
		m.loadingText = ""
		if msg.err != nil {
			m.err = fmt.Errorf("popup error: %w", msg.err)
			m.errPopupShow = true
		} else {
			m.statusMessage = "Popup closed"
			m.statusMessageID++
			currentID := m.statusMessageID
			return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
				return clearStatusMsg{id: currentID}
			})
		}
		return m, nil

	case browserFinishedMsg:
		if !m.matchesRequest(msg.request.key, msg.request.version, msg.request.server) {
			return m, nil
		}
		m.loading = false
		m.loadingText = ""
		if msg.err != nil {
			m.err = fmt.Errorf("browser error: %w", msg.err)
			m.errPopupShow = true
		} else {
			m.statusMessage = "Opened URL in browser!"
			m.statusMessageID++
			currentID := m.statusMessageID
			return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
				return clearStatusMsg{id: currentID}
			})
		}
		return m, nil

	case tea.KeyMsg:
		if m.attachmentRecoveryConfirm {
			switch msg.String() {
			case "y", "Y":
				if err := clearAttachmentIntent(m.client, m.issueKey, m.attachmentIntentID); err != nil {
					m.pendingUploadError = err.Error()
					m.statusMessage = "Could not clear attachment recovery marker: " + err.Error()
				} else {
					m.attachmentUnknown = false
					m.pendingUploadError = ""
					m.statusMessage = "Attachment outcome acknowledged · U to retry pending files"
				}
				m.attachmentRecoveryConfirm = false
			case "esc", "n", "N":
				m.attachmentRecoveryConfirm = false
				m.statusMessage = "Upload outcome unknown · Verify, then " + m.modalHint("detail.attachmentRecover") + " Ack"
			}
			return m, nil
		}
		if m.commentRetryConfirm {
			switch msg.String() {
			case "y", "Y":
				m.commentRetryConfirm = false
				m.commentUncertain = false
				if err := m.persistCommentDraft(); err != nil {
					m.showCommentDraftError(err)
					return m, nil
				}
				return m.handleCommentInputKey(tea.KeyMsg{Type: tea.KeyCtrlS})
			case "esc", "n", "N":
				m.commentRetryConfirm = false
			}
			return m, nil
		}
		if m.errPopupShow && m.err != nil {
			if msg.String() == "y" {
				_ = clipboardWriteAll(m.err.Error())
			}
			m.errPopupShow = false
			m.err = nil
			return m, nil
		}

		if m.loading {
			return m, nil
		}

		// Save current status message, but reset it if the user presses another key
		m.statusMessage = ""

		// Handle sub-modes key events
		switch m.mode {
		case modeFieldList, modeFieldValue, modeFieldText:
			return m, m.updateFieldInspector(msg)
		case modeLinkTypeSelect:
			return m, m.updateLinkTypePicker(msg)
		case modeLinkIssueSearch:
			return m, m.updateLinkTargetSearch(msg)
		case modeLinkConfirm:
			return m.updateLinkConfirmationMode(msg, client)

		case modeCommentInput, modeCommentEdit:
			return m.handleCommentInputKey(msg)

		case modeAssignInput:
			return m.updateAssignmentMode(msg, client)

		case modeStateSelect:
			return m.updateStateChoiceMode(msg, client)

		case modeBoardsSelect:
			return m.updateBoardChoiceMode(msg, client)

		case modeEditEstimation:
			return m.updateEstimationMode(msg, client)

		case modeActionSelect:
			return m.updateIssueActionMode(msg, client)

		case modeDeleteAttachmentConfirm:
			return m.updateAttachmentDeleteMode(msg, client)

		case modeDeleteLinkConfirm:
			return m.updateRelationshipDeleteMode(msg, client)

		case modeYank:
			return m.updateClipboardMode(msg, client)

		case modeYankUrlSelect:
			return m.updateClipboardURLMode(msg, client)

		case modeOpenUrlSelect:
			return m.updateOpenURLMode(msg, client)

		case modeTrackTime:
			return m.updateWorkEntryMode(msg, client)

		case modeFilterSelect:
			return m.updateActivityFilterMode(msg, client)

		}

		// Normal Mode Key Handling
		switch msg.String() {
		case "o":
			return m.performNormalAction("detail.openLinks")
		case "y":
			return m.performNormalAction("detail.yank")
		case "d":
			return m.performNormalAction("detail.delete")
		case "esc", "backspace":
			var proj string
			if m.isModified && m.issue != nil && m.issue.Project != nil {
				proj = m.issue.Project.ShortName
			}
			return m, func() tea.Msg {
				return popStateMsg{projectCodeToInvalidate: proj}
			}
		case "tab":
			m.activeViewport = (m.activeViewport + 1) % 4
			return m, m.loadMoreActivitiesIfNeeded()
		case "shift+tab":
			m.activeViewport = (m.activeViewport + 3) % 4
			return m, m.loadMoreActivitiesIfNeeded()
		case "pgup", "pgdown", "home", "end", "G":
			step := max(1, (m.height-12)/2)
			if msg.String() == "pgup" {
				step = -step
			}
			switch m.activeViewport {
			case 0:
				if msg.String() == "home" {
					m.descViewport.GotoTop()
				} else if msg.String() == "end" || msg.String() == "G" {
					m.descViewport.GotoBottom()
				} else if step < 0 {
					m.descViewport.ScrollUp(-step)
				} else {
					m.descViewport.ScrollDown(step)
				}
			case 1:
				if msg.String() == "home" {
					m.commentsCursor = 0
				} else if msg.String() == "end" || msg.String() == "G" {
					m.commentsCursor = max(0, len(m.activities)-1)
				} else {
					m.commentsCursor = max(0, min(max(0, len(m.activities)-1), m.commentsCursor+step))
				}
			case 2:
				if msg.String() == "home" {
					m.linksCursor = 0
				} else if msg.String() == "end" || msg.String() == "G" {
					m.linksCursor = max(0, len(m.linkedIssues)-1)
				} else {
					m.linksCursor = max(0, min(max(0, len(m.linkedIssues)-1), m.linksCursor+step))
				}
			case 3:
				if msg.String() == "home" {
					m.attachmentsCursor = 0
				} else if msg.String() == "end" || msg.String() == "G" {
					m.attachmentsCursor = max(0, len(m.issue.Attachments)-1)
				} else {
					m.attachmentsCursor = max(0, min(max(0, len(m.issue.Attachments)-1), m.attachmentsCursor+step))
				}
			}
			m.updateViewportContents()
			if m.activeViewport == 1 {
				return m, m.loadMoreActivitiesIfNeeded()
			}
			return m, nil
		case "up", "k":
			if m.activeViewport == 0 {
				m.descViewport.ScrollUp(1)
				return m, nil
			}
			if m.activeViewport == 1 {
				m.commentsCursor--
				if m.commentsCursor < 0 {
					m.commentsCursor = 0
				}
				m.updateViewportContents()
				return m, nil
			}
			if m.activeViewport == 2 {
				m.linksCursor--
				if m.linksCursor < 0 {
					m.linksCursor = 0
				}
				m.updateViewportContents()
				return m, nil
			}
			if m.activeViewport == 3 {
				m.attachmentsCursor--
				if m.attachmentsCursor < 0 {
					m.attachmentsCursor = 0
				}
				m.updateViewportContents()
				return m, nil
			}
		case "down", "j":
			if m.activeViewport == 0 {
				m.descViewport.ScrollDown(1)
				return m, nil
			}
			if m.activeViewport == 1 {
				m.commentsCursor = min(max(0, len(m.activities)-1), m.commentsCursor+1)
				m.updateViewportContents()
				return m, m.loadMoreActivitiesIfNeeded()
			}
			if m.activeViewport == 2 {
				m.linksCursor++
				if len(m.linkedIssues) > 0 && m.linksCursor >= len(m.linkedIssues) {
					m.linksCursor = len(m.linkedIssues) - 1
				}
				m.updateViewportContents()
				return m, nil
			}
			if m.activeViewport == 3 {
				m.attachmentsCursor++
				if len(m.issue.Attachments) > 0 && m.attachmentsCursor >= len(m.issue.Attachments) {
					m.attachmentsCursor = len(m.issue.Attachments) - 1
				}
				m.updateViewportContents()
				return m, nil
			}
		case "enter":
			return m.activateSelectedDetailItem()
		case "J":
			return m.performNormalAction("detail.scrollDown")
		case "K":
			return m.performNormalAction("detail.scrollUp")
		case "t":
			return m.performNormalAction("detail.work")
		case "ctrl+f":
			return m.performNormalAction("detail.attach")
		case "ctrl+g":
			return m.performNormalAction("detail.editor")
		case "u":
			return m.performNormalAction("detail.attachmentRecover")
		case "U":
			if m.attachmentUnknown {
				m.statusMessage = "Upload unknown · Verify attachments · " + m.modalHint("detail.attachmentRecover") + " Ack"
				return m, nil
			}
			if len(m.pendingUploads) == 0 {
				m.statusMessage = "No pending attachments for this issue"
				return m, nil
			}
			issueKey := m.issue.IDReadable
			client := m.client.Snapshot()
			images := append([]SelectedFile(nil), m.pendingUploads...)
			m.loading = true
			m.loadingText = "Uploading saved attachments..."
			request := m.nextAuxRequest()
			return m, func() tea.Msg {
				uploaded, err := uploadSelectedFiles(client, issueKey, images)
				return detailPendingUploadResultMsg{request: request, uploaded: uploaded, err: err}
			}
		case "p":
			return m.performNormalAction("detail.parent")
		case "c":
			return m.performNormalAction("detail.comment")
		case " ":
			return m.performNormalAction("detail.quickActions")
		case "s":
			return m.performNormalAction("detail.state")
		case "R":
			return m.performNormalAction("detail.history")
		case "B":
			return m.performNormalAction("detail.boards")
		case "i":
			return m.performNormalAction("detail.field")
		case "l", "L":
			return m.performNormalAction("detail.link")
		case "a":
			return m.performNormalAction("detail.assign")
		case "C":
			return m.performNormalAction("detail.clone")
		case "E":
			return m.performNormalAction("detail.estimate")
		case "e":
			return m.performNormalAction("detail.edit")
		case "F":
			return m.performNormalAction("detail.activityFilter")
		case "m":
			return m.performNormalAction("detail.toggleMarkdown")
		case "r":
			return m.performNormalAction("detail.refresh")
		}

		// Scroll active viewport
		if m.activeViewport == 0 {
			m.descViewport, cmd = m.descViewport.Update(msg)
		} else if m.activeViewport == 1 {
			m.commentsViewport, cmd = m.commentsViewport.Update(msg)
		} else if m.activeViewport == 2 {
			m.linksViewport, cmd = m.linksViewport.Update(msg)
		} else {
			m.attachmentsViewport, cmd = m.attachmentsViewport.Update(msg)
		}
		return m, cmd
	}
	return m, nil
}
