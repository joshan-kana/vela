package ui

import (
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m githubModel) actionScope() string {
	if m.inDiff {
		return "github-diff"
	}
	if m.inThread {
		return "github-thread"
	}
	if m.pane == reviewDraft {
		return "github-draft"
	}
	return "github"
}

// Action visibility agrees with the real mutation guards. A closed PR may
// still be browsed, but it does not advertise operations that cannot succeed.
func (m githubModel) actionAvailable(id string) bool {
	if m.inDiff || m.inThread {
		switch id {
		case "github.overview", "github.files", "github.commits", "github.threads",
			"github.checks", "github.conversation", "github.draft", "github.find",
			"github.approve", "github.requestChanges", "github.submitReview",
			"github.merge", "github.toggleDraft":
			return false
		}
	}
	switch id {
	case "github.verifyOutcome":
		return m.uncertain != "" && !m.busy
	case "github.approve", "github.requestChanges":
		return m.reviewCanWrite() == nil && m.pull != nil &&
			!strings.EqualFold(m.pull.User.Login, m.account)
	case "github.submitReview":
		return m.reviewCanWrite() == nil
	case "github.diff.comment":
		if m.reviewCanWrite() != nil || !m.inDiff ||
			m.selected < 0 || m.selected >= len(m.diff) {
			return false
		}
		line := m.diff[m.selected]
		return line.number > 0 && line.side != ""
	case "github.merge":
		return m.reviewCanWrite() == nil && !m.pull.Draft &&
			m.pull.Mergeable != nil && *m.pull.Mergeable &&
			(m.pull.MergeableState == "" || m.pull.MergeableState == "clean")
	case "github.toggleDraft":
		return m.reviewCanWrite() == nil && m.pull.NodeID != ""
	case "github.mergeMethod":
		return m.reviewCanWrite() == nil && !m.pull.Draft
	case "github.thread.reply":
		return m.inThread && m.reviewCanWrite() == nil &&
			m.loaded["review-comments"] && m.threadReplyID() > 0
	case "github.thread.openDiff":
		return m.inThread && m.threadIndex >= 0 && m.threadIndex < len(m.threads) &&
			!m.threads[m.threadIndex].IsOutdated && m.threads[m.threadIndex].Line != nil
	case "github.thread.resolve":
		if !m.inThread || m.reviewCanWrite() != nil ||
			m.threadIndex < 0 || m.threadIndex >= len(m.threads) {
			return false
		}
		thread := m.threads[m.threadIndex]
		if thread.IsResolved {
			return thread.ViewerCanUnresolve
		}
		return thread.ViewerCanResolve
	case "github.draft.edit", "github.draft.remove":
		_, ok := m.selectedDraftItem()
		return m.pane == reviewDraft && ok
	case "github.draft.jump":
		item, ok := m.selectedDraftItem()
		return m.pane == reviewDraft && ok && m.canJumpToDraft(item)
	case "github.draft.removeAll":
		return m.pane == reviewDraft && len(m.draft.Pending) > 0
	case "github.find":
		return m.pane == reviewFiles || m.pane == reviewCommits ||
			m.pane == reviewThreads || m.pane == reviewChecks
	case "github.clearFilter":
		return m.filterQuery != ""
	case "github.signIn":
		return m.account == ""
	}
	return true
}

// Reply only to a REST comment ID we have actually verified as belonging to
// the selected GraphQL thread. The first GraphQL node need not be on this page.
func (m githubModel) threadReplyID() int64 {
	if !m.inThread || m.threadIndex < 0 || m.threadIndex >= len(m.threads) {
		return 0
	}
	for _, node := range m.threads[m.threadIndex].Comments.Nodes {
		for _, comment := range m.reviewComments {
			if node.ID != "" && node.ID == comment.NodeID && comment.ID > 0 {
				return comment.ID
			}
		}
	}
	return 0
}

func (m *githubModel) reviewCanWrite() error {
	if m.uncertain != "" {
		return errors.New("a previous GitHub operation may have succeeded; inspect GitHub, then use u to acknowledge before retrying")
	}
	if m.busy {
		return errors.New("GitHub is processing another operation")
	}
	if m.pull == nil || m.pull.State != "open" || m.pull.Head.SHA == "" {
		return errors.New("this pull request cannot be reviewed without an open, current head")
	}
	if m.account == "" {
		return errors.New("GitHub account is not connected; sign in with the GitHub CLI")
	}
	if m.draft.HeadSHA != "" && m.draft.HeadSHA != m.pull.Head.SHA && len(m.draft.Pending) > 0 {
		return errors.New("the pull request changed; inspect or discard old inline comments before submitting")
	}
	return nil
}

func (m *githubModel) performAction(id string) (githubModel, tea.Cmd) {
	if id == "github.verifyOutcome" && m.uncertain != "" && m.confirm == "" && !m.busy {
		m.confirm = "verify-outcome"
		return *m, nil
	}
	if m.composer != reviewNoComposer || m.confirm != "" || m.busy {
		return *m, nil
	}
	if m.ref.Number == 0 && id != "github.signIn" && id != "github.open" {
		return *m, nil
	}
	switch id {
	case "github.verifyOutcome":
		if m.uncertain != "" {
			m.confirm = "verify-outcome"
		}
		return *m, nil
	case "github.overview", "github.files", "github.commits", "github.threads", "github.checks", "github.conversation", "github.draft":
		pane := map[string]reviewPane{
			"github.overview":     reviewOverview,
			"github.files":        reviewFiles,
			"github.commits":      reviewCommits,
			"github.threads":      reviewThreads,
			"github.checks":       reviewChecks,
			"github.conversation": reviewConversation,
			"github.draft":        reviewDraft,
		}[id]
		if m.inDiff || m.inThread {
			return *m, nil
		}
		cmd := m.showPane(pane)
		return *m, cmd
	case "github.draft.edit":
		if m.pane == reviewDraft {
			m.editSelectedDraft()
		}
		return *m, nil
	case "github.draft.remove":
		if m.pane == reviewDraft {
			m.discardSelectedDraft()
		}
		return *m, nil
	case "github.draft.jump":
		if m.pane == reviewDraft {
			return *m, m.jumpToSelectedDraft()
		}
		return *m, nil
	case "github.draft.removeAll":
		if m.pane != reviewDraft || len(m.draft.Pending) == 0 {
			return *m, nil
		}
		m.confirm = "discard-all-pending"
		return *m, nil
	case "github.find":
		m.openFilter()
		return *m, nil
	case "github.clearFilter":
		m.clearFilter()
		return *m, nil
	case "github.refresh":
		if err := m.saveDraft(); err != nil {
			m.err = err
			return *m, nil
		}
		cmd := m.open(m.ref.String())
		return *m, cmd
	case "github.signIn":
		if m.account != "" {
			m.status = "Signed in to GitHub as " + m.account
			return *m, nil
		}
		return *m, githubLoginCmd(m.generation, m.ref)
	case "github.open":
		if err := m.saveDraft(); err != nil {
			m.err = err
			return *m, nil
		}
		return *m, m.open("")
	case "github.approve", "github.requestChanges", "github.submitReview":
		if m.inDiff || m.inThread {
			return *m, nil
		}
		if (id == "github.approve" || id == "github.requestChanges") && !m.actionAvailable(id) {
			m.err = errors.New("GitHub does not permit authors to approve or request changes on their own pull requests")
			return *m, nil
		}
		if err := m.reviewCanWrite(); err != nil {
			m.err = err
			return *m, nil
		}
		event := map[string]string{
			"github.approve":        "APPROVE",
			"github.requestChanges": "REQUEST_CHANGES",
			"github.submitReview":   "COMMENT",
		}[id]
		m.beginComposer(reviewGeneralComposer, event)
		return *m, nil
	case "github.merge":
		if m.inDiff || m.inThread {
			return *m, nil
		}
		if err := m.reviewCanWrite(); err != nil {
			m.err = err
			return *m, nil
		}
		if m.pull.Draft {
			m.err = errors.New("mark this pull request ready before merging")
			return *m, nil
		}
		if m.pull.Mergeable == nil || !*m.pull.Mergeable || (m.pull.MergeableState != "" && m.pull.MergeableState != "clean") {
			m.err = errors.New("GitHub has not confirmed the pull request is eligible to merge")
			return *m, nil
		}
		m.confirm = "merge"
		return *m, nil
	case "github.mergeMethod":
		switch m.mergeMethod {
		case "squash":
			m.mergeMethod = "merge"
		case "merge":
			m.mergeMethod = "rebase"
		default:
			m.mergeMethod = "squash"
		}
		m.status = "Merge method: " + m.mergeMethod
		return *m, nil
	case "github.toggleDraft":
		if m.inDiff || m.inThread {
			return *m, nil
		}
		if err := m.reviewCanWrite(); err != nil {
			m.err = err
			return *m, nil
		}
		if m.pull.NodeID == "" {
			m.err = errors.New("GitHub did not provide the pull request's stable identity")
			return *m, nil
		}
		m.confirm = "draft"
		return *m, nil
	case "github.diff.previous", "github.diff.next":
		if !m.inDiff {
			return *m, nil
		}
		indices := m.visibleIndices()
		at := filteredIndex(indices, m.fileIndex)
		if id == "github.diff.previous" {
			at = max(0, at-1)
		} else {
			at = min(max(0, len(indices)-1), at+1)
		}
		if len(indices) == 0 {
			return *m, nil
		}
		m.fileIndex = indices[at]
		m.diff = parsePatch(m.files[m.fileIndex].Patch)
		m.selected = 0
		m.scroll = 0
		m.horizontal = 0
		m.status = fmt.Sprintf("File %d of %d", at+1, len(indices))
		return *m, nil
	case "github.diff.comment":
		if !m.inDiff || m.selected < 0 || m.selected >= len(m.diff) || m.fileIndex >= len(m.files) {
			return *m, nil
		}
		if err := m.reviewCanWrite(); err != nil {
			m.err = err
			return *m, nil
		}
		line := m.diff[m.selected]
		if line.number <= 0 || line.side == "" {
			m.err = errors.New("select an added, removed, or context line before commenting")
			return *m, nil
		}
		m.draft.Line = line.number
		m.draft.Side = line.side
		m.draft.FileIndex = m.fileIndex
		m.beginComposer(reviewInlineComposer, "")
		return *m, nil
	case "github.thread.openDiff":
		return *m, m.openThreadSource()
	case "github.thread.reply":
		if !m.inThread || m.threadIndex < 0 || m.threadIndex >= len(m.threads) {
			return *m, nil
		}
		if err := m.reviewCanWrite(); err != nil {
			m.err = err
			return *m, nil
		}
		if !m.loaded["review-comments"] {
			m.err = errors.New("review comment identities are still loading")
			return *m, nil
		}
		if m.threadReplyID() == 0 {
			m.err = fmt.Errorf("could not verify a reply target for %s", m.threads[m.threadIndex].Path)
			return *m, nil
		}
		m.beginComposer(reviewReplyComposer, "")
		return *m, nil
	case "github.thread.resolve":
		if !m.inThread || m.threadIndex < 0 || m.threadIndex >= len(m.threads) {
			return *m, nil
		}
		if err := m.reviewCanWrite(); err != nil {
			m.err = err
			return *m, nil
		}
		thread := m.threads[m.threadIndex]
		if !thread.IsResolved && !thread.ViewerCanResolve {
			m.err = errors.New("GitHub does not permit this account to resolve the selected thread")
			return *m, nil
		}
		if thread.IsResolved && !thread.ViewerCanUnresolve {
			m.err = errors.New("GitHub does not permit this account to reopen the selected thread")
			return *m, nil
		}
		m.confirm = "resolve"
		return *m, nil
	}
	return *m, nil
}
