package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"time"
)

func (m *detailModel) loadUsersForCommentCmd() tea.Cmd {
	pc := m.issueProjectCode()
	client := m.client.Snapshot()
	request := m.nextAuxRequest()
	return func() tea.Msg {
		var users []ytcli.User
		if pc != "" {
			users, _ = client.ListProjectMembers(pc)
		}
		if len(users) == 0 {
			users, _ = client.ListUsers()
		}
		return usersForMentionLoadedMsg{request: request, users: users}
	}
}

func (m *detailModel) resetMentionState() {
	m.mentionUsers = nil
	m.mentionFiltered = nil
	m.mentionCursor = 0
	m.mentionActive = false
	m.mentionStart = 0
}

func (m *detailModel) updateMentionSuggestions() {
	active, start, query := detectMentionQuery(m.commentInput)
	m.mentionActive = active
	m.mentionStart = start
	if !active || len(m.mentionUsers) == 0 {
		m.mentionFiltered = nil
		m.mentionCursor = 0
		return
	}
	m.mentionFiltered = filterUsersByQuery(m.mentionUsers, query, 8)
	if m.mentionCursor >= len(m.mentionFiltered) {
		m.mentionCursor = 0
	}
}

func (m *detailModel) applySelectedMention() bool {
	if !m.mentionActive || len(m.mentionFiltered) == 0 || m.mentionCursor < 0 || m.mentionCursor >= len(m.mentionFiltered) {
		return false
	}
	selected := m.mentionFiltered[m.mentionCursor]
	if selected.Login == "" {
		return false
	}
	m.commentInput = insertMentionInTextarea(m.commentInput, m.mentionStart, selected.Login)
	m.updateMentionSuggestions()
	return true
}

func (m detailModel) handleCommentInputKey(msg tea.KeyMsg) (detailModel, tea.Cmd) {
	// Ignore repeated submit keys while the previous request is in flight.
	// A comment POST must never be fired twice by keyboard auto-repeat.
	if m.loading {
		return m, nil
	}
	var cmd tea.Cmd
	isEdit := m.mode == modeCommentEdit

	switch {
	case msg.String() == "up":
		if m.mentionActive && len(m.mentionFiltered) > 0 {
			m.mentionCursor--
			if m.mentionCursor < 0 {
				m.mentionCursor = len(m.mentionFiltered) - 1
			}
			return m, nil
		}
	case msg.String() == "down":
		if m.mentionActive && len(m.mentionFiltered) > 0 {
			m.mentionCursor++
			if m.mentionCursor >= len(m.mentionFiltered) {
				m.mentionCursor = 0
			}
			return m, nil
		}
	case msg.String() == "tab":
		if m.applySelectedMention() {
			return m, nil
		}
	case msg.String() == "ctrl+v" || msg.String() == "ctrl+shift+v" || msg.String() == "ctrl+V":
		imgBytes, contentType, err := getClipboardImage()
		if err == nil && len(imgBytes) > 0 {
			ext := "png"
			if contentType == "image/jpeg" {
				ext = "jpg"
			}
			filename := fmt.Sprintf("pasted-image-%s-%d.%s", time.Now().Format("20060102-150405"), len(m.pastedCommentImages)+1, ext)
			m.pastedCommentImages = append(m.pastedCommentImages, SelectedFile{
				Name:        filename,
				Bytes:       imgBytes,
				ContentType: contentType,
			})
			m.commentInput.InsertString(fmt.Sprintf("![%s](%s)", filename, filename))
			m.updateMentionSuggestions()
			return m, nil
		} else if err != nil {
			m.err = err
			m.errPopupShow = true
		}
	case m.modalMatches("comment.attach", msg.String()):
		m.filepickerActive = true
		h := m.height - 14
		if h < 4 {
			h = 4
		}
		m.filepicker.SetHeight(h)
		return m, m.filepicker.Init()
	case m.modalMatches("comment.editor", msg.String()):
		return m, m.openEditorCmd(m.commentInput.Value(), false)
	case msg.String() == "enter" || msg.String() == "alt+enter":
		if m.applySelectedMention() {
			return m, nil
		}
		m.commentInput.InsertString("\n")
		m.updateMentionSuggestions()
		return m, nil
	case m.modalMatches("comment.submit", msg.String()):
		if m.commentUncertain {
			m.commentRetryConfirm = true
			return m, nil
		}
		val := m.commentInput.Value()
		if strings.TrimSpace(val) == "" {
			m.err = fmt.Errorf("enter a comment before submitting")
			m.errPopupShow = true
			return m, nil
		}
		if isEdit {
			if len(m.activities) > 0 && m.commentsCursor >= 0 && m.commentsCursor < len(m.activities) {
				commentID := m.activities[m.commentsCursor].GetCommentID()
				if commentID == "" {
					m.err = fmt.Errorf("selected activity has no editable comment")
					m.errPopupShow = true
					return m, nil
				}
				if val == m.commentInitialText {
					if len(m.pastedCommentImages) == 0 {
						if err := m.clearCommentDraft(); err != nil {
							m.showCommentDraftError(err)
							return m, nil
						}
						m.mode = modeNormal
						m.commentInput.Blur()
						m.resetMentionState()
						return m, nil
					}
					// Attachments still need an update, but must not rewrite
					// the text from its sanitized editor preview.
					val = m.activities[m.commentsCursor].GetCommentText()
				}
				if err := m.beginCommentSubmission(); err != nil {
					m.showCommentDraftError(err)
					return m, nil
				}
				m.loading = true
				images := append([]SelectedFile(nil), m.pastedCommentImages...)
				return m, submitCommentCmd(m.client.Snapshot(), m.issue.IDReadable, commentID, val, images, m.requestIdentity())
			}
			return m, nil
		}
		if err := m.beginCommentSubmission(); err != nil {
			m.showCommentDraftError(err)
			return m, nil
		}
		m.loading = true
		images := append([]SelectedFile(nil), m.pastedCommentImages...)
		return m, submitCommentCmd(m.client.Snapshot(), m.issue.IDReadable, "", val, images, m.requestIdentity())
	case m.modalMatches("comment.cancel", msg.String()):
		if m.mentionActive && len(m.mentionFiltered) > 0 {
			m.mentionActive = false
			m.mentionFiltered = nil
			m.mentionCursor = 0
			return m, nil
		}
		if err := m.persistCommentDraft(); err != nil {
			m.showCommentDraftError(err)
			return m, nil
		}
		m.mode = modeNormal
		m.resetMentionState()
		m.commentInput.Blur()
		if m.hasCommentDraft() {
			m.statusMessage = "Comment draft saved · c to continue"
		}
		return m, nil
	}

	m.commentInput, cmd = m.commentInput.Update(msg)
	m.updateMentionSuggestions()
	return m, cmd
}

func (m detailModel) renderCommentActionView(title string) string {
	var parts []string
	if m.commentDraftRestored {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleSubtext.Render("Unfinished comment draft restored"))
	}
	if m.commentUncertain {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleErrorMessage.Render("Post outcome unknown: verify before retry"))
	}
	if m.commentDraftWarning != "" {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleErrorMessage.Render(terminalLine(m.commentDraftWarning)))
	}
	parts = append(parts, title, "", m.commentInput.View())
	if m.mentionActive && len(m.mentionFiltered) > 0 {
		parts = append(parts, "")
		parts = append(parts, renderAssigneeSuggestions(m.mentionFiltered, m.mentionCursor))
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorCyan)).
		Width(max(12, m.width-9)).
		Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}
