package ui

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/github"
	"strings"
)

func (m githubModel) paneCount() int {
	if m.pane == reviewFiles || m.pane == reviewCommits || m.pane == reviewThreads || m.pane == reviewChecks {
		if m.filterQuery == "" {
			switch m.pane {
			case reviewFiles:
				return len(m.files)
			case reviewCommits:
				return len(m.commits)
			case reviewThreads:
				return len(m.threads)
			case reviewChecks:
				return len(m.checks) + len(m.statuses)
			}
		}
		return len(m.visibleIndices())
	}
	if m.pane == reviewConversation {
		return len(m.reviews) + len(m.conversations)
	}
	if m.pane == reviewDraft {
		return len(m.draftItems())
	}
	return 0
}

// The footer and keyboard share the same selected-record eligibility.
func (m githubModel) canOpenSelected() bool {
	if m.selected < 0 || m.selected >= m.paneCount() {
		return false
	}
	switch m.pane {
	case reviewFiles, reviewThreads:
		return true
	case reviewCommits:
		index := m.visibleIndices()[m.selected]
		return m.commits[index].SHA != ""
	case reviewChecks:
		index := m.visibleIndices()[m.selected]
		return validExternalReviewURL(githubCheckAt(m.checks, m.statuses, index).HTMLURL)
	case reviewDraft:
		return m.selected < m.paneCount()
	}
	return false
}

func githubCheckAt(checks, statuses []github.Check, index int) github.Check {
	if index < len(checks) {
		return checks[index]
	}
	return statuses[index-len(checks)]
}

// Compact terminals preserve a file's distinguishing suffix. Truncating the
// left side of long shared repository paths makes adjacent files selectable.
func reviewPathLabel(path string, width int) string {
	value := githubLine(path)
	width = max(4, width)
	cells := ansi.StringWidth(value)
	if cells <= width {
		return value
	}
	return "…" + ansi.Cut(value, max(0, cells-width+1), cells)
}
func (m githubModel) reviewFileLabel(fileIndex int) string {
	file := m.files[fileIndex]
	suffix := fmt.Sprintf(" · %s · +%d -%d", file.Status, file.Additions, file.Deletions)
	width := max(12, m.width-5)
	return reviewPathLabel(file.Filename, max(8, width-ansi.StringWidth(suffix))) + suffix
}

// Simple list rows are formatted on demand. Large PRs should only render
// the terminal's visible rows, not every file or review thread per keypress.
func (m githubModel) listRow(index int) string {
	switch m.pane {
	case reviewFiles:
		file := m.files[index]
		prefix := fmt.Sprintf("%s  +%d -%d", file.Status, file.Additions, file.Deletions)
		available := max(8, m.width-5-ansi.StringWidth(prefix)-5)
		return prefix + "  " + reviewPathLabel(file.Filename, available)
	case reviewCommits:
		commit := m.commits[index]
		sha := commit.SHA
		if len(sha) > 9 {
			sha = sha[:9]
		}
		summary := strings.SplitN(commit.Commit.Message, "\n", 2)[0]
		return githubLine(sha + "  " + summary)
	case reviewThreads:
		thread := m.threads[index]
		status := "●"
		if thread.IsResolved {
			status = "✓"
		}
		suffix := ""
		if thread.IsOutdated {
			suffix = " (outdated)"
		}
		label := thread.Path
		if thread.Line != nil {
			label += fmt.Sprintf(":%d", *thread.Line)
		}
		ending := fmt.Sprintf("%s · %d messages", suffix, len(thread.Comments.Nodes))
		available := max(8, m.width-8-ansi.StringWidth(ending))
		return githubLine(status + " " + reviewPathLabel(label, available) + ending)
	case reviewChecks:
		check := githubCheckAt(m.checks, m.statuses, index)
		status := check.Conclusion
		if status == "" {
			status = check.Status
		}
		return githubLine(fmt.Sprintf("%s · %s", check.Name, status))
	}
	return ""
}

func (m githubModel) lines() []string {
	if m.pull == nil {
		return nil
	}
	var lines []string
	switch m.pane {
	case reviewOverview:
		reviewCount := "Open Conversation to view reviews"
		if m.loaded["reviews"] {
			reviewCount = fmt.Sprintf("%d", len(m.reviews))
		}
		lines = append(lines,
			fmt.Sprintf("Author: %s    %s → %s", m.pull.User.Login, m.pull.Head.Ref, m.pull.Base.Ref),
			fmt.Sprintf("Changes: %d files, +%d / -%d    Commits: %d", m.pull.ChangedFiles, m.pull.Additions, m.pull.Deletions, m.pull.Commits),
			fmt.Sprintf("Reviews: %s    Inline comments: %d", reviewCount, m.pull.ReviewComments),
		)
		if len(m.pull.RequestedReviewers) > 0 {
			names := make([]string, 0, len(m.pull.RequestedReviewers))
			for _, reviewer := range m.pull.RequestedReviewers {
				names = append(names, reviewer.Login)
			}
			lines = append(lines, "Requested reviewers: "+strings.Join(names, ", "))
		}
		if m.pull.Mergeable == nil {
			lines = append(lines, "Mergeability: still being calculated by GitHub")
		}
		if m.pull.Mergeable != nil && *m.pull.Mergeable {
			lines = append(lines, "Mergeability: GitHub reports mergeable")
		}
		if m.pull.Mergeable != nil && !*m.pull.Mergeable {
			lines = append(lines, "Mergeability: conflicts or unmet restrictions")
		}
		lines = append(lines, "", "Description:")
		lines = append(lines, strings.Split(ansi.Wrap(githubText(m.pull.Body), max(12, m.width-8), " "), "\n")...)
		if len(m.draft.Pending) > 0 {
			lines = append(lines, "", fmt.Sprintf("%d unsent inline comment(s) in your review", len(m.draft.Pending)))
		}
	case reviewFiles:
		if m.inDiff {
			file := m.files[m.fileIndex]
			lines = append(lines, m.reviewFileLabel(m.fileIndex), "")
			if file.Patch == "" {
				lines = append(lines, "GitHub did not include a text patch for this file.", "Binary or oversized patches are not commentable here.")
			}
		} else {
			for _, index := range m.visibleIndices() {
				lines = append(lines, m.listRow(index))
			}
		}
	case reviewCommits:
		for _, index := range m.visibleIndices() {
			lines = append(lines, m.listRow(index))
		}
	case reviewThreads:
		if m.inThread && m.threadIndex < len(m.threads) {
			thread := m.threads[m.threadIndex]
			status := "Unresolved"
			if thread.IsResolved {
				status = "Resolved"
			}
			if thread.IsOutdated {
				status += " · Outdated"
			}
			lines = append(lines, status+" · "+thread.Path)
			if thread.Line != nil {
				lines = append(lines, fmt.Sprintf("Line %d", *thread.Line))
			}
			for _, comment := range thread.Comments.Nodes {
				lines = append(lines, "", comment.Author.Login+":")
				lines = append(lines, strings.Split(ansi.Wrap(githubText(comment.Body), max(12, m.width-8), " "), "\n")...)
			}
		} else {
			for _, index := range m.visibleIndices() {
				lines = append(lines, m.listRow(index))
			}
		}
	case reviewChecks:
		for _, index := range m.visibleIndices() {
			lines = append(lines, m.listRow(index))
		}
	case reviewDraft:
		items := m.draftItems()
		for _, item := range items {
			excerpt := githubText(strings.SplitN(m.draftItemText(item), "\n", 2)[0])
			label := githubText(m.draftItemLabel(item))
			lines = append(lines, label+" · "+excerpt)
		}
		if len(items) == 0 {
			lines = append(lines, "No unfinished review drafts. Open a changed file, then comment on a line.")
		}
	case reviewConversation:
		for _, review := range m.reviews {
			lines = append(lines, fmt.Sprintf("%s · %s · %s", review.User.Login, review.State, review.SubmittedAt))
			if review.Body != "" {
				lines = append(lines, strings.Split(ansi.Wrap(githubText(review.Body), max(12, m.width-10), " "), "\n")...)
			}
			lines = append(lines, "")
		}
		for _, comment := range m.conversations {
			lines = append(lines, fmt.Sprintf("%s · %s", comment.User.Login, comment.CreatedAt))
			lines = append(lines, strings.Split(ansi.Wrap(githubText(comment.Body), max(12, m.width-10), " "), "\n")...)
			lines = append(lines, "")
		}
	}
	if len(lines) == 0 {
		lines = []string{"No records. Press r to refresh or choose another section."}
	}
	for i := range lines {
		lines[i] = githubText(lines[i])
	}
	return lines
}
func (m githubModel) view(hint func(string) string) string {
	width := max(12, m.width-5)
	height := max(3, m.height)
	if m.ref.Number == 0 {
		if len(m.links) > 1 {
			lines := []string{githubTitle("Linked GitHub pull requests"), ""}
			for i, ref := range m.links {
				prefix := "  "
				if i == m.selected {
					prefix = "▸ "
				}
				lines = append(lines, prefix+ref.String())
			}
			return strings.Join(boundedLines(lines, width, height), "\n")
		}
		lines := []string{githubTitle("GitHub code review"), "",
			m.prompt.View(), "",
			"Open any pull request by URL or owner/repository#number.",
			"GitHub uses your existing gh authentication."}
		if key := hint("github.signIn"); strings.HasPrefix(key, "Ctrl+") || strings.HasPrefix(key, "Alt+") {
			lines = append(lines, key+" Sign in, or type a pull request.")
		} else {
			lines = append(lines, "Type a pull request, or sign in with gh auth login.")
		}
		if m.err != nil {
			lines = append(lines, "", StyleErrorMessage.Render(githubLine(m.err.Error())))
		}
		return strings.Join(boundedLines(lines, width, height), "\n")
	}
	if m.pull == nil {
		lines := []string{githubTitle("GitHub · " + m.ref.String()), "", "Loading pull request..."}
		if m.err != nil {
			lines = []string{githubTitle("GitHub · " + m.ref.String()), "",
				StyleErrorMessage.Render(githubLine(m.err.Error()))}
		}
		return strings.Join(boundedLines(lines, width, height), "\n")
	}
	if m.confirm != "" {
		prompt := "Confirm GitHub operation"
		switch m.confirm {
		case "review":
			prompt = "Submit " + strings.ToLower(m.reviewEvent) + " review on " + m.ref.String() + "?"
		case "merge":
			prompt = "Merge " + m.ref.String() + " using " + m.mergeMethod + " at " + m.pull.Head.SHA + "?"
		case "draft":
			target := "ready"
			if !m.pull.Draft {
				target = "draft"
			}
			prompt = "Mark " + m.ref.String() + " as " + target + "?"
		case "reply":
			prompt = "Post this reply on " + m.ref.String() + "?"
		case "verify-outcome":
			prompt = "I inspected GitHub and checked the previous operation's outcome. Allow another write?"
		case "resolve":
			prompt = "Change the selected thread resolution?"
		case "discard-pending", "discard-draft":
			prompt = "Discard this unsent draft locally? (No GitHub request)"
		case "discard-all-pending":
			prompt = fmt.Sprintf("Discard all %d unsent inline comments locally?", len(m.draft.Pending))
		}
		lines := []string{githubTitle("Confirm"), "", prompt}
		return strings.Join(boundedLines(lines, width, height), "\n")
	}
	if m.composer != reviewNoComposer {
		heading := "Write a GitHub review"
		switch m.composer {
		case reviewInlineComposer:
			heading = fmt.Sprintf("Comment on %s:%d (%s)", githubLine(m.files[m.fileIndex].Filename), m.draft.Line, m.draft.Side)
		case reviewReplyComposer:
			heading = "Reply to review thread"
		case reviewScratchComposer:
			heading = "Edit saved local review draft · no GitHub submission"
		case reviewPendingComposer:
			if m.pendingEditIndex >= 0 && m.pendingEditIndex < len(m.draft.Pending) {
				pending := m.draft.Pending[m.pendingEditIndex]
				heading = fmt.Sprintf("Edit pending · %s:%d (%s)", githubLine(pending.Path), pending.Line, pending.Side)
			} else {
				heading = "Edit pending comment"
			}
		}
		lines := []string{githubTitle(heading), "", m.editor.View()}
		if m.err != nil {
			lines = append(lines, StyleErrorMessage.Render(githubLine(m.err.Error())))
		}
		return strings.Join(boundedLines(lines, width, height), "\n")
	}

	indicator := "Open"
	if m.pull.Draft {
		indicator = "Draft"
	}
	if m.pull.State != "open" {
		indicator = m.pull.State
	}
	heading := truncateCells(githubTitle(fmt.Sprintf("%s · %s", m.ref.String(), githubLine(m.pull.Title))), width)
	short := []string{"Info", "Files", "Commits", "Threads", "CI", "Talk", "Draft"}
	ids := []string{"github.overview", "github.files", "github.commits", "github.threads", "github.checks", "github.conversation", "github.draft"}
	tabs := make([]string, 0, len(reviewPaneNames))
	for i, title := range reviewPaneNames {
		label := fmt.Sprintf("%s %s", hint(ids[i]), title)
		if width < 70 {
			label = fmt.Sprintf("%s %s", hint(ids[i]), short[i])
		}
		if reviewPane(i) == m.pane {
			label = "[" + label + "]"
		}
		tabs = append(tabs, label)
	}
	lines := []string{heading, truncateCells(githubLine(fmt.Sprintf("%s · %s · %s", indicator, m.pull.User.Login, m.pull.Head.SHA)), width)}
	if width < 95 {
		lines = append(lines, strings.Join(tabs[:3], "  "), strings.Join(tabs[3:], "  "), "")
	} else {
		lines = append(lines, truncateCells(strings.Join(tabs, "  "), width), "")
	}
	if m.err != nil {
		lines = append(lines, truncateCells(StyleErrorMessage.Render(githubLine(m.err.Error())), width))
	}
	if m.authErr != nil {
		lines = append(lines, truncateCells(StyleErrorMessage.Render("Review writes unavailable: GitHub sign-in required ("+hint("github.signIn")+" Sign in)"), width))
	}
	if m.busy {
		lines = append(lines, StyleSubtext.Render("Submitting GitHub operation..."))
	} else if m.uncertain != "" {
		lines = append(lines, truncateCells(StyleErrorMessage.Render(hint("github.verifyOutcome")+" Confirm outcome · "+m.uncertain+" unacknowledged; inspect GitHub first"), width))
	}
	if m.status != "" {
		lines = append(lines, truncateCells(StyleSubtext.Render(githubLine(m.status)), width))
	}
	if m.pane == reviewDraft && m.draft.HeadSHA != "" && m.pull != nil && m.draft.HeadSHA != m.pull.Head.SHA && len(m.draft.Pending) > 0 {
		lines = append(lines, truncateCells(StyleErrorMessage.Render("Stale inline coordinates · review draft before submitting"), width))
	}
	if m.loading != "" {
		lines = append(lines, StyleSubtext.Render("Loading "+m.loading+"..."))
	}
	if m.findActive {
		lines = append(lines, m.findInput.View())
	} else if m.filterQuery != "" && !m.inDiff && !m.inThread {
		lines = append(lines, fmt.Sprintf("Filtered: %s · %d matches · %s Clear", githubLine(m.filterQuery), len(m.visibleIndices()), hint("github.clearFilter")))
	}
	virtualDiff := m.pane == reviewFiles && m.inDiff && m.fileIndex >= 0 && m.fileIndex < len(m.files) && m.files[m.fileIndex].Patch != ""
	virtualList := !m.inDiff && !m.inThread &&
		(m.pane == reviewFiles || m.pane == reviewCommits || m.pane == reviewThreads || m.pane == reviewChecks)
	var listIndices []int
	var content []string
	count := 0
	switch {
	case virtualDiff:
		count = 2 + len(m.diff)
	case virtualList:
		if m.filterQuery != "" {
			listIndices = m.visibleIndices()
			count = len(listIndices)
		} else {
			count = m.paneCount()
		}
		if count == 0 && m.loading == "" {
			virtualList = false
			message := "No results match this filter. Use Ctrl+R to clear."
			if m.filterQuery == "" {
				switch m.pane {
				case reviewFiles:
					message = "No changed files on this pull request."
				case reviewCommits:
					message = "No commits available."
				case reviewThreads:
					message = "No review threads yet."
				case reviewChecks:
					message = "No checks or commit statuses reported for this head."
				}
			}
			content = []string{message}
			count = len(content)
		}
	default:
		content = m.lines()
		count = len(content)
	}
	available := max(1, height-len(lines)-1)
	scroll := m.scroll
	selected := -1
	if m.pane != reviewOverview && m.pane != reviewConversation {
		selected = m.selected
	}
	if m.inDiff && m.pane == reviewFiles {
		selected = m.selected + 2
	}
	if m.inThread || (m.pane != reviewOverview && !m.inDiff && m.paneCount() == 0) || (m.inDiff && len(m.diff) == 0) {
		selected = -1
	}
	if selected >= 0 {
		scroll = max(0, selected-available+1)
	}
	scroll = min(scroll, max(0, count-available))
	for i := scroll; i < count && i < scroll+available; i++ {
		entry := ""
		if virtualDiff {
			switch i {
			case 0:
				entry = m.reviewFileLabel(m.fileIndex)
			case 1:
				entry = ""
			default:
				line := m.diff[i-2]
				prefix := "   "
				if line.number > 0 {
					prefix = fmt.Sprintf("%3d", line.number)
				}
				entry = prefix + " " + githubText(line.text)
			}
		} else if virtualList {
			sourceIndex := i
			if len(listIndices) > 0 {
				sourceIndex = listIndices[i]
			}
			entry = m.listRow(sourceIndex)
		} else {
			entry = content[i]
		}
		if m.inDiff && m.horizontal > 0 && i >= 2 && i-2 < len(m.diff) {
			line := m.diff[i-2]
			entry = fmt.Sprintf("%3d %s", line.number, ansi.Cut(githubText(line.text), m.horizontal, m.horizontal+max(8, width-6)))
		}
		if selected == i {
			entry = StyleSelected.Render("▸ " + truncateCells(entry, max(10, width-3)))
		} else if m.inDiff && m.pane == reviewFiles {
			if i >= 2 && i-2 < len(m.diff) {
				line := m.diff[i-2]
				switch {
				case strings.HasPrefix(line.text, "+"):
					entry = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGreen)).Render(entry)
				case strings.HasPrefix(line.text, "-"):
					entry = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Render(entry)
				case strings.HasPrefix(line.text, "@@"):
					entry = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Render(entry)
				}
			}
		}
		// Styled rows contain our own ANSI palette, so sanitize untrusted
		// source text before styling, not the final terminal frame.
		lines = append(lines, truncateCells(entry, width))
	}
	return strings.Join(boundedLines(lines, width, height), "\n")
}
func githubTitle(value string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true).Render(value)
}
func boundedLines(lines []string, width, height int) []string {
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		lines[i] = truncateCells(line, width)
	}
	return lines
}

func (m githubModel) footerHelp(hint func(string) string) string {
	switch {
	case m.busy:
		return StyleHelp.Render("Submitting to GitHub…")
	case m.confirm != "":
		return StyleHelp.Render("y Confirm · Esc Cancel")
	case m.composer != reviewNoComposer:
		if m.uncertain != "" {
			return StyleHelp.Render(hint("github.verifyOutcome") + " Inspect + acknowledge outcome · Esc Keep draft")
		}
		if m.composer == reviewPendingComposer {
			return StyleHelp.Render("Ctrl+S Save locally · Esc Keep draft")
		}
		return StyleHelp.Render("Ctrl+S Continue · Esc Save draft")
	case m.pane == reviewDraft:
		if m.paneCount() == 0 {
			return StyleHelp.Render("Tab Sections · " + hint("global.help") + " Help")
		}
		controls := "Enter Edit"
		if m.width >= 55 {
			controls = "↑↓ Drafts · Enter Edit"
		}
		commands := []string{hint("github.draft.remove") + " Discard"}
		if m.actionAvailable("github.draft.jump") {
			commands = append(commands, hint("github.draft.jump")+" Source")
		}
		if len(m.draft.Pending) > 0 && m.width >= 100 {
			commands = append(commands, hint("github.draft.removeAll")+" Discard queued")
		}
		for _, command := range commands {
			candidate := controls + " · " + command
			if ansi.StringWidth(candidate) <= max(12, m.width-2) {
				controls = candidate
			}
		}
		return StyleHelp.Render(controls)
	case m.findActive:
		return StyleHelp.Render("Type to filter · Enter Apply · Esc Cancel")
	case m.ref.Number == 0:
		controls := "↑↓ Select · Enter Open"
		if m.actionAvailable("github.signIn") {
			controls += " · " + hint("github.signIn") + " Sign in"
		}
		return StyleHelp.Render(controls + " · Esc Back")
	case m.pull == nil:
		return StyleHelp.Render(hint("github.refresh") + " Retry · " + hint("github.signIn") + " Sign in · Esc Back")
	case m.inDiff:
		if m.width < 55 {
			hints := "↑↓ Lines · " + hint("github.diff.previous") + "/" + hint("github.diff.next") + " Files"
			if m.actionAvailable("github.diff.comment") {
				hints += " · " + hint("github.diff.comment") + " Comment"
			}
			return StyleHelp.Render(hints + " · Esc")
		}
		controls := "↑↓ Lines · " + hint("github.diff.previous") + "/" + hint("github.diff.next") + " Files"
		if m.width >= 70 {
			controls = "↑↓ Lines · ←→ Pan · " + hint("github.diff.previous") + " Previous · " + hint("github.diff.next") + " Next"
		}
		if m.actionAvailable("github.diff.comment") {
			controls += " · " + hint("github.diff.comment") + " Comment"
		}
		if m.width < 70 {
			return StyleHelp.Render(controls + " · Esc Back")
		}
		return StyleHelp.Render(controls + " · Esc Files")
	case m.inThread:
		controls := ""
		if m.actionAvailable("github.thread.reply") {
			controls = hint("github.thread.reply") + " Reply"
		}
		if m.actionAvailable("github.thread.openDiff") {
			if controls != "" {
				controls += " · "
			}
			controls += hint("github.thread.openDiff") + " Source"
		}
		if m.actionAvailable("github.thread.resolve") {
			action := "Resolve"
			if m.threads[m.threadIndex].IsResolved {
				action = "Reopen"
			}
			if controls != "" {
				controls += " · "
			}
			controls += hint("github.thread.resolve") + " " + action
		}
		if controls == "" {
			return StyleHelp.Render("↑↓ Scroll · Esc Threads")
		}
		return StyleHelp.Render(controls + " · Esc Threads")
	case m.width < 55:
		controls := "↑↓ Move"
		if m.canOpenSelected() {
			controls = "Enter Open"
		}
		controls += " · Esc · " + hint("global.help") + " Help"
		if candidate := "Tab Tabs · " + controls; ansi.StringWidth(candidate) <= max(12, m.width-4) {
			controls = candidate
		}
		return StyleHelp.Render(controls)
	case m.width < 70:
		action := "↑↓ Move"
		if m.pane == reviewOverview || m.pane == reviewConversation {
			action = "↑↓ Scroll"
		}
		if m.canOpenSelected() {
			action += " · Enter Open"
		}
		hints := "Tab Sections"
		if m.actionAvailable("github.find") {
			hints += " · " + hint("github.find") + " Find"
		}
		return StyleHelp.Render(hints + " · " + action + " · " + hint("global.help") + " Help")
	default:
		hints := "Tab Sections"
		if m.actionAvailable("github.find") {
			hints += " · " + hint("github.find") + " Find"
		}
		if m.canOpenSelected() {
			hints += " · Enter Open"
		}
		if m.actionAvailable("github.approve") {
			hints += " · " + hint("github.approve") + " Approve"
		}
		if m.actionAvailable("github.submitReview") {
			hints += " · " + hint("github.submitReview") + " Review"
		}
		return StyleHelp.Render(hints + " · " + hint("global.help") + " Help")
	}
}
