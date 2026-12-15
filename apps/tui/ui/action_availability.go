package ui

import "github.com/joshan-kana/vela/apps/tui/ytcli"

// actionForKey resolves a configured key to the owning semantic action.
// Callers execute the action by ID, not by recreating its default keypress.
func (m AppModel) actionForKey(scopes []string, raw string) string {
	for _, scope := range scopes {
		for _, action := range actionBindings {
			if action.scope == scope && m.actionKeyMatches(action.id, raw) {
				return action.id
			}
		}
	}
	return ""
}

// actionAvailable is shared by Help, the command palette, and compact hints.
// The active screen and its focused child define which actions can execute.
func (m AppModel) actionAvailable(id string) bool {
	action, ok := actionDefinition(id)
	if !ok {
		return false
	}
	if action.scope == "quick-recovery" {
		rec := m.quickRecovery
		if rec == nil || rec.busy {
			return false
		}
		switch id {
		case "quick-recovery.inspect":
			return rec.attempt.Next < len(rec.attempt.Commands)
		case "quick-recovery.previous", "quick-recovery.next":
			return rec.inspect
		case "quick-recovery.cancel":
			return true
		case "quick-recovery.confirm":
			return !rec.inspect && rec.decision != ""
		case "quick-recovery.applied", "quick-recovery.retry":
			return !rec.inspect && rec.decision == "" && rec.attempt.Next < len(rec.attempt.Commands)
		case "quick-recovery.discard":
			return !rec.inspect && rec.decision == ""
		}
		return false
	}
	if id == "issues.actionRecover" {
		return m.state == stateIssues && !m.issues.loading && m.issues.selectedIssueID() != ""
	}
	if id == "dashboard.actions" {
		return m.state == stateDashboard && m.dashboard.active == panelIssues &&
			!m.dashboard.loadingIssues && m.dashboard.loadingText == "" &&
			len(m.dashboard.issues) > 0 && len(m.dashboard.actionList()) > 0
	}
	if id == "detail-actions.fullView" {
		return m.state == stateDetail && m.detail.mode == modeActionSelect && !m.detail.loading
	}
	if action.scope == "dashboard-actions" {
		switch m.state {
		case stateDashboard:
			return m.dashboard.actionMode && m.dashboard.loadingText == "" && len(m.dashboard.actionList()) > 0
		case stateIssues:
			return m.issues.actionMode && !m.issues.loading && len(m.issues.actionList()) > 0
		case stateDetail:
			return m.detail.mode == modeActionSelect && !m.detail.loading
		}
		return false
	}
	if id == "dashboard.actionRecover" {
		return m.state == stateDashboard && m.dashboard.active == panelIssues && !m.dashboard.loadingIssues && len(m.dashboard.issues) > 0
	}
	if id == "detail.actionRecover" {
		return m.state == stateDetail && m.detail.mode == modeNormal && !m.detail.loading && m.detail.issue != nil
	}
	if action.scope == "picker" {
		return m.pickerActionAvailable(id)
	}
	if action.scope == "issue-sort" {
		return m.state == stateIssues && m.issues.sortMode
	}
	if action.scope == "calendar" {
		return m.state == stateForm && m.form.dateOpen && !m.form.loading
	}
	if m.state == stateGitHub {
		if action.scope == "global" {
			switch id {
			case "global.help":
				if m.github.composer != reviewNoComposer || m.github.findActive || m.github.confirm != "" || m.github.busy {
					return m.modifiedHelpHint() != ""
				}
				return true
			case "global.commands":
				return m.github.ref.Number != 0 && m.github.composer == reviewNoComposer &&
					m.github.confirm == "" && !m.github.busy && !m.github.findActive
			default:
				return false
			}
		}
		return m.github.actionAvailable(id)
	}

	if action.scope == "global" {
		if m.state == stateWelcome {
			return id == "global.github" || (id == "global.help" && m.modifiedHelpHint() != "")
		}
		if m.childOwnsKeyboard() || m.isAnyInputFocused() || m.paletteShow || m.savedShow || m.searchShow {
			return id == "global.help" && m.modifiedHelpHint() != ""
		}
		return true
	}
	if action.scope == "navigation" && m.state == stateIssues && m.issues.sortMode {
		switch id {
		case "navigation.up", "navigation.down", "navigation.left", "navigation.right":
			return true
		default:
			return false
		}
	}
	if action.scope == "navigation" {
		return m.state != stateWelcome && m.state != stateForm &&
			!m.childOwnsKeyboard() && !m.isAnyInputFocused()
	}
	if action.scope == "detail" {
		if m.state != stateDetail || m.detail.mode != modeNormal ||
			m.detail.filepickerActive || m.detail.loading || m.detail.issue == nil {
			return false
		}
		switch id {
		case "detail.attachmentRecover":
			return m.detail.attachmentUnknown
		case "detail.delete":
			return m.detail.activeViewport == 2 && m.detail.selectedLinkCanDelete() ||
				m.detail.activeViewport == 3 && len(m.detail.issue.Attachments) > 0
		case "detail.activityFilter":
			return m.detail.activeViewport == 1 && m.cfg != nil
		case "detail.quickActions":
			return true // The menu also owns Toggle Full View without custom actions.
		case "detail.toggleMarkdown":
			return m.cfg != nil
		}
		return true
	}
	if action.scope == "comment" {
		return m.state == stateDetail && (m.detail.mode == modeCommentInput || m.detail.mode == modeCommentEdit) && !m.detail.loading && !m.detail.commentRetryConfirm
	}
	if action.scope == "work-entry" {
		if m.state != stateDetail || m.detail.mode != modeTrackTime || m.detail.trackTypePickerOpen {
			return false
		}
		switch id {
		case "work-entry.submit":
			return !m.detail.workIntentUnknown && !m.detail.workRecoveryConfirm && m.detail.trackTypesLoaded && m.detail.trackTypesError == ""
		case "work-entry.acknowledge":
			return m.detail.workIntentUnknown && !m.detail.workRecoveryConfirm
		case "work-entry.cancel":
			return !m.detail.workRecoveryConfirm
		}
		return false
	}
	if action.scope == "work-type" {
		return m.state == stateDetail && m.detail.mode == modeTrackTime &&
			m.detail.trackTypePickerOpen && !m.detail.workIntentUnknown
	}
	if action.scope == "link-type" {
		return m.state == stateDetail && m.detail.mode == modeLinkTypeSelect
	}
	if action.scope == "link-target" {
		return m.state == stateDetail && m.detail.mode == modeLinkIssueSearch
	}
	if action.scope == "saved" {
		if !m.savedShow {
			return false
		}
		if id == "saved.cancel" {
			return true
		}
		if id == "saved.refresh" {
			return !m.savedLoading
		}
		return !m.savedLoading && m.savedErr == nil && len(m.filteredSavedSearches()) > 0
	}
	if action.scope == "field-picker" {
		if m.state != stateDetail || m.detail.loading {
			return false
		}
		switch m.detail.mode {
		case modeFieldList, modeFieldValue, modeFieldText:
			switch id {
			case "field-picker.previous", "field-picker.next":
				return m.detail.mode != modeFieldText
			case "field-picker.clear":
				return m.detail.mode != modeFieldList
			case "field-picker.toggle":
				return m.detail.mode == modeFieldValue && m.detail.editField.Multi
			default:
				return true
			}
		}
		return false
	}
	if action.scope == "form" {
		if m.state != stateForm || m.form.loading ||
			m.form.filepickerActive || m.form.projectPickerOpen ||
			m.form.choiceOpen || m.form.dateOpen || m.form.errPopupShow ||
			m.form.confirmRetry || m.form.discardPrompt {
			return false
		}
		if id == "form.editor" || id == "form.attach" {
			return m.form.focusIndex == fieldDescription
		}
		return true
	}
	if action.scope != string(m.state) {
		return false
	}
	if m.childOwnsKeyboard() || m.isAnyInputFocused() {
		return false
	}
	return true
}

func (m AppModel) pickerActionAvailable(id string) bool {
	if m.paletteShow {
		return id != "picker.toggle" && (id != "picker.open" || len(m.paletteItems()) > 0)
	}
	if m.searchShow {
		return id != "picker.toggle" && (id != "picker.open" || (!m.searchLoading && len(m.searchResults) > 0))
	}
	if m.state == stateForm && !m.form.loading {
		if m.form.projectPickerOpen {
			return id != "picker.toggle" && (id != "picker.open" || len(m.form.filteredProjects()) > 0)
		}
		if m.form.choiceOpen {
			fields := m.form.applicableChoiceFields()
			if m.form.choiceFieldIndex >= len(fields) {
				return id == "picker.cancel"
			}
			if id == "picker.toggle" {
				return !ytcli.IsScalarField(fields[m.form.choiceFieldIndex].ValueType) && len(m.form.filteredChoiceOptions()) > 0
			}
			if id == "picker.tab" || id == "picker.previous" || id == "picker.next" {
				return !ytcli.IsScalarField(fields[m.form.choiceFieldIndex].ValueType)
			}
			return true
		}
	}
	if m.state == stateIssues && m.issues.schemaFilterOpen {
		if id == "picker.cancel" {
			return true
		}
		if m.issues.schemaFilterErr != nil || m.issues.schemaFilterStage == "loading" {
			return false
		}
		return id != "picker.toggle" || m.issues.schemaFilterStage == "values"
	}
	return false
}

func (m AppModel) helpScopes() []string {
	if (m.state == stateDashboard && m.dashboard.actionMode) ||
		(m.state == stateIssues && m.issues.actionMode) ||
		(m.state == stateDetail && m.detail.mode == modeActionSelect) {
		return []string{"global", "dashboard-actions"}
	}
	if m.quickRecovery != nil {
		return []string{"global", "quick-recovery"}
	}
	if m.paletteShow || m.searchShow ||
		(m.state == stateForm && (m.form.projectPickerOpen || m.form.choiceOpen)) ||
		(m.state == stateIssues && m.issues.schemaFilterOpen) {
		return []string{"global", "picker"}
	}
	if m.state == stateForm && m.form.dateOpen {
		return []string{"global", "calendar"}
	}
	if m.savedShow {
		return []string{"global", "saved"}
	}
	if m.state == stateGitHub {
		if m.github.composer != reviewNoComposer || m.github.confirm != "" || m.github.findActive || m.github.busy {
			return []string{"global"}
		}
		scopes := []string{"global", "github", "navigation"}
		if child := m.github.actionScope(); child != "github" {
			scopes = append(scopes, child)
		}
		return scopes
	}
	if m.state == stateDetail {
		if m.detail.mode == modeCommentInput || m.detail.mode == modeCommentEdit {
			return []string{"global", "comment"}
		}
		if m.detail.mode == modeTrackTime && !m.detail.trackTypePickerOpen {
			return []string{"global", "work-entry"}
		}
		if m.detail.mode == modeTrackTime && m.detail.trackTypePickerOpen {
			return []string{"global", "work-type"}
		}
		switch m.detail.mode {
		case modeFieldList, modeFieldValue, modeFieldText:
			return []string{"global", "field-picker"}
		case modeLinkTypeSelect:
			return []string{"global", "link-type"}
		case modeLinkIssueSearch:
			return []string{"global", "link-target"}
		case modeNormal:
		default:
			return []string{"global"}
		}
	}
	if m.state == stateIssues && m.issues.sortMode {
		return []string{"global", "issue-sort", "navigation"}
	}
	if m.state == stateForm {
		return []string{"global", "form"}
	}
	if m.childOwnsKeyboard() {
		return []string{"global"}
	}
	return []string{"global", string(m.state), "navigation"}
}
