package ui

import (
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strings"

	"github.com/joshan-kana/vela/apps/tui/github"

	tea "github.com/charmbracelet/bubbletea"
)

type reviewThreadReturn struct {
	selected  int
	scroll    int
	filter    string
	fromDraft bool
}

type reviewJump struct {
	path string
	line int
	side string
}

func (m *githubModel) openThreadSource() tea.Cmd {
	if !m.inThread || m.threadIndex < 0 || m.threadIndex >= len(m.threads) {
		return nil
	}
	thread := m.threads[m.threadIndex]
	if thread.Line == nil || *thread.Line <= 0 || thread.Path == "" || thread.IsOutdated {
		m.err = fmt.Errorf("this review thread does not have a current source location")
		return nil
	}
	side := thread.DiffSide
	if side == "" {
		side = "RIGHT"
	}
	m.pendingJump = &reviewJump{path: thread.Path, line: *thread.Line, side: side}
	if m.loaded["files"] {
		m.jumpToPendingFile()
		return nil
	}
	m.status = "Locating review thread source..."
	return m.load("files")
}

func (m *githubModel) jumpToPendingFile() {
	jump := m.pendingJump
	m.pendingJump = nil
	if jump == nil {
		return
	}
	for i, file := range m.files {
		if file.Filename != jump.path {
			continue
		}
		if file.Patch == "" {
			m.err = fmt.Errorf("GitHub did not provide a readable patch for %s; source location cannot be displayed", jump.path)
			return
		}
		diff := parsePatch(file.Patch)
		cursor := -1
		for j, line := range diff {
			if (line.number == jump.line && line.side == jump.side) ||
				(jump.side == "LEFT" && line.oldNumber == jump.line && line.oldNumber > 0) {
				cursor = j
				break
			}
		}
		if cursor < 0 {
			m.err = fmt.Errorf("%s:%d is not present in the current patch; the thread may refer to unchanged code", jump.path, jump.line)
			return
		}
		m.threadSourceReturn = &reviewThreadReturn{
			selected: m.selected, scroll: m.scroll, filter: m.filterQuery,
			fromDraft: m.pane == reviewDraft,
		}
		m.pane = reviewFiles
		m.clearFilter()
		m.fileIndex = i
		m.inThread = false
		m.inDiff = true
		m.diff = diff
		m.selected = cursor
		m.scroll = 0
		m.horizontal = 0
		m.status = fmt.Sprintf("Review source · %s:%d", jump.path, jump.line)
		m.syncLoading()
		return
	}
	m.err = fmt.Errorf("%s is not a changed file in this pull request", jump.path)
}

// External review links are opened only by an explicit Enter keypress.
// Never execute untrusted check URLs as shell text or custom URL schemes.
type githubExternalResultMsg struct {
	generation uint64
	ref        github.Ref
	err        error
}

func validExternalReviewURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" &&
		parsed.User == nil && parsed.Port() == "" && !strings.ContainsAny(raw, "\r\n")
}

func (m *githubModel) openExternalURL(raw string) tea.Cmd {
	if !validExternalReviewURL(raw) {
		m.err = errors.New("GitHub result has no safe HTTPS link")
		return nil
	}
	// GitHub pull references are already validated; check-run URLs can point
	// at external HTTPS CI providers, which must retain their original link.
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	ref, generation := m.ref, m.generation
	return func() tea.Msg {
		if err := runBrowserCommand(opener, raw); err != nil {
			return githubExternalResultMsg{generation: generation, ref: ref, err: fmt.Errorf("cannot open review result: %w", err)}
		}
		return githubExternalResultMsg{generation: generation, ref: ref}
	}
}
