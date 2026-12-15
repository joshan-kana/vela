package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

// submitForm owns create/edit validation and the write command. The caller
// checks active input and dialog ownership before requesting submission.
func (m formModel) submitForm() (formModel, tea.Cmd) {
	if m.loading {
		return m, nil
	}
	if m.uncertainSubmission {
		m.confirmRetry = true
		return m, nil
	}
	var proj string
	if len(m.projects) > 0 {
		proj = m.projects[m.projectIndex].ShortName
	} else {
		proj = m.initialProjectCode
	}

	sum := m.summaryInput.Value()
	if proj == "" || sum == "" {
		m.err = fmt.Errorf("project and summary fields are required")
		m.errPopupShow = true
		return m, nil
	}
	if !m.projectFieldsSeen[proj] {
		m.err = fmt.Errorf("project fields have not loaded yet")
		m.errPopupShow = true
		return m, nil
	}

	selectedChoices, choiceErr := m.validatedChoiceFields()
	if choiceErr != nil {
		m.err = choiceErr
		m.errPopupShow = true
		return m, nil
	}
	if !m.isEdit {
		if m.draftUnavailable || m.draftTarget == "" || m.draftPending != nil {
			m.err = fmt.Errorf("issue recovery storage is unavailable; cannot safely create")
			m.errPopupShow = true
			return m, nil
		}
		m.uncertainSubmission = true
		if err := m.persistDraft(); err != nil {
			m.uncertainSubmission = false
			m.err = fmt.Errorf("cannot record issue creation before sending: %w", err)
			m.errPopupShow = true
			return m, nil
		}
	}
	m.loading = true
	m.err = nil
	if m.isEdit {
		var newSummary, newDescription *string
		if sum != m.initialSummary {
			value := sum
			newSummary = &value
		}
		if description := m.descTextArea.Value(); description != m.initialDescription {
			value := description
			newDescription = &value
		}
		assignee := ""
		if m.assigneeInput.Value() != m.initialAssignee {
			assignee = m.assigneeForSubmission()
			if assignee == "" {
				assignee = "unassigned"
			}
		}
		expectedUpdated := int64(0)
		if m.choiceIssue != nil {
			expectedUpdated = m.choiceIssue.Updated
		}
		changes := ytcli.IssueChanges{ExpectedUpdated: expectedUpdated, Summary: newSummary, Description: newDescription, Assignee: assignee, Fields: selectedChoices}
		client := m.client.Snapshot()
		pasted := m.pastedImages
		return m, func() tea.Msg {
			err := client.UpdateIssueChanges(m.editKey, changes)
			if err != nil {
				return formSubmittedMsg{generation: m.generation, issueID: m.editKey, err: err}
			}
			uploaded, uploadErr := uploadSelectedFiles(client, m.editKey, pasted)
			if uploadErr != nil {
				return formSubmittedMsg{generation: m.generation, issueID: m.editKey, baseSaved: true, uploaded: uploaded, err: uploadErr}
			}
			return formSubmittedMsg{generation: m.generation, issueID: m.editKey, err: nil}
		}
	} else {
		client := m.client.Snapshot()
		pasted := m.pastedImages
		isClone := m.isClone
		cloneIssueID := m.cloneIssueID
		return m, func() tea.Msg {
			id, err := client.CreateIssue(
				proj,
				sum,
				m.descTextArea.Value(),
				"",
				"",
				m.assigneeForSubmission(),
				selectedChoices...,
			)
			if err != nil {
				return formSubmittedMsg{generation: m.generation, issueID: id, err: err}
			}
			// If we are cloning, add a link pointing from the new issue to the original issue
			if isClone && cloneIssueID != "" {
				if linkErr := client.LinkClonedIssue(id, cloneIssueID); linkErr != nil {
					return formSubmittedMsg{generation: m.generation, issueID: id, baseSaved: true, err: fmt.Errorf("failed to link cloned issue: %w", linkErr)}
				}
			}
			uploaded, uploadErr := uploadSelectedFiles(client, id, pasted)
			if uploadErr != nil {
				return formSubmittedMsg{generation: m.generation, issueID: id, baseSaved: true, uploaded: uploaded, err: uploadErr}
			}
			return formSubmittedMsg{generation: m.generation, issueID: id, err: nil}
		}
	}
}
