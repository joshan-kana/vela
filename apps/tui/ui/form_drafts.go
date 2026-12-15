package ui

import (
	"fmt"
	"sort"
	"strings"
)

// Issue drafts belong to a route within one YouTrack server. Saved field names
// and values are server data, never defaults for unrelated projects.
type issueFormDraft struct {
	Version     int                 `json:"version"`
	Project     string              `json:"project,omitempty"`
	Summary     string              `json:"summary"`
	Description string              `json:"description"`
	Assignee    string              `json:"assignee,omitempty"`
	Type        string              `json:"type,omitempty"`
	Priority    string              `json:"priority,omitempty"`
	Choices     map[string][]string `json:"choices,omitempty"`
	Scalars     map[string]string   `json:"scalars,omitempty"`
	Dates       map[string]*int64   `json:"dates,omitempty"`
	Images      []SelectedFile      `json:"images,omitempty"`
	Uncertain   bool                `json:"outcome_unknown,omitempty"`
}

func (m formModel) draftSnapshot() issueFormDraft {
	draft := issueFormDraft{
		Version: 1, Project: m.getSelectedProjectCode(),
		Summary: m.summaryInput.Value(), Description: m.descTextArea.Value(),
		Assignee: m.assigneeInput.Value(),
		Choices:  map[string][]string{}, Scalars: map[string]string{}, Dates: map[string]*int64{},
		Images:    append([]SelectedFile(nil), m.pastedImages...),
		Uncertain: m.uncertainSubmission,
	}
	if m.typeIndex >= 0 && m.typeIndex < len(m.getTypes()) {
		draft.Type = m.getTypes()[m.typeIndex]
	}
	if m.priorityIndex >= 0 && m.priorityIndex < len(m.getPriorities()) {
		draft.Priority = m.getPriorities()[m.priorityIndex]
	}
	for field, selected := range m.choiceSelected {
		for value, active := range selected {
			if active {
				draft.Choices[field] = append(draft.Choices[field], value)
			}
		}
		sort.Strings(draft.Choices[field])
	}
	for field, value := range m.scalarSelected {
		draft.Scalars[field] = value
	}
	for field, date := range m.dateSelected {
		if date != nil {
			copy := *date
			draft.Dates[field] = &copy
		}
	}
	return draft
}

func (m *formModel) prepareDraft(target string) {
	m.draftServer = ""
	m.draftTarget = ""
	m.draftPending = nil
	m.draftRestored = false
	m.draftUnavailable = false
	m.draftWarning = ""
	m.draftRevision = 0
	m.draftPersistRevision = ""
	if m.client == nil || m.client.GetConfiguredBaseURL() == "" {
		return
	}
	m.draftServer = m.client.AccountStorageKey()
	if target == "" {
		target = "create:global"
	}
	if target != "create:global" && !isFormDraftRoute(target) {
		target = "create:" + target
	}
	m.draftTarget = target
	var recovered issueFormDraft
	exists, revision, err := loadDraftVersion(m.draftServer, "issue", m.draftTarget, &recovered)
	if err != nil {
		m.draftUnavailable = true
		m.draftWarning = fmt.Sprintf("Cannot recover existing issue draft: %v", err)
	} else {
		m.draftPersistRevision = revision
		if exists {
			if recovered.Version != 1 {
				m.draftUnavailable = true
				m.draftWarning = "Existing issue draft has an unsupported format"
			} else {
				m.draftPending = &recovered
			}
		}
	}
}
func isFormDraftRoute(route string) bool {
	return strings.HasPrefix(route, "edit:") ||
		strings.HasPrefix(route, "clone:") || strings.HasPrefix(route, "create:")
}

func (m *formModel) applyPendingDraft() {
	draft := m.draftPending
	if draft == nil || m.draftUnavailable || m.loading {
		return
	}
	project := m.getSelectedProjectCode()
	if project == "" || !m.projectFieldsSeen[project] {
		return
	}
	if !m.isEdit && draft.Project != "" && draft.Project != project {
		return // Project chooser has not selected this draft's project yet.
	}
	m.summaryInput.SetValue(draft.Summary)
	m.descTextArea.SetValue(draft.Description)
	m.assigneeInput.SetValue(draft.Assignee)
	m.setTypeByValue(draft.Type)
	m.setPriorityByValue(draft.Priority)
	for _, field := range m.choiceFieldsForProject() {
		if selected, ok := draft.Choices[field.Name]; ok {
			copied := map[string]bool{}
			for _, value := range selected {
				copied[value] = true
			}
			m.choiceSelected[field.Name] = copied
		}
		if value, ok := draft.Scalars[field.Name]; ok {
			m.scalarSelected[field.Name] = value
		}
		if date, ok := draft.Dates[field.Name]; ok {
			if date != nil {
				copy := *date
				m.dateSelected[field.Name] = &copy
			} else {
				m.dateSelected[field.Name] = nil
			}
		}
	}
	m.pastedImages = append([]SelectedFile(nil), draft.Images...)
	m.uncertainSubmission = draft.Uncertain
	m.draftPending = nil
	m.draftRestored = true
}

func (m *formModel) persistDraft() error {
	if m.draftTarget == "" || m.draftUnavailable || m.draftPending != nil {
		return nil
	}
	return saveDraftVersion(m.draftServer, "issue", m.draftTarget, m.draftSnapshot(), &m.draftPersistRevision)
}
func (m *formModel) clearDraft() error {
	if m.draftTarget == "" || m.draftUnavailable {
		return nil
	}
	return deleteDraftVersion(m.draftServer, "issue", m.draftTarget, &m.draftPersistRevision)
}

type issueDraftTick struct {
	Target   string
	Revision uint64
}
