package ui

import (
	"errors"
	"fmt"
)

type commentDraft struct {
	Version   int            `json:"version"`
	Text      string         `json:"text"`
	Images    []SelectedFile `json:"images,omitempty"`
	Uncertain bool           `json:"outcome_unknown,omitempty"`
}

func (m *detailModel) openCommentDraft(commentID string) {
	m.commentDraftServer = ""
	m.commentDraftTarget = ""
	m.commentDraftRestored = false
	m.commentDraftPersisted = false
	m.commentUncertain = false
	m.commentRetryConfirm = false
	m.commentDraftUnavailable = false
	m.commentDraftWarning = ""
	m.commentDraftRevision++
	m.commentPersistRevision = ""
	if m.client == nil || m.issue == nil || m.client.GetConfiguredBaseURL() == "" {
		return
	}
	m.commentDraftServer = m.client.AccountStorageKey()
	m.commentDraftTarget = m.issue.IDReadable + ":" + commentID
	var recovered commentDraft
	exists, revision, err := loadDraftVersion(m.commentDraftServer, "comment", m.commentDraftTarget, &recovered)
	if err != nil {
		m.commentDraftUnavailable = true
		m.commentDraftWarning = fmt.Sprintf("Cannot recover existing comment draft: %v", err)
	} else {
		m.commentPersistRevision = revision
		if exists {
			if recovered.Version != 1 {
				m.commentDraftUnavailable = true
				m.commentDraftWarning = "Comment draft version is not supported"
			} else {
				m.commentInput.SetValue(recovered.Text)
				m.pastedCommentImages = append([]SelectedFile(nil), recovered.Images...)
				m.commentUncertain = recovered.Uncertain
				m.commentDraftRestored = true
				m.commentDraftPersisted = true
			}
		}
	}
}
func (m detailModel) hasCommentDraft() bool {
	return m.commentDraftTarget != "" &&
		(m.commentUncertain || m.commentInput.Value() != m.commentInitialText || len(m.pastedCommentImages) > 0)
}
func (m *detailModel) persistCommentDraft() error {
	if m.commentDraftUnavailable || m.commentDraftTarget == "" {
		return nil
	}
	if !m.hasCommentDraft() {
		if !m.commentDraftPersisted {
			return nil
		}
		if err := deleteDraftVersion(m.commentDraftServer, "comment", m.commentDraftTarget, &m.commentPersistRevision); err != nil {
			return err
		}
		m.commentDraftPersisted = false
		return nil
	}
	if err := saveDraftVersion(m.commentDraftServer, "comment", m.commentDraftTarget, commentDraft{
		Version: 1, Text: m.commentInput.Value(),
		Images:    append([]SelectedFile(nil), m.pastedCommentImages...),
		Uncertain: m.commentUncertain,
	}, &m.commentPersistRevision); err != nil {
		return err
	}
	m.commentDraftPersisted = true
	return nil
}
func (m *detailModel) clearCommentDraft() error {
	if m.commentDraftUnavailable || m.commentDraftTarget == "" {
		return nil
	}
	err := deleteDraftVersion(m.commentDraftServer, "comment", m.commentDraftTarget, &m.commentPersistRevision)
	if err == nil {
		m.commentDraftTarget = ""
		m.commentDraftRevision++
		m.commentDraftRestored = false
		m.commentDraftPersisted = false
	}
	return err
}

type commentDraftTick struct {
	Target   string
	Revision uint64
}

func (m *detailModel) showCommentDraftError(err error) {
	if err != nil {
		m.err = err
		m.errPopupShow = true
		m.commentDraftWarning = err.Error()
	} else {
		m.commentDraftWarning = ""
	}
}

// A process crash or lost HTTP acknowledgement must not make a second POST
// look like the first attempt. Store the uncertain outcome before the write.
func (m *detailModel) beginCommentSubmission() error {
	if m.commentDraftUnavailable || m.commentDraftTarget == "" ||
		m.client == nil || m.client.AccountStorageKey() == "" {
		return errors.New("comment recovery storage is unavailable; cannot safely submit")
	}
	m.commentUncertain = true
	if err := m.persistCommentDraft(); err != nil {
		m.commentUncertain = false
		return fmt.Errorf("cannot record comment submission before sending: %w", err)
	}
	return nil
}
