package ui

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

type reviewPane int

const (
	reviewOverview reviewPane = iota
	reviewFiles
	reviewCommits
	reviewThreads
	reviewChecks
	reviewConversation
	reviewDraft
)

var reviewPaneNames = []string{"Overview", "Files", "Commits", "Threads", "Checks", "Conversation", "Draft"}

type reviewComposer int

const (
	reviewNoComposer reviewComposer = iota
	reviewGeneralComposer
	reviewInlineComposer
	reviewReplyComposer
	reviewPendingComposer
	reviewScratchComposer
)

type githubLoadedMsg struct {
	sequence   uint64
	generation uint64
	ref        github.Ref
	kind       string
	head       string
	data       any
	err        error
}
type githubMutationMsg struct {
	generation uint64
	ref        github.Ref
	kind       string
	err        error
}
type githubDraftTick struct {
	generation uint64
	revision   uint64
}
type githubReviewDraft struct {
	Version   int                    `json:"version"`
	HeadSHA   string                 `json:"head_sha"`
	Body      string                 `json:"body"`
	Pending   []github.InlineComment `json:"pending"`
	Composer  reviewComposer         `json:"composer"`
	Uncertain string                 `json:"uncertain,omitempty"`
	FileIndex int                    `json:"file_index"`
	Line      int                    `json:"line"`
	Side      string                 `json:"side"`
	Scratch   map[string]string      `json:"scratch,omitempty"`
}
type diffEntry struct {
	text      string
	number    int
	oldNumber int
	side      string
}

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func parsePatch(patch string) []diffEntry {
	var lines []diffEntry
	oldLine, newLine := 0, 0
	insideHunk := false
	for _, text := range strings.Split(patch, "\n") {
		if matched := hunkHeader.FindStringSubmatch(text); len(matched) == 3 {
			insideHunk = true
			_, _ = fmt.Sscan(matched[1], &oldLine)
			_, _ = fmt.Sscan(matched[2], &newLine)
			lines = append(lines, diffEntry{text: text})
			continue
		}
		entry := diffEntry{text: text}
		switch {
		case strings.HasPrefix(text, "+") && insideHunk:
			entry.side = "RIGHT"
			entry.number = newLine
			newLine++
		case strings.HasPrefix(text, "-") && insideHunk:
			entry.side = "LEFT"
			entry.number = oldLine
			entry.oldNumber = oldLine
			oldLine++
		case strings.HasPrefix(text, " ") && insideHunk:
			entry.side = "RIGHT"
			entry.number = newLine
			entry.oldNumber = oldLine
			newLine++
			oldLine++
		}
		lines = append(lines, entry)
	}
	return lines
}

type githubModel struct {
	client                *github.Client
	ref                   github.Ref
	links                 []github.Ref
	prompt                textinput.Model
	editor                textarea.Model
	width, height         int
	generation            uint64
	draftRevision         uint64
	draftPersistRevision  string
	loading               string
	err                   error
	status                string
	pane                  reviewPane
	selected              int
	fileIndex             int
	threadIndex           int
	pendingJump           *reviewJump
	pendingDraftThread    string
	threadSourceReturn    *reviewThreadReturn
	draftThreadReturn     *reviewThreadReturn
	findInput             textinput.Model
	findActive            bool
	filterQuery           string
	findPrevious          string
	findPreviousSelection int
	inDiff                bool
	inThread              bool
	scroll                int
	horizontal            int
	diff                  []diffEntry
	pull                  *github.Pull
	files                 []github.File
	commits               []github.Commit
	threads               []github.Thread
	reviewComments        []github.Comment
	checks                []github.Check
	statuses              []github.Check
	conversations         []github.Conversation
	reviews               []github.Review
	loaded                map[string]bool
	inFlight              map[string]bool
	readErrors            map[string]error
	requestSequence       map[string]uint64
	account               string
	authErr               error
	draft                 githubReviewDraft
	activeComposerTarget  string
	composer              reviewComposer
	pendingEditIndex      int
	draftEditKind         reviewDraftItemKind
	draftEditTarget       string
	reviewEvent           string
	confirm               string
	uncertain             string
	mergeMethod           string
	busy                  bool
}

func newGithubModel() githubModel {
	input := textinput.New()
	input.Prompt = "GitHub PR / "
	input.Placeholder = "owner/repository#number or GitHub PR URL"
	input.Focus()
	editor := textarea.New()
	editor.Placeholder = "Write a review (Markdown supported)..."
	editor.ShowLineNumbers = false
	editor.SetHeight(5)
	return githubModel{
		client: github.New(), prompt: input, editor: editor,
		loaded: make(map[string]bool), inFlight: make(map[string]bool), readErrors: make(map[string]error), requestSequence: make(map[string]uint64), mergeMethod: "squash",
		draft: githubReviewDraft{Version: 1},
	}
}
func (m *githubModel) open(target string) tea.Cmd {
	if !m.prepare(target) {
		return nil
	}
	return tea.Batch(m.load("pull"), m.load("user"))
}

// prepare configures the first view without queuing commands. Init owns the
// first requests; navigation to another pull uses open to schedule them.
func (m *githubModel) prepare(target string) bool {
	m.generation++
	m.links = nil
	m.err = nil
	m.status = ""
	m.confirm = ""
	m.uncertain = ""
	m.pane = reviewOverview
	m.selected = 0
	m.threadIndex = 0
	m.clearFilter()
	m.scroll = 0
	m.horizontal = 0
	m.fileIndex = 0
	m.inDiff = false
	m.inThread = false
	m.pendingJump = nil
	m.pendingDraftThread = ""
	m.threadSourceReturn = nil
	m.draftThreadReturn = nil
	m.pull = nil
	m.files = nil
	m.commits = nil
	m.threads = nil
	m.reviewComments = nil
	m.checks = nil
	m.statuses = nil
	m.conversations = nil
	m.reviews = nil
	m.loaded = map[string]bool{}
	m.inFlight = map[string]bool{}
	m.readErrors = map[string]error{}
	m.account = ""
	m.authErr = nil
	m.draft = githubReviewDraft{Version: 1}
	m.draftPersistRevision = ""
	m.activeComposerTarget = ""
	m.composer = reviewNoComposer
	if target == "" {
		m.ref = github.Ref{}
		m.prompt.SetValue("")
		m.prompt.Focus()
		m.loading = ""
		return false
	}
	ref, err := github.ParseRef(target)
	if err != nil {
		m.ref = github.Ref{}
		m.prompt.SetValue(target)
		m.prompt.Focus()
		m.err = err
		return false
	}
	m.ref = ref
	m.prompt.Blur()
	m.loading = "pull"
	return true
}
func (m *githubModel) offerLinked(links []github.Ref) tea.Cmd {
	if len(links) == 0 {
		return m.open("")
	}
	if len(links) == 1 {
		return m.open(links[0].String())
	}
	m.links = append([]github.Ref(nil), links...)
	m.selected = 0
	m.ref = github.Ref{}
	m.loading = ""
	m.prompt.Blur()
	return nil
}
func (m *githubModel) syncLoading() {
	switch {
	case m.inFlight["pull"]:
		m.loading = "pull"
	case m.pane == reviewFiles && m.inFlight["files"]:
		m.loading = "files"
	case m.pane == reviewCommits && m.inFlight["commits"]:
		m.loading = "commits"
	case m.pane == reviewThreads && (m.inFlight["threads"] || m.inFlight["review-comments"]):
		m.loading = "threads"
	case m.pane == reviewChecks && (m.inFlight["checks"] || m.inFlight["statuses"]):
		m.loading = "checks"
	case m.pane == reviewConversation && (m.inFlight["conversation"] || m.inFlight["reviews"]):
		m.loading = "conversation"
	default:
		m.loading = ""
	}
}

// visibleReadError retains errors from independently loaded section sources.
// A successful companion request never hides a partial failure.
func (m githubModel) visibleReadError() error {
	var kinds []string
	switch m.pane {
	case reviewOverview:
		kinds = []string{"pull"}
	case reviewFiles:
		kinds = []string{"files"}
	case reviewCommits:
		kinds = []string{"commits"}
	case reviewThreads:
		kinds = []string{"threads", "review-comments"}
	case reviewChecks:
		kinds = []string{"checks", "statuses"}
	case reviewConversation:
		kinds = []string{"conversation", "reviews"}
	}
	var failures []error
	for _, kind := range kinds {
		if err := m.readErrors[kind]; err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", kind, err))
		}
	}
	return errors.Join(failures...)
}

func (m *githubModel) load(kind string) tea.Cmd {
	if m.inFlight == nil {
		m.inFlight = make(map[string]bool)
	}
	if m.inFlight[kind] {
		return nil
	}
	m.inFlight[kind] = true
	delete(m.readErrors, kind)
	m.err = m.visibleReadError()
	m.syncLoading()
	if m.requestSequence == nil {
		m.requestSequence = make(map[string]uint64)
	}
	m.requestSequence[kind]++
	sequence := m.requestSequence[kind]
	client := m.client
	if client == nil {
		client = github.New()
	}
	ref, generation, sha := m.ref, m.generation, ""
	if m.pull != nil {
		sha = m.pull.Head.SHA
	}
	return func() tea.Msg {
		ctx := context.Background()
		var data any
		var err error
		switch kind {
		case "pull":
			data, err = client.Pull(ctx, ref)
		case "user":
			data, err = client.WhoAmI(ctx)
		case "files":
			data, err = client.Files(ctx, ref)
		case "commits":
			data, err = client.Commits(ctx, ref)
		case "threads":
			data, err = client.Threads(ctx, ref)
		case "review-comments":
			data, err = client.ReviewComments(ctx, ref)
		case "statuses":
			if sha == "" {
				err = errors.New("pull request head is unavailable")
			} else {
				data, err = client.Statuses(ctx, ref, sha)
			}
		case "checks":
			if sha == "" {
				err = errors.New("pull request head is unavailable")
			} else {
				data, err = client.Checks(ctx, ref, sha)
			}
		case "conversation":
			data, err = client.Conversations(ctx, ref)
		case "reviews":
			data, err = client.Reviews(ctx, ref)
		default:
			err = fmt.Errorf("unrecognized GitHub view %q", kind)
		}
		return githubLoadedMsg{sequence: sequence, generation: generation, ref: ref, head: sha, kind: kind, data: data, err: err}
	}
}
func (m *githubModel) showPane(pane reviewPane) tea.Cmd {
	m.pane = pane
	m.clearFilter()
	m.selected = 0
	m.scroll = 0
	m.inDiff = false
	m.inThread = false
	m.pendingJump = nil
	m.err = m.visibleReadError()
	m.syncLoading()
	if m.pull == nil {
		return nil
	}
	switch pane {
	case reviewFiles:
		if !m.loaded["files"] {
			return m.load("files")
		}
	case reviewCommits:
		if !m.loaded["commits"] {
			return m.load("commits")
		}
	case reviewThreads:
		var cmds []tea.Cmd
		if !m.loaded["threads"] {
			cmds = append(cmds, m.load("threads"))
		}
		if !m.loaded["review-comments"] {
			cmds = append(cmds, m.load("review-comments"))
		}
		return tea.Batch(cmds...)
	case reviewChecks:
		var cmds []tea.Cmd
		if !m.loaded["checks"] {
			cmds = append(cmds, m.load("checks"))
		}
		if !m.loaded["statuses"] {
			cmds = append(cmds, m.load("statuses"))
		}
		return tea.Batch(cmds...)
	case reviewConversation:
		var cmds []tea.Cmd
		if !m.loaded["conversation"] {
			cmds = append(cmds, m.load("conversation"))
		}
		if !m.loaded["reviews"] {
			cmds = append(cmds, m.load("reviews"))
		}
		return tea.Batch(cmds...)
	}
	return nil
}
func (m githubModel) draftKey() string { return "github.com:" + m.account }
func (m *githubModel) composerTarget(kind reviewComposer) string {
	switch kind {
	case reviewGeneralComposer:
		return "general"
	case reviewReplyComposer:
		if m.threadIndex >= 0 && m.threadIndex < len(m.threads) && m.threads[m.threadIndex].ID != "" {
			return "reply:" + m.threads[m.threadIndex].ID
		}
	case reviewInlineComposer:
		if m.pull != nil && m.fileIndex >= 0 && m.fileIndex < len(m.files) &&
			m.draft.Line > 0 && (m.draft.Side == "LEFT" || m.draft.Side == "RIGHT") {
			return fmt.Sprintf("inline:%s:%s:%s:%d", m.pull.Head.SHA,
				m.files[m.fileIndex].Filename, m.draft.Side, m.draft.Line)
		}
	}
	return ""
}

func (m *githubModel) rememberComposerText() {
	if m.composer == reviewScratchComposer {
		m.rememberScratchEditor()
		return
	}
	if m.composer == reviewNoComposer || m.activeComposerTarget == "" {
		return
	}
	if m.draft.Scratch == nil {
		m.draft.Scratch = make(map[string]string)
	}
	if text := m.editor.Value(); text != "" {
		m.draft.Scratch[m.activeComposerTarget] = text
	} else {
		delete(m.draft.Scratch, m.activeComposerTarget)
	}
}

func (m *githubModel) clearComposerText() {
	if m.activeComposerTarget != "" {
		delete(m.draft.Scratch, m.activeComposerTarget)
	}
	m.activeComposerTarget = ""
}

func (m *githubModel) saveDraft() error {
	if m.account == "" || m.ref.Number == 0 {
		return nil
	}
	m.draft.Version = 1
	if m.pull != nil && m.draft.HeadSHA == "" {
		m.draft.HeadSHA = m.pull.Head.SHA
	}
	m.rememberComposerText()
	m.draft.Composer = m.composer
	m.draft.Uncertain = m.uncertain
	if m.draft.Body == "" && len(m.draft.Pending) == 0 &&
		len(m.draft.Scratch) == 0 &&
		m.draft.Uncertain == "" && m.composer == reviewNoComposer {
		return deleteDraftVersion(m.draftKey(), "review", m.ref.String(), &m.draftPersistRevision)
	}
	return saveDraftVersion(m.draftKey(), "review", m.ref.String(), m.draft, &m.draftPersistRevision)
}
func (m *githubModel) restoreDraft() error {
	if m.account == "" || m.ref.Number == 0 || m.pull == nil {
		return nil
	}
	var recovered githubReviewDraft
	has, revision, err := loadDraftVersion(m.draftKey(), "review", m.ref.String(), &recovered)
	if err != nil {
		return err
	}
	m.draftPersistRevision = revision
	if !has {
		return nil
	}
	if recovered.Version != 1 {
		return errors.New("saved GitHub review draft has an unsupported version")
	}
	m.draft = recovered
	m.uncertain = recovered.Uncertain
	if recovered.Uncertain != "" {
		m.status = "GitHub " + recovered.Uncertain + " outcome unconfirmed. Inspect GitHub, then use u to acknowledge."
		return nil
	}
	if recovered.Body == "" && len(recovered.Pending) == 0 && len(recovered.Scratch) == 0 && recovered.Composer == reviewNoComposer {
		return nil
	}
	if recovered.HeadSHA != m.pull.Head.SHA && len(recovered.Pending) > 0 {
		m.status = "Review head changed. Inline draft coordinates need inspection before submission."
	} else {
		m.status = "Unfinished GitHub review draft restored"
	}
	return nil
}
func (m *githubModel) finishDraft() error {
	if m.account == "" {
		return nil
	}
	// A submitted review must not destroy unfinished replies to other threads.
	m.draft.Body = ""
	m.draft.Pending = nil
	m.clearComposerText()
	delete(m.draft.Scratch, "general")
	m.draft.HeadSHA = ""
	m.draft.Composer = reviewNoComposer
	m.composer = reviewNoComposer
	m.uncertain = ""
	return m.saveDraft()
}
func (m *githubModel) beginComposer(kind reviewComposer, event string) {
	if m.account == "" {
		m.err = errors.New("GitHub user identity is unavailable; sign in with L before composing a review")
		return
	}
	m.rememberComposerText()
	m.err = nil
	m.composer = kind
	m.activeComposerTarget = m.composerTarget(kind)
	m.reviewEvent = event
	m.editor.SetWidth(max(12, m.width-8))
	m.editor.SetHeight(max(3, min(10, m.height-9)))
	m.editor.SetValue("")
	if kind == reviewGeneralComposer {
		m.editor.SetValue(m.draft.Body)
	}
	if m.activeComposerTarget != "" {
		if saved := m.draft.Scratch[m.activeComposerTarget]; saved != "" {
			m.editor.SetValue(saved)
		}
	}
	m.editor.Focus()
}
func (m *githubModel) update(msg tea.Msg) (githubModel, tea.Cmd) {
	switch msg := msg.(type) {
	case githubLoadedMsg:
		if msg.generation != m.generation || msg.ref != m.ref || (msg.sequence != 0 && msg.sequence != m.requestSequence[msg.kind]) {
			return *m, nil
		}
		if msg.kind != "pull" && msg.kind != "user" && m.pull != nil && msg.head != "" && msg.head != m.pull.Head.SHA {
			m.inFlight[msg.kind] = false
			m.syncLoading()
			return *m, m.showPane(m.pane)
		}
		m.inFlight[msg.kind] = false
		if msg.kind != "user" {
			if msg.err != nil {
				m.readErrors[msg.kind] = msg.err
			} else {
				delete(m.readErrors, msg.kind)
			}
			m.err = m.visibleReadError()
		}
		m.syncLoading()
		if msg.err != nil {
			if msg.kind == "files" {
				m.pendingJump = nil
			}
			if msg.kind == "user" {
				m.authErr = msg.err
				return *m, nil
			}
			return *m, nil
		}
		m.loaded[msg.kind] = true
		switch msg.kind {
		case "pull":
			pull := msg.data.(github.Pull)
			m.pull = &pull
			if m.account != "" {
				if err := m.restoreDraft(); err != nil {
					m.err = err
				}
			}
			if m.pane != reviewOverview {
				cmd := m.showPane(m.pane)
				return *m, cmd
			}
		case "user":
			m.authErr = nil
			m.account = msg.data.(github.User).Login
			if m.pull != nil {
				if err := m.restoreDraft(); err != nil {
					m.err = err
				}
			}
		case "files":
			m.files = msg.data.([]github.File)
			if m.pendingJump != nil {
				m.jumpToPendingFile()
			}
		case "commits":
			m.commits = msg.data.([]github.Commit)
		case "threads":
			m.threads = msg.data.([]github.Thread)
			if m.pendingDraftThread != "" {
				m.jumpToPendingDraftThread()
			}
		case "review-comments":
			m.reviewComments = msg.data.([]github.Comment)
		case "checks":
			m.checks = msg.data.([]github.Check)
		case "statuses":
			m.statuses = msg.data.([]github.Check)
		case "conversation":
			m.conversations = msg.data.([]github.Conversation)
		case "reviews":
			m.reviews = msg.data.([]github.Review)
		}
		return *m, nil
	case githubMutationMsg:
		if msg.generation != m.generation || msg.ref != m.ref {
			return *m, nil
		}
		m.busy = false
		if msg.err != nil {
			m.err = msg.err
			if github.DefinitelyRejected(msg.err) {
				m.uncertain = ""
				m.draft.Uncertain = ""
				m.status = "GitHub rejected the operation; no change was made."
				if err := m.saveDraft(); err != nil {
					m.err = err
				}
				return *m, nil
			}
			m.uncertain = msg.kind
			m.draft.Uncertain = msg.kind
			m.status = "GitHub outcome unconfirmed. Inspect GitHub, then use u to acknowledge."
			if err := m.saveDraft(); err != nil {
				m.err = err
			}
			return *m, nil
		}
		m.err = nil
		m.uncertain = ""
		m.draft.Uncertain = ""
		m.status = "GitHub confirmed " + msg.kind
		if msg.kind == "review" {
			if err := m.finishDraft(); err != nil {
				m.err = err
			}
		}
		if msg.kind != "review" {
			if err := m.saveDraft(); err != nil {
				m.err = err
			}
		}
		if msg.kind == "reply" {
			m.clearComposerText()
			m.composer = reviewNoComposer
			m.editor.Blur()
			if err := m.saveDraft(); err != nil {
				m.err = err
			}
		}
		m.loaded = map[string]bool{}
		m.readErrors = map[string]error{}
		m.inFlight = map[string]bool{}
		return *m, m.load("pull")
	case githubExternalResultMsg:
		if msg.generation != m.generation || msg.ref != m.ref {
			return *m, nil
		}
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.status = "Opened GitHub result in browser"
		}
		return *m, nil
	case githubLoginResultMsg:
		if msg.generation != m.generation || msg.ref != m.ref {
			return *m, nil
		}
		if msg.err != nil {
			m.err = fmt.Errorf("GitHub sign-in did not complete: %w", msg.err)
			return *m, nil
		}
		m.status = "GitHub authentication completed"
		if m.ref.Number != 0 {
			return *m, m.open(m.ref.String())
		}
		return *m, nil
	case githubDraftTick:
		if msg.generation == m.generation && msg.revision == m.draftRevision {
			if err := m.saveDraft(); err != nil {
				m.err = fmt.Errorf("could not save GitHub review draft: %w", err)
			}
		}
		return *m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	return *m, nil
}
func (m *githubModel) requestMutation(kind string) tea.Cmd {
	client := m.client
	if client == nil {
		client = github.New()
	}
	ref, generation := m.ref, m.generation
	account := m.account
	head := ""
	if m.pull != nil {
		head = m.pull.Head.SHA
	}
	event, body := m.reviewEvent, m.draft.Body
	pending := append([]github.InlineComment(nil), m.draft.Pending...)
	method := m.mergeMethod
	fileID := int64(0)
	threadID := ""
	threadResolve := false
	if m.inThread && m.threadIndex >= 0 && m.threadIndex < len(m.threads) {
		thread := m.threads[m.threadIndex]
		threadID = thread.ID
		threadResolve = !thread.IsResolved
		fileID = m.threadReplyID()
	}
	text := m.editor.Value()
	draftAction := kind == "draft"
	targetDraft := false
	if m.pull != nil {
		targetDraft = !m.pull.Draft
	}
	return func() tea.Msg {
		ctx := context.Background()
		var err error
		pinned, pinErr := client.PinAuthentication(ctx)
		if pinErr != nil {
			err = &github.RejectedError{Err: pinErr}
		} else {
			active, checkErr := pinned.WhoAmI(ctx)
			if checkErr != nil {
				err = &github.RejectedError{Err: checkErr}
			} else if account == "" || active.Login != account {
				err = &github.RejectedError{Err: errors.New("GitHub account changed; refresh and reauthenticate before writing")}
			} else {
				switch kind {
				case "review":
					err = pinned.SubmitReview(ctx, ref, head, event, body, pending)
				case "reply":
					if fileID == 0 {
						err = &github.RejectedError{Err: errors.New("thread reply target could not be confirmed")}
					} else {
						err = pinned.Reply(ctx, ref, fileID, text)
					}
				case "resolve":
					err = pinned.ResolveThread(ctx, threadID, threadResolve)
				case "merge":
					err = pinned.Merge(ctx, ref, head, method)
				case "draft":
					if draftAction {
						err = pinned.SetDraft(ctx, ref, head, targetDraft)
					}
				default:
					err = errors.New("unsupported GitHub operation")
				}
			}
		}
		return githubMutationMsg{generation: generation, ref: ref, kind: kind, err: err}
	}
}

type githubLoginResultMsg struct {
	generation uint64
	ref        github.Ref
	err        error
}

func (m *githubModel) updateKey(key tea.KeyMsg) (githubModel, tea.Cmd) {
	name := key.String()
	if m.busy {
		return *m, nil
	}
	if m.confirm != "" {
		if name == "y" || name == "Y" {
			kind := m.confirm
			m.confirm = ""
			if kind == "discard-pending" || kind == "discard-draft" || kind == "discard-all-pending" {
				if kind == "discard-all-pending" {
					m.draft.Pending = nil
					if len(m.draft.Pending) == 0 && m.pull != nil {
						m.draft.HeadSHA = m.pull.Head.SHA
					}
					m.selected = min(m.selected, max(0, m.paneCount()-1))
					m.status = "Pending review comments discarded locally"
					if err := m.saveDraft(); err != nil {
						m.err = err
					}
				} else {
					m.applyDraftDiscard()
				}
				return *m, nil
			}
			if kind == "verify-outcome" {
				previous := m.uncertain
				m.uncertain = ""
				m.draft.Uncertain = ""
				if err := m.saveDraft(); err != nil {
					m.uncertain, m.draft.Uncertain = previous, previous
					m.err = err
					return *m, nil
				}
				m.status = "Previous GitHub outcome acknowledged after external inspection"
				return *m, nil
			}
			m.uncertain = kind
			m.draft.Uncertain = kind
			if err := m.saveDraft(); err != nil {
				m.uncertain, m.draft.Uncertain = "", ""
				m.err = fmt.Errorf("could not preserve GitHub write intent: %w", err)
				return *m, nil
			}
			m.busy = true
			m.status = ""
			return *m, m.requestMutation(kind)
		}
		if name == "esc" || name == "n" || name == "N" {
			m.confirm = ""
		}
		return *m, nil
	}
	if m.composer != reviewNoComposer {
		if m.composer == reviewScratchComposer && (name == "esc" || name == "ctrl+s") {
			if name == "ctrl+s" && strings.TrimSpace(m.editor.Value()) == "" {
				m.err = errors.New("the draft is empty; use Discard to remove it safely")
				return *m, nil
			}
			m.rememberScratchEditor()
			m.composer = reviewNoComposer
			m.editor.Blur()
			m.status = "Unfinished text saved locally; no GitHub request sent"
			if err := m.saveDraft(); err != nil {
				m.err = err
			}
			return *m, nil
		}
		switch name {
		case "esc":
			if m.composer == reviewPendingComposer {
				if strings.TrimSpace(m.editor.Value()) != "" && m.pendingEditIndex >= 0 && m.pendingEditIndex < len(m.draft.Pending) {
					m.draft.Pending[m.pendingEditIndex].Body = m.editor.Value()
				}
			}
			m.rememberComposerText()
			m.composer = reviewNoComposer
			m.activeComposerTarget = ""
			m.editor.Blur()
			if err := m.saveDraft(); err != nil {
				m.err = err
			}
			return *m, nil
		case "ctrl+s":
			if m.uncertain != "" {
				m.err = errors.New("previous GitHub write may have succeeded; inspect GitHub, then confirm u to continue")
				return *m, nil
			}
			text := strings.TrimSpace(m.editor.Value())
			if m.composer == reviewPendingComposer {
				if text == "" {
					m.err = errors.New("a pending comment cannot be empty; use the discard action instead")
					return *m, nil
				}
				if m.pendingEditIndex < 0 || m.pendingEditIndex >= len(m.draft.Pending) {
					m.err = errors.New("pending comment no longer exists")
					return *m, nil
				}
				m.draft.Pending[m.pendingEditIndex].Body = m.editor.Value()
				m.clearComposerText()
				m.composer = reviewNoComposer
				m.editor.Blur()
				if err := m.saveDraft(); err != nil {
					m.err = err
				}
				return *m, nil
			}
			if m.composer == reviewInlineComposer {
				if text == "" {
					m.err = errors.New("inline comment cannot be empty")
					return *m, nil
				}
				if m.draft.Line <= 0 || m.draft.Side == "" || m.fileIndex >= len(m.files) {
					m.err = errors.New("selected diff line is not commentable")
					return *m, nil
				}
				m.draft.Pending = append(m.draft.Pending, github.InlineComment{
					Path: m.files[m.fileIndex].Filename,
					Line: m.draft.Line, Side: m.draft.Side, Body: m.editor.Value(),
				})
				m.clearComposerText()
				m.composer = reviewNoComposer
				m.editor.Blur()
				m.status = fmt.Sprintf("%d inline comment(s) queued for review submission", len(m.draft.Pending))
				if err := m.saveDraft(); err != nil {
					m.err = err
				}
				return *m, nil
			}
			if m.composer == reviewGeneralComposer {
				if (m.reviewEvent == "COMMENT" || m.reviewEvent == "REQUEST_CHANGES") && text == "" {
					m.err = errors.New("GitHub requires a review summary for comments and changes requested")
					return *m, nil
				}
				m.draft.Body = m.editor.Value()
				m.composer = reviewNoComposer
				m.editor.Blur()
				if err := m.saveDraft(); err != nil {
					m.err = err
					return *m, nil
				}
				m.confirm = "review"
				return *m, nil
			}
			if m.composer == reviewReplyComposer {
				if text == "" {
					m.err = errors.New("reply cannot be empty")
					return *m, nil
				}
				if err := m.saveDraft(); err != nil {
					m.err = err
					return *m, nil
				}
				m.confirm = "reply"
				return *m, nil
			}
		}
		before := m.editor.Value()
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(key)
		if m.editor.Value() != before {
			m.draftRevision++
			generation, revision := m.generation, m.draftRevision
			return *m, tea.Batch(cmd, tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg {
				return githubDraftTick{generation: generation, revision: revision}
			}))
		}
		return *m, cmd
	}

	if m.findActive {
		return *m, m.updateFilter(key)
	}
	if m.ref.Number == 0 {
		if len(m.links) > 1 {
			switch name {
			case "esc":
				return *m, func() tea.Msg { return popStateMsg{} }
			case "up", "k":
				m.selected = max(0, m.selected-1)
			case "down", "j":
				m.selected = min(len(m.links)-1, m.selected+1)
			case "enter":
				chosen := m.links[m.selected]
				m.links = nil
				cmd := m.open(chosen.String())
				return *m, cmd
			}
			return *m, nil
		}
		switch name {
		case "esc":
			return *m, func() tea.Msg { return popStateMsg{} }
		case "enter":
			cmd := m.open(m.prompt.Value())
			return *m, cmd
		}
		var cmd tea.Cmd
		m.prompt, cmd = m.prompt.Update(key)
		return *m, cmd
	}
	if m.pull == nil {
		switch name {
		case "esc":
			return *m, func() tea.Msg { return popStateMsg{} }

		}
		return *m, nil
	}
	if m.inDiff {
		switch name {
		case "esc":
			m.inDiff = false
			if returning := m.threadSourceReturn; returning != nil {
				m.threadSourceReturn = nil
				if returning.fromDraft {
					m.pane = reviewDraft
					m.inThread = false
				} else {
					m.pane = reviewThreads
					m.inThread = true
				}
				m.selected = returning.selected
				m.scroll = returning.scroll
				m.filterQuery = returning.filter
				return *m, nil
			}
			m.selected = filteredIndex(m.visibleIndices(), m.fileIndex)
			m.scroll = 0
			return *m, nil
		case "up", "k":
			m.selected = max(0, m.selected-1)
			return *m, nil
		case "down", "j":
			m.selected = min(max(0, len(m.diff)-1), m.selected+1)
			return *m, nil
		case "left", "h":
			m.horizontal = max(0, m.horizontal-8)
			return *m, nil
		case "right", "l":
			m.horizontal += 8
			return *m, nil
		case "pgup":
			m.selected = max(0, m.selected-max(1, m.height-8))
			return *m, nil
		case "pgdown":
			m.selected = min(max(0, len(m.diff)-1), m.selected+max(1, m.height-8))
			return *m, nil

		}
		return *m, nil
	}
	if m.inThread {
		switch name {
		case "esc":
			m.inThread = false
			m.pendingJump = nil
			m.scroll = 0
			if returning := m.draftThreadReturn; returning != nil {
				m.draftThreadReturn = nil
				m.pane = reviewDraft
				m.selected = returning.selected
				m.scroll = returning.scroll
				m.filterQuery = returning.filter
			}
			return *m, nil
		case "up", "k":
			m.scroll = max(0, m.scroll-1)
			return *m, nil
		case "down", "j":
			m.scroll++
			return *m, nil
		case "pgup":
			m.scroll = max(0, m.scroll-max(1, m.height-8))
			return *m, nil
		case "pgdown":
			m.scroll += max(1, m.height-8)
			return *m, nil

		}
		return *m, nil
	}

	switch name {
	case "esc":
		if err := m.saveDraft(); err != nil {
			m.err = err
			return *m, nil
		}
		return *m, func() tea.Msg { return popStateMsg{} }
	case "tab":
		cmd := m.showPane(reviewPane((int(m.pane) + 1) % len(reviewPaneNames)))
		return *m, cmd
	case "shift+tab":
		cmd := m.showPane(reviewPane((int(m.pane) + len(reviewPaneNames) - 1) % len(reviewPaneNames)))
		return *m, cmd
	case "up", "k":
		if m.pane == reviewOverview || m.pane == reviewConversation {
			m.scroll = max(0, m.scroll-1)
		} else {
			m.selected = max(0, m.selected-1)
		}
		return *m, nil
	case "down", "j":
		if m.pane == reviewOverview || m.pane == reviewConversation {
			m.scroll++
		} else {
			m.selected = min(max(0, m.paneCount()-1), m.selected+1)
		}
		return *m, nil
	case "pgup":
		if m.pane == reviewOverview || m.pane == reviewConversation {
			m.scroll = max(0, m.scroll-max(1, m.height-8))
		} else {
			m.selected = max(0, m.selected-max(1, m.height-8))
		}
		return *m, nil
	case "pgdown":
		if m.pane == reviewOverview || m.pane == reviewConversation {
			m.scroll += max(1, m.height-8)
		} else {
			m.selected = min(max(0, m.paneCount()-1), m.selected+max(1, m.height-8))
		}
		return *m, nil
	case "enter":
		if m.pane == reviewDraft {
			m.editSelectedDraft()
			return *m, nil
		}
		if m.pane == reviewFiles && m.selected < len(m.visibleIndices()) {
			fileIndex := m.visibleIndices()[m.selected]
			m.fileIndex = fileIndex
			m.diff = parsePatch(m.files[fileIndex].Patch)
			m.inDiff = true
			m.horizontal = 0
			m.selected = 0
			m.scroll = 0
		} else if m.pane == reviewThreads && m.selected < len(m.visibleIndices()) {
			m.threadIndex = m.visibleIndices()[m.selected]
			m.inThread = true
			m.scroll = 0
		} else if m.pane == reviewCommits && m.selected < len(m.visibleIndices()) {
			index := m.visibleIndices()[m.selected]
			return *m, m.openExternalURL("https://github.com/" + m.ref.Owner + "/" + m.ref.Repo + "/commit/" + m.commits[index].SHA)
		} else if m.pane == reviewChecks && m.selected < len(m.visibleIndices()) {
			index := m.visibleIndices()[m.selected]
			selected := githubCheckAt(m.checks, m.statuses, index)
			if selected.HTMLURL == "" {
				m.err = errors.New("this check has no link to open")
				return *m, nil
			}
			return *m, m.openExternalURL(selected.HTMLURL)
		}
		return *m, nil

	}
	return *m, nil
}
func githubLoginCmd(generation uint64, ref github.Ref) tea.Cmd {
	// This is the user's existing GitHub CLI sign-in, not an embedded
	// credential collection form.
	command := exec.Command("gh", "auth", "login", "--web", "-h", "github.com")
	return tea.ExecProcess(command, func(err error) tea.Msg {
		return githubLoginResultMsg{generation: generation, ref: ref, err: err}
	})
}
