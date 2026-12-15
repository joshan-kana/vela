package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type reviewDraftItemKind uint8

const (
	reviewPendingItem reviewDraftItemKind = iota
	reviewScratchItem
	reviewSummaryItem
)

type reviewDraftItem struct {
	kind   reviewDraftItemKind
	index  int
	target string
}

func (m githubModel) draftItems() []reviewDraftItem {
	items := make([]reviewDraftItem, 0, len(m.draft.Pending)+len(m.draft.Scratch)+1)
	for i := range m.draft.Pending {
		items = append(items, reviewDraftItem{kind: reviewPendingItem, index: i})
	}
	targets := make([]string, 0, len(m.draft.Scratch))
	for target, content := range m.draft.Scratch {
		if strings.TrimSpace(content) != "" {
			targets = append(targets, target)
		}
	}
	sort.Strings(targets)
	for _, target := range targets {
		items = append(items, reviewDraftItem{kind: reviewScratchItem, target: target})
	}
	if m.draft.Body != "" {
		items = append(items, reviewDraftItem{kind: reviewSummaryItem})
	}
	return items
}

func (m githubModel) selectedDraftItem() (reviewDraftItem, bool) {
	items := m.draftItems()
	if m.selected < 0 || m.selected >= len(items) {
		return reviewDraftItem{}, false
	}
	return items[m.selected], true
}

func (m githubModel) draftItemText(item reviewDraftItem) string {
	switch item.kind {
	case reviewPendingItem:
		return m.draft.Pending[item.index].Body
	case reviewScratchItem:
		return m.draft.Scratch[item.target]
	case reviewSummaryItem:
		return m.draft.Body
	}
	return ""
}

func (m githubModel) draftItemLabel(item reviewDraftItem) string {
	switch item.kind {
	case reviewPendingItem:
		pending := m.draft.Pending[item.index]
		return fmt.Sprintf("Queued · %s:%d (%s)", pending.Path, pending.Line, pending.Side)
	case reviewScratchItem:
		head, path, side, line, inline := parseInlineDraftTarget(item.target)
		if inline {
			suffix := ""
			if m.pull != nil && head != m.pull.Head.SHA {
				suffix = " · old head"
			}
			return fmt.Sprintf("Unfinished · %s:%d (%s)%s", path, line, side, suffix)
		}
		if strings.HasPrefix(item.target, "reply:") {
			return "Unfinished reply · " + strings.TrimPrefix(item.target, "reply:")
		}
		if item.target == "general" {
			return "Unfinished review summary"
		}
		return "Unfinished · " + item.target
	case reviewSummaryItem:
		return "Unsubmitted review summary"
	}
	return ""
}

func parseInlineDraftTarget(target string) (head, path, side string, line int, valid bool) {
	if !strings.HasPrefix(target, "inline:") {
		return "", "", "", 0, false
	}
	payload := strings.TrimPrefix(target, "inline:")
	split := strings.SplitN(payload, ":", 2)
	if len(split) != 2 || split[0] == "" {
		return "", "", "", 0, false
	}
	head, pathAndSide := split[0], split[1]
	last := strings.LastIndex(pathAndSide, ":")
	if last < 0 {
		return "", "", "", 0, false
	}
	line, err := strconv.Atoi(pathAndSide[last+1:])
	remaining := pathAndSide[:last]
	sideStart := strings.LastIndex(remaining, ":")
	if err != nil || line <= 0 || sideStart < 0 {
		return "", "", "", 0, false
	}
	path, side = remaining[:sideStart], remaining[sideStart+1:]
	return head, path, side, line, path != "" && (side == "LEFT" || side == "RIGHT")
}

func (m *githubModel) editSelectedDraft() {
	item, ok := m.selectedDraftItem()
	if !ok {
		return
	}
	if item.kind == reviewPendingItem {
		m.pendingEditIndex = item.index
		m.beginComposer(reviewPendingComposer, "")
		m.editor.SetValue(m.draft.Pending[item.index].Body)
		return
	}
	m.beginComposer(reviewScratchComposer, "")
	m.draftEditKind = item.kind
	m.draftEditTarget = item.target
	m.editor.SetValue(m.draftItemText(item))
}

func (m *githubModel) rememberScratchEditor() {
	if strings.TrimSpace(m.editor.Value()) == "" {
		// Clearing a field does not silently discard a recoverable draft.
		// The explicit Discard action owns deletion and confirmation.
		return
	}
	switch m.draftEditKind {
	case reviewScratchItem:
		if m.draft.Scratch == nil {
			m.draft.Scratch = make(map[string]string)
		}
		m.draft.Scratch[m.draftEditTarget] = m.editor.Value()
	case reviewSummaryItem:
		m.draft.Body = m.editor.Value()
	}
}

func (m *githubModel) discardSelectedDraft() {
	item, ok := m.selectedDraftItem()
	if !ok {
		return
	}
	if item.kind == reviewPendingItem {
		m.confirm = "discard-pending"
		return
	}
	m.confirm = "discard-draft"
}

func (m *githubModel) applyDraftDiscard() {
	item, ok := m.selectedDraftItem()
	if !ok {
		m.err = fmt.Errorf("draft selection changed; nothing discarded")
		return
	}
	switch item.kind {
	case reviewPendingItem:
		m.draft.Pending = append(m.draft.Pending[:item.index], m.draft.Pending[item.index+1:]...)
	case reviewScratchItem:
		delete(m.draft.Scratch, item.target)
	case reviewSummaryItem:
		m.draft.Body = ""
	}
	if len(m.draft.Pending) == 0 && m.pull != nil {
		m.draft.HeadSHA = m.pull.Head.SHA
	}
	m.selected = min(m.selected, max(0, m.paneCount()-1))
	m.status = "Unsent draft discarded locally; nothing posted to GitHub"
	if err := m.saveDraft(); err != nil {
		m.err = err
	}
}

func (m githubModel) canJumpToDraft(item reviewDraftItem) bool {
	if m.pull == nil {
		return false
	}
	switch item.kind {
	case reviewPendingItem:
		pending := m.draft.Pending[item.index]
		return m.draft.HeadSHA == m.pull.Head.SHA && pending.Path != "" && pending.Line > 0 &&
			(pending.Side == "LEFT" || pending.Side == "RIGHT")
	case reviewScratchItem:
		if head, _, _, _, ok := parseInlineDraftTarget(item.target); ok {
			return head == m.pull.Head.SHA
		}
		return strings.HasPrefix(item.target, "reply:") && strings.TrimPrefix(item.target, "reply:") != ""
	}
	return false
}

func (m *githubModel) jumpToSelectedDraft() tea.Cmd {
	item, ok := m.selectedDraftItem()
	if !ok || !m.canJumpToDraft(item) {
		return nil
	}
	if item.kind == reviewScratchItem && strings.HasPrefix(item.target, "reply:") {
		m.pendingDraftThread = strings.TrimPrefix(item.target, "reply:")
		m.draftThreadReturn = &reviewThreadReturn{selected: m.selected, scroll: m.scroll, filter: m.filterQuery}
		if m.loaded["threads"] {
			m.jumpToPendingDraftThread()
			return nil
		}
		return m.load("threads")
	}
	var path, side string
	var line int
	if item.kind == reviewPendingItem {
		pending := m.draft.Pending[item.index]
		path, side, line = pending.Path, pending.Side, pending.Line
	} else {
		_, path, side, line, _ = parseInlineDraftTarget(item.target)
	}
	m.pendingJump = &reviewJump{path: path, side: side, line: line}
	if m.loaded["files"] {
		m.jumpToPendingFile()
		return nil
	}
	return m.load("files")
}

func (m *githubModel) jumpToPendingDraftThread() {
	target := m.pendingDraftThread
	m.pendingDraftThread = ""
	if target == "" {
		return
	}
	for i, thread := range m.threads {
		if thread.ID == target {
			m.pane = reviewThreads
			m.inThread = true
			m.inDiff = false
			m.threadIndex = i
			m.scroll = 0
			m.clearFilter()
			m.status = "Review thread restored from saved draft"
			m.syncLoading()
			return
		}
	}
	m.draftThreadReturn = nil
	m.err = fmt.Errorf("saved review thread is no longer available; text remains in Draft")
}
