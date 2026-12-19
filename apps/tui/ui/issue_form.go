package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/filepicker"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type formField int

const (
	fieldProject formField = iota
	fieldSummary
	fieldDescription
	fieldType
	fieldPriority
	fieldChoices
	fieldAssignee
	numFields // total count
)

type formModel struct {
	client              *ytcli.Client
	cfg                 *config.Config
	loading             bool
	isClone             bool
	cloneKey            string
	cloneIssueID        string
	isEdit              bool
	editKey             string
	generation          uint64
	err                 error
	errPopupShow        bool
	uncertainSubmission bool
	confirmRetry        bool
	spinner             spinner.Model
	width               int
	height              int
	focusIndex          formField
	formScroll          int
	sideScroll          int
	formScrollManual    bool
	sideScrollManual    bool

	// Inputs
	summaryInput  textinput.Model
	descTextArea  textarea.Model
	assigneeInput textinput.Model

	// Dropdowns
	projects            []ytcli.Project
	projectIndex        int
	projectPickerOpen   bool
	discardPrompt       bool
	initialSummary      string
	initialDescription  string
	initialAssignee     string
	projectPickerCursor int
	projectPickerInput  textinput.Model
	initialProjectCode  string

	typeIndex   int
	customTypes []string

	priorityIndex    int
	customPriorities []string

	projectTypes        map[string][]string
	projectPriorities   map[string][]string
	projectFieldsSeen   map[string]bool
	projectChoices      map[string][]ytcli.ChoiceField
	choiceSelected      map[string]map[string]bool
	choiceOriginal      map[string]map[string]bool
	choiceIssue         *ytcli.Issue
	choiceFieldIndex    int
	choiceCursor        int
	choiceOpen          bool
	choiceFilter        textinput.Model
	scalarPickerInitial string
	choiceErr           error
	scalarSelected      map[string]string
	scalarOriginal      map[string]string
	dateSelected        map[string]*int64
	dateOriginal        map[string]*int64
	dateOpen            bool
	dateCursor          time.Time
	datePointerDay      time.Time
	datePointerArmed    bool

	// Assignee autocomplete
	allUsers      []ytcli.User // all available members/users
	filteredUsers []ytcli.User // users matching current input
	userCursor    int          // highlighted row in suggestion list

	pastedImages     []SelectedFile
	completedIssueID string

	draftServer          string
	draftTarget          string
	draftPending         *issueFormDraft
	draftRevision        uint64
	draftPersistRevision string
	draftRestored        bool
	draftUnavailable     bool
	draftWarning         string
	draftDiscarded       bool

	filepicker       filepicker.Model
	filepickerActive bool
	zoxide           zoxideOverlay
}

func (m formModel) matchesAction(id, key string) bool {
	return matchesConfiguredAction(m.cfg, id, key)
}

func newFormModel(client *ytcli.Client, cfg *config.Config) formModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))

	sum := textinput.New()
	sum.Placeholder = "Summary of the issue"

	desc := textarea.New()
	desc.Placeholder = "Detailed description (Markdown supported)..."
	desc.SetHeight(10) // Bigger description field
	desc.ShowLineNumbers = false

	a := textinput.New()
	a.Placeholder = "Search assignees..."

	fp := filepicker.New()
	fp.Styles.Cursor = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface))
	fp.Styles.Selected = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Bold(true)
	fp.Styles.Directory = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Background(lipgloss.Color(ColorSurface))
	fp.Styles.File = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Background(lipgloss.Color(ColorSurface))
	fp.Styles.Symlink = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Background(lipgloss.Color(ColorSurface))
	fp.Styles.DisabledFile = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorOverlay)).Background(lipgloss.Color(ColorSurface))
	fp.Styles.Permission = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface))
	fp.Styles.FileSize = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext)).Background(lipgloss.Color(ColorSurface)).Width(7).Align(lipgloss.Right)
	fp.Styles.EmptyDirectory = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorOverlay)).Background(lipgloss.Color(ColorSurface)).PaddingLeft(2).SetString("Bummer. No Files Found.")
	if cfg != nil {
		if cfg.FilepickerSortBy == "Datetime" {
			fp.SortBy = filepicker.SortByDatetime
		}
		if cfg.FilepickerSortOrder == "desc" {
			fp.SortOrder = filepicker.SortDescending
		}
		if cfg.FilepickerLastDir != "" {
			if _, err := os.Stat(cfg.FilepickerLastDir); err == nil {
				if abs, err := filepath.Abs(cfg.FilepickerLastDir); err == nil {
					fp.CurrentDirectory = abs
				} else {
					fp.CurrentDirectory = cfg.FilepickerLastDir
				}
			}
		}
	}

	return formModel{
		client:        client,
		cfg:           cfg,
		spinner:       s,
		focusIndex:    fieldProject,
		summaryInput:  sum,
		descTextArea:  desc,
		assigneeInput: a,
		typeIndex:     0, // Default to "(Default)"
		priorityIndex: 0, // Default to "(Default)"
		filepicker:    fp,
		zoxide:        newZoxideOverlay(),
	}
}

type projectFieldsLoadedMsg struct {
	generation uint64
	project    string
	types      []string
	priorities []string
	fields     []ytcli.ChoiceField
	err        error
}

func (m formModel) loadProjectFieldsCmd(project string) tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		fields, err := client.GetProjectChoiceFields(project)
		msg := projectFieldsLoadedMsg{generation: m.generation, project: project, fields: fields, err: err}
		if err != nil {
			return msg
		}
		for _, field := range fields {
			if field.Name == "Type" {
				msg.types = field.Options
			}
			if field.Name == "Priority" {
				msg.priorities = field.Options
			}
		}
		return msg
	}
}

func (m formModel) changedProjectCmd() tea.Cmd {
	project := m.getSelectedProjectCode()
	if project == "" {
		return nil
	}
	return tea.Batch(m.loadProjectFieldsCmd(project), m.loadUsersCmd(project))
}

type formDataLoadedMsg struct {
	generation uint64
	issueKey   string
	issue      *ytcli.Issue
	err        error
}

type formContinueToIssueMsg struct {
	generation uint64
	issueID    string
}

type formSubmittedMsg struct {
	generation uint64
	baseSaved  bool
	issueID    string
	uploaded   []string
	err        error
}

type cloneSubmittedMsg struct {
	generation              uint64
	issueID                 string
	projectCodeToInvalidate string
}

type projectsLoadedMsg struct {
	generation uint64
	projects   []ytcli.Project
	err        error
}

type usersLoadedMsg struct {
	generation  uint64
	projectCode string
	users       []ytcli.User
	err         error
}

func (m formModel) loadFormDataCmd(key string) tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		issue, err := client.GetIssue(key)
		return formDataLoadedMsg{generation: m.generation, issueKey: key, issue: issue, err: err}
	}
}

func (m formModel) loadProjectsCmd() tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		projects, err := client.ListProjects()
		return projectsLoadedMsg{generation: m.generation, projects: projects, err: err}
	}
}

func (m formModel) loadUsersCmd(projectCode string) tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		var users []ytcli.User
		var err error
		if projectCode != "" {
			// Try project-specific members first.
			users, err = client.ListProjectMembers(projectCode)
		}
		// If no members returned (e.g. 403 / no project), fall back to all users.
		if len(users) == 0 {
			users, err = client.ListUsers()
		}
		return usersLoadedMsg{generation: m.generation, projectCode: projectCode, users: users, err: err}
	}
}

type editorFinishedMsg struct {
	tempPath string
	err      error
	readOnly bool
}

func (m formModel) openEditorCmd() tea.Cmd {
	editorParts, err := splitCommand(os.Getenv("EDITOR"))
	if err != nil {
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}
	if len(editorParts) == 0 {
		editorParts = []string{defaultEditorCommand()}
	}

	tempFile, err := os.CreateTemp("", "vela-desc-*.md")
	if err != nil {
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}

	if _, err := tempFile.WriteString(m.descTextArea.Value()); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempFile.Name())
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}

	bin := editorParts[0]
	args := append(editorParts[1:], tempFile.Name())

	c := exec.Command(bin, args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{tempPath: tempFile.Name(), err: err}
	})
}

func (m *formModel) setProjectByCode(code string) {
	for i, p := range m.projects {
		if strings.EqualFold(p.ShortName, code) {
			m.projectIndex = i
			return
		}
	}
}

func (m *formModel) setTypeByValue(val string) {
	if val == "" {
		m.typeIndex = 0 // (Default)
		return
	}
	opts := m.getTypes()
	for i, t := range opts {
		if strings.EqualFold(t, val) {
			m.typeIndex = i
			return
		}
	}
	m.customTypes = append(m.customTypes, val)
	m.typeIndex = len(opts)
}

func (m *formModel) setPriorityByValue(val string) {
	if val == "" {
		m.priorityIndex = 0 // (Default)
		return
	}
	opts := m.getPriorities()
	for i, p := range opts {
		if strings.EqualFold(p, val) {
			m.priorityIndex = i
			return
		}
	}
	m.customPriorities = append(m.customPriorities, val)
	m.priorityIndex = len(opts)
}

func (m formModel) getTypes() []string {
	var opts []string
	opts = append(opts, "(Default)")
	projectCode := m.getSelectedProjectCode()
	if m.projectFieldsSeen[projectCode] {
		opts = append(opts, m.projectTypes[projectCode]...)
	}
	opts = append(opts, m.customTypes...)
	return opts
}

func (m formModel) getSelectedProjectCode() string {
	if len(m.projects) > 0 && m.projectIndex >= 0 && m.projectIndex < len(m.projects) {
		return m.projects[m.projectIndex].ShortName
	}
	return m.initialProjectCode
}

func (m formModel) getPriorities() []string {
	var opts []string
	opts = append(opts, "(Default)")
	projectCode := m.getSelectedProjectCode()
	if m.projectFieldsSeen[projectCode] {
		opts = append(opts, m.projectPriorities[projectCode]...)
	}
	opts = append(opts, m.customPriorities...)
	return opts
}

// formTargetWidth returns the target width for form fields based on the
// current form width.
func (m formModel) wideFormLayout() bool {
	return m.width >= 110 && m.height >= 26
}

func (m formModel) formTargetWidth() int {
	if m.wideFormLayout() {
		return min(110, max(44, (m.width-10)*62/100))
	}
	return min(100, max(20, m.width-8))
}

func (m formModel) formSideWidth() int {
	if !m.wideFormLayout() {
		return m.formTargetWidth()
	}
	return max(22, m.width-m.formTargetWidth()-9)
}

// applyInputSizes applies the computed width to the stored input models so that
// cursor navigation and viewport scrolling stay consistent with rendering.
func (m *formModel) applyInputSizes() {
	targetWidth := m.formTargetWidth()
	m.summaryInput.Width = targetWidth - 16
	m.descTextArea.SetWidth(targetWidth - 4)
	descHeight := max(3, min(20, m.height-15))
	m.descTextArea.SetHeight(descHeight)
	if m.wideFormLayout() {
		m.assigneeInput.Width = max(8, m.formSideWidth()-18)
	} else {
		m.assigneeInput.Width = max(8, targetWidth-16)
	}
}

func (m *formModel) setupForm(data string) tea.Cmd {
	m.formScroll, m.sideScroll = 0, 0
	m.formScrollManual, m.sideScrollManual = false, false
	m.generation++
	m.isClone = false
	m.cloneKey = ""
	m.cloneIssueID = ""
	m.isEdit = false
	m.editKey = ""
	m.initialProjectCode = ""
	m.loading = false
	m.err = nil
	m.discardPrompt = false
	m.uncertainSubmission = false
	m.confirmRetry = false
	m.initialSummary = ""
	m.initialDescription = ""
	m.initialAssignee = ""
	m.summaryInput.SetValue("")
	m.descTextArea.SetValue("")
	m.assigneeInput.SetValue("")
	m.projects = nil
	m.projectIndex = 0
	m.typeIndex = 0
	m.priorityIndex = 0
	m.customTypes = nil
	m.customPriorities = nil
	m.projectTypes = make(map[string][]string)
	m.projectPriorities = make(map[string][]string)
	m.projectFieldsSeen = make(map[string]bool)
	m.projectChoices = make(map[string][]ytcli.ChoiceField)
	m.choiceSelected = make(map[string]map[string]bool)
	m.choiceOriginal = make(map[string]map[string]bool)
	m.choiceIssue = nil
	m.choiceOpen = false
	m.choiceFieldIndex = 0
	m.choiceErr = nil
	m.dateSelected = make(map[string]*int64)
	m.dateOriginal = make(map[string]*int64)
	m.dateOpen = false
	m.datePointerArmed = false
	m.allUsers = nil
	m.filteredUsers = nil
	m.userCursor = 0
	m.pastedImages = nil
	m.completedIssueID = ""
	m.filepickerActive = false
	m.zoxide = m.zoxide.close()
	m.applyInputSizes()
	m.prepareDraft(data)
	m.draftDiscarded = false

	var cmds []tea.Cmd
	cmds = append(cmds, m.loadProjectsCmd())
	cmds = append(cmds, m.loadUsersCmd("")) // load users; will be refreshed when project is known

	if strings.HasPrefix(data, "clone:") {
		m.isClone = true
		m.cloneKey = strings.TrimPrefix(data, "clone:")
		m.loading = true
		cmds = append(cmds, m.loadFormDataCmd(m.cloneKey))
	} else if strings.HasPrefix(data, "edit:") {
		m.isEdit = true
		m.editKey = strings.TrimPrefix(data, "edit:")
		m.loading = true
		cmds = append(cmds, m.loadFormDataCmd(m.editKey))
	} else if data != "" {
		m.initialProjectCode = data
		m.blurCurrent()
		m.focusIndex = fieldSummary
		m.focusCurrent()
	} else {
		m.initialProjectCode = ""
		m.blurCurrent()
		m.focusIndex = fieldProject
		m.focusCurrent()
	}

	return tea.Batch(cmds...)
}

func (m formModel) Init() tea.Cmd {
	return m.spinner.Tick
}

func (m formModel) Update(msg tea.Msg) (formModel, tea.Cmd) {
	var cmd tea.Cmd

	// Keep input sizes applied to the stored models so cursor navigation and
	// viewport scrolling use the same width as rendering.
	m.applyInputSizes()

	if m.filepickerActive {
		zres := applyFilepickerZoxide(m.zoxide, m.filepicker, msg)
		m.zoxide = zres.Overlay
		m.filepicker = zres.Picker
		if zres.Handled {
			if zres.Jumped && m.cfg != nil {
				if err := saveFilepickerPreferences(m.cfg, m.filepicker.SortBy.String(), m.filepicker.SortOrder.String(), m.filepicker.CurrentDirectory); err != nil {
					m.err = fmt.Errorf("could not save file picker preferences: %w", err)
					m.errPopupShow = true
				}
			}
			return m, zres.Cmd
		}
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.String() == "esc" || msg.String() == "q" {
				m.filepickerActive = false
				m.zoxide = m.zoxide.close()
				if m.cfg != nil {
					if err := saveFilepickerPreferences(m.cfg, m.filepicker.SortBy.String(), m.filepicker.SortOrder.String(), m.filepicker.CurrentDirectory); err != nil {
						m.err = fmt.Errorf("could not save file picker preferences: %w", err)
						m.errPopupShow = true
					}
				}
				return m, nil
			}
			var fpCmd tea.Cmd
			m.filepicker, fpCmd = m.filepicker.Update(msg)
			if didSelect, path := m.filepicker.DidSelectFile(msg); didSelect {
				m.filepickerActive = false
				m.zoxide = m.zoxide.close()
				if m.cfg != nil {
					if err := saveFilepickerPreferences(m.cfg, m.filepicker.SortBy.String(), m.filepicker.SortOrder.String(), m.filepicker.CurrentDirectory); err != nil {
						m.err = fmt.Errorf("could not save file picker preferences: %w", err)
						m.errPopupShow = true
					}
				}
				filename := fmt.Sprintf("file-%s-%s", time.Now().Format("20060102-150405"), filepath.Base(path))
				m.pastedImages = append(m.pastedImages, SelectedFile{
					Name: filename,
					Path: path,
				})
				ext := strings.ToLower(filepath.Ext(path))
				isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".bmp" || ext == ".webp"
				var markdownRef string
				if isImage {
					markdownRef = fmt.Sprintf("![%s](%s)", filename, filename)
				} else {
					markdownRef = fmt.Sprintf("[%s](%s)", filename, filename)
				}
				m.descTextArea.InsertString(markdownRef)
				return m, nil
			}
			return m, fpCmd
		default:
			var fpCmd tea.Cmd
			m.filepicker, fpCmd = m.filepicker.Update(msg)
			return m, fpCmd
		}
	}

	if m.projectPickerOpen {
		if key, ok := msg.(tea.KeyMsg); ok {
			return m, m.updateProjectPicker(key)
		}
		return m, nil
	}
	if m.dateOpen {
		if key, ok := msg.(tea.KeyMsg); ok {
			return m, m.updateDatePicker(key)
		}
	}
	if m.choiceOpen {
		if key, ok := msg.(tea.KeyMsg); ok {
			return m, m.updateChoicePicker(key)
		}
	}

	switch msg := msg.(type) {
	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case editorFinishedMsg:
		if msg.err != nil {
			m.err = msg.err
			if msg.tempPath != "" {
				_ = os.Remove(msg.tempPath)
			}
			return m, tea.ClearScreen
		}
		if msg.tempPath != "" {
			defer func() { _ = os.Remove(msg.tempPath) }()
			content, err := os.ReadFile(msg.tempPath)
			if err != nil {
				m.err = err
				return m, tea.ClearScreen
			}
			m.descTextArea.SetValue(string(content))
		}
		return m, tea.ClearScreen

	case usersLoadedMsg:
		if msg.generation != m.generation ||
			(msg.projectCode != "" && msg.projectCode != m.getSelectedProjectCode()) ||
			(msg.projectCode == "" && m.getSelectedProjectCode() != "") {
			return m, nil
		}
		if msg.err == nil {
			m.allUsers = msg.users
			m.filteredUsers = m.filterUsers(m.assigneeInput.Value())
			m.userCursor = 0
		}
		return m, nil

	case projectFieldsLoadedMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		if m.projectFieldsSeen == nil {
			m.projectFieldsSeen = make(map[string]bool)
			m.projectTypes = make(map[string][]string)
			m.projectPriorities = make(map[string][]string)
			m.projectChoices = make(map[string][]ytcli.ChoiceField)
		}
		if msg.err != nil {
			if m.getSelectedProjectCode() == msg.project {
				m.choiceErr = msg.err
			}
			return m, nil
		}
		m.projectFieldsSeen[msg.project] = true
		m.projectTypes[msg.project] = msg.types
		m.projectPriorities[msg.project] = msg.priorities
		m.projectChoices[msg.project] = msg.fields
		if m.getSelectedProjectCode() == msg.project {
			m.typeIndex = 0
			m.priorityIndex = 0
			if m.choiceIssue != nil && m.choiceIssue.Project != nil && m.choiceIssue.Project.ShortName == msg.project {
				m.prepareChoiceFields(m.choiceIssue)
				if len(msg.types) > 0 {
					m.setTypeByValue(m.choiceIssue.ExtractStringField("Type"))
				}
				if len(msg.priorities) > 0 {
					m.setPriorityByValue(m.choiceIssue.ExtractStringField("Priority"))
				}
			} else {
				m.prepareChoiceFields(nil)
			}
			m.choiceErr = nil
			m.applyPendingDraft()
		}
		return m, nil

	case projectsLoadedMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		if m.draftPending != nil && !m.isEdit && m.draftPending.Project != "" {
			m.initialProjectCode = m.draftPending.Project
		}
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			return m, nil
		}
		m.projects = msg.projects
		if (m.isEdit || m.isClone) && m.initialProjectCode == "" {
			return m, nil
		}
		if m.initialProjectCode != "" {
			m.setProjectByCode(m.initialProjectCode)
			return m, m.changedProjectCmd()
		}
		return m, m.changedProjectCmd()

	case formDataLoadedMsg:
		if msg.generation != m.generation ||
			(m.isEdit && msg.issueKey != m.editKey) ||
			(m.isClone && msg.issueKey != m.cloneKey) ||
			(!m.isEdit && !m.isClone) {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			m.errPopupShow = true
			return m, nil
		}

		issue := msg.issue
		if issue == nil {
			m.err = fmt.Errorf("issue not found")
			m.errPopupShow = true
			return m, nil
		}
		if m.isClone {
			m.summaryInput.SetValue("Clone: " + terminalLine(issue.Summary))
			if issue != nil {
				m.cloneIssueID = issue.ID
			}
		} else { // edit mode
			m.summaryInput.SetValue(terminalLine(issue.Summary))
		}
		m.descTextArea.SetValue(terminalText(issue.Description))
		m.assigneeInput.SetValue(terminalLine(issue.AssigneeLogin()))
		m.initialSummary = m.summaryInput.Value()
		m.initialDescription = m.descTextArea.Value()
		m.initialAssignee = m.assigneeInput.Value()
		m.choiceIssue = issue
		if issue.Project == nil || issue.Project.ShortName == "" {
			m.err = fmt.Errorf("issue project is unavailable")
			m.errPopupShow = true
			return m, nil
		}
		m.initialProjectCode = issue.Project.ShortName
		if len(m.projects) > 0 {
			m.setProjectByCode(m.initialProjectCode)
		}
		m.blurCurrent()
		m.focusIndex = fieldSummary
		m.focusCurrent()
		return m, m.changedProjectCmd()

	case formSubmittedMsg:
		if msg.generation != m.generation {
			return m, nil
		}
		m.loading = false
		if msg.baseSaved && msg.issueID != "" {
			m.pastedImages = remainingImages(m.pastedImages, msg.uploaded)
			if len(m.pastedImages) > 0 {
				var pendingRevision string
				if err := savePendingAttachments(m.client, msg.issueID, m.pastedImages, &pendingRevision); err != nil {
					m.err = fmt.Errorf("issue %s saved but pending attachments could not be preserved: %w", msg.issueID, err)
					m.errPopupShow = true
					m.completedIssueID = msg.issueID
					return m, nil
				}
			}
			m.uncertainSubmission = false
			m.draftRevision++
			m.draftDiscarded = true
			if err := m.clearDraft(); err != nil {
				m.uncertainSubmission = true
				m.err = fmt.Errorf("issue %s was saved, but local draft cleanup failed: %w", msg.issueID, err)
				m.errPopupShow = true
				m.completedIssueID = msg.issueID
				return m, nil
			}
		}
		if msg.err == nil {
			m.uncertainSubmission = false
			m.draftRevision++
			m.draftDiscarded = true
			if err := m.clearDraft(); err != nil {
				m.uncertainSubmission = true
				m.draftWarning = fmt.Sprintf("Issue saved, but local draft cleanup failed: %v", err)
			}
		}
		if msg.err != nil {
			// The server may have committed a create before its reply was lost.
			// Never silently offer another identical create on an unknown result.
			if !m.isEdit && !msg.baseSaved && msg.issueID == "" {
				m.uncertainSubmission = !ytcli.DefinitelyRejected(msg.err)
				if err := m.persistDraft(); err != nil {
					m.draftWarning = "Could not update the submitted draft: " + err.Error()
				}
			}
			if msg.baseSaved && msg.issueID != "" {
				m.completedIssueID = msg.issueID
				m.err = fmt.Errorf("issue %s is saved, but a follow-up operation failed: %w; open the saved issue to retry missing attachments or links", msg.issueID, msg.err)
			} else {
				m.err = msg.err
			}
			m.errPopupShow = true
			return m, nil
		}
		var proj string
		if len(m.projects) > 0 && m.projectIndex >= 0 && m.projectIndex < len(m.projects) {
			proj = m.projects[m.projectIndex].ShortName
		} else {
			proj = m.initialProjectCode
		}
		if m.isClone {
			return m, func() tea.Msg {
				return cloneSubmittedMsg{generation: m.generation, issueID: msg.issueID, projectCodeToInvalidate: proj}
			}
		}
		return m, func() tea.Msg {
			return popStateMsg{projectCodeToInvalidate: proj}
		}

	case tea.KeyMsg:
		if m.confirmRetry {
			switch msg.String() {
			case "y", "Y":
				m.confirmRetry = false
				m.uncertainSubmission = false
				return m.submitForm()
			case "n", "N", "esc":
				m.confirmRetry = false
			}
			return m, nil
		}
		if m.completedIssueID != "" && !m.errPopupShow {
			if msg.String() == "enter" || m.matchesAction("form.submit", msg.String()) {
				id := m.completedIssueID
				return m, func() tea.Msg { return formContinueToIssueMsg{generation: m.generation, issueID: id} }
			}
			if msg.String() == "esc" {
				return m, func() tea.Msg { return popStateMsg{} }
			}
			return m, nil
		}
		if m.discardPrompt {
			switch msg.String() {
			case "y", "Y":
				m.discardPrompt = false
				if err := m.clearDraft(); err != nil {
					m.draftWarning = err.Error()
					m.err = err
					m.errPopupShow = true
					return m, nil
				}
				m.draftDiscarded = true
				m.draftRevision++
				return m, func() tea.Msg { return popStateMsg{} }
			case "n", "N", "esc", "enter":
				m.discardPrompt = false
			}
			return m, nil
		}
		// Handle error popup keys
		if m.errPopupShow {
			if msg.String() == "y" && m.err != nil {
				_ = clipboard.WriteAll(m.err.Error())
			}
			m.errPopupShow = false
			m.err = nil
			return m, nil
		}
		if m.matchesAction("form.submit", msg.String()) {
			return m.submitForm()
		}
		if m.matchesAction("form.attach", msg.String()) && !m.loading && m.focusIndex == fieldDescription {
			m.filepickerActive = true
			m.filepicker.SetHeight(max(4, m.height-14))
			return m, m.filepicker.Init()
		}
		if m.matchesAction("form.editor", msg.String()) && !m.loading && m.focusIndex == fieldDescription {
			return m, m.openEditorCmd()
		}
		switch msg.String() {
		case "enter", " ":
			if m.focusIndex == fieldProject && !m.isEdit && !m.loading {
				m.openProjectPicker()
				return m, nil
			}
			if m.focusIndex == fieldChoices && !m.loading {
				m.openChoicePicker()
				return m, nil
			}
		case "ctrl+v", "ctrl+shift+v", "ctrl+V":
			if !m.loading && m.focusIndex == fieldDescription {
				imgBytes, contentType, err := getClipboardImage()
				if err == nil && len(imgBytes) > 0 {
					ext := "png"
					if contentType == "image/jpeg" {
						ext = "jpg"
					}
					filename := fmt.Sprintf("pasted-image-%s-%d.%s", time.Now().Format("20060102-150405"), len(m.pastedImages)+1, ext)
					m.pastedImages = append(m.pastedImages, SelectedFile{
						Name:        filename,
						Bytes:       imgBytes,
						ContentType: contentType,
					})
					m.descTextArea.InsertString(fmt.Sprintf("![%s](%s)", filename, filename))
					return m, nil
				} else if err != nil {
					m.err = err
					m.errPopupShow = true
				}
			}
		case "esc":
			if !m.loading {
				if m.hasUnsavedChanges() {
					m.discardPrompt = true
					return m, nil
				}
				return m, func() tea.Msg { return popStateMsg{} }
			}

		case "tab", "down":
			// If assignee field is focused and suggestions are showing, navigate suggestions.
			if m.focusIndex == fieldAssignee && len(m.filteredUsers) > 0 {
				if msg.String() == "tab" {
					// Tab selects current suggestion.
					if m.userCursor >= 0 && m.userCursor < len(m.filteredUsers) {
						selected := m.filteredUsers[m.userCursor].Login
						m.assigneeInput.SetValue(selected)
						m.assigneeInput.CursorEnd()
						m.filteredUsers = nil
						m.userCursor = 0
						return m, nil
					}
				} else {
					// Down moves cursor in suggestions.
					m.userCursor = (m.userCursor + 1) % len(m.filteredUsers)
					return m, nil
				}
			}
			if m.focusIndex == fieldDescription {
				if msg.String() == "down" {
					m.descTextArea, cmd = m.descTextArea.Update(msg)
					return m, cmd
				}
			}
			m.nextField()
			return m, nil

		case "shift+tab", "up":
			// If assignee field is focused and suggestions are showing, navigate suggestions.
			if m.focusIndex == fieldAssignee && len(m.filteredUsers) > 0 && msg.String() == "up" {
				m.userCursor--
				if m.userCursor < 0 {
					m.userCursor = len(m.filteredUsers) - 1
				}
				return m, nil
			}
			if m.focusIndex == fieldDescription {
				if msg.String() == "up" {
					m.descTextArea, cmd = m.descTextArea.Update(msg)
					return m, cmd
				}
			}
			m.prevField()
			return m, nil

		case "left", "h":
			if m.focusIndex == fieldChoices {
				fields := m.applicableChoiceFields()
				if len(fields) > 0 {
					m.choiceFieldIndex = (m.choiceFieldIndex - 1 + len(fields)) % len(fields)
				}
				return m, nil
			}
			if m.focusIndex == fieldProject || m.focusIndex == fieldType || m.focusIndex == fieldPriority {
				switch m.focusIndex {
				case fieldProject:
					if len(m.projects) > 0 {
						m.projectIndex = (m.projectIndex - 1 + len(m.projects)) % len(m.projects)
					}
					return m, m.changedProjectCmd()
				case fieldType:
					opts := m.getTypes()
					if len(opts) > 0 {
						m.typeIndex = (m.typeIndex - 1 + len(opts)) % len(opts)
					}
					return m, nil
				case fieldPriority:
					opts := m.getPriorities()
					if len(opts) > 0 {
						m.priorityIndex = (m.priorityIndex - 1 + len(opts)) % len(opts)
					}
					return m, nil
				}
			}
			switch m.focusIndex {
			case fieldSummary:
				m.summaryInput, cmd = m.summaryInput.Update(msg)
			case fieldDescription:
				m.descTextArea, cmd = m.descTextArea.Update(msg)
			case fieldAssignee:
				m.assigneeInput, cmd = m.assigneeInput.Update(msg)
				if m.focusIndex == fieldAssignee {
					m.filteredUsers = m.filterUsers(m.assigneeInput.Value())
					m.userCursor = 0
				}
			}
			return m, cmd

		case "right", "l":
			if m.focusIndex == fieldChoices {
				fields := m.applicableChoiceFields()
				if len(fields) > 0 {
					m.choiceFieldIndex = (m.choiceFieldIndex + 1) % len(fields)
				}
				return m, nil
			}
			if m.focusIndex == fieldProject || m.focusIndex == fieldType || m.focusIndex == fieldPriority {
				switch m.focusIndex {
				case fieldProject:
					if len(m.projects) > 0 {
						m.projectIndex = (m.projectIndex + 1) % len(m.projects)
					}
					return m, m.changedProjectCmd()
				case fieldType:
					opts := m.getTypes()
					if len(opts) > 0 {
						m.typeIndex = (m.typeIndex + 1) % len(opts)
					}
					return m, nil
				case fieldPriority:
					opts := m.getPriorities()
					if len(opts) > 0 {
						m.priorityIndex = (m.priorityIndex + 1) % len(opts)
					}
					return m, nil
				}
			}
			switch m.focusIndex {
			case fieldSummary:
				m.summaryInput, cmd = m.summaryInput.Update(msg)
			case fieldDescription:
				m.descTextArea, cmd = m.descTextArea.Update(msg)
			case fieldAssignee:
				m.assigneeInput, cmd = m.assigneeInput.Update(msg)
				if m.focusIndex == fieldAssignee {
					m.filteredUsers = m.filterUsers(m.assigneeInput.Value())
					m.userCursor = 0
				}
			}
			return m, cmd

		default:
			// Jump to option by starting letter for dropdowns
			char := strings.ToLower(msg.String())
			if len(char) == 1 && char[0] >= 'a' && char[0] <= 'z' {
				switch m.focusIndex {
				case fieldType:
					opts := m.getTypes()
					for i, opt := range opts {
						if strings.HasPrefix(strings.ToLower(opt), char) {
							m.typeIndex = i
							break
						}
					}
					return m, nil
				case fieldPriority:
					opts := m.getPriorities()
					for i, opt := range opts {
						if strings.HasPrefix(strings.ToLower(opt), char) {
							m.priorityIndex = i
							break
						}
					}
					return m, nil
				case fieldProject:
					for i, p := range m.projects {
						if strings.HasPrefix(strings.ToLower(p.ShortName), char) || strings.HasPrefix(strings.ToLower(p.Name), char) {
							m.projectIndex = i
							break
						}
					}
					return m, m.changedProjectCmd()
				}
			}

			// Navigate suggestion list with arrow keys when assignee is focused
			if m.focusIndex == fieldAssignee && len(m.filteredUsers) > 0 {
				switch msg.String() {
				case "up":
					m.userCursor--
					if m.userCursor < 0 {
						m.userCursor = len(m.filteredUsers) - 1
					}
					return m, nil
				case "down":
					m.userCursor++
					if m.userCursor >= len(m.filteredUsers) {
						m.userCursor = 0
					}
					return m, nil
				case "tab", "enter":
					if m.userCursor >= 0 && m.userCursor < len(m.filteredUsers) {
						selected := m.filteredUsers[m.userCursor].Login
						m.assigneeInput.SetValue(selected)
						m.assigneeInput.CursorEnd()
						m.filteredUsers = nil
						m.userCursor = 0
						return m, nil
					}
				}
			}

			// Forward keys to the currently focused input
			switch m.focusIndex {
			case fieldSummary:
				m.summaryInput, cmd = m.summaryInput.Update(msg)
			case fieldDescription:
				m.descTextArea, cmd = m.descTextArea.Update(msg)
			case fieldAssignee:
				m.assigneeInput, cmd = m.assigneeInput.Update(msg)
				m.filteredUsers = m.filterUsers(m.assigneeInput.Value())
				m.userCursor = 0
			}
			return m, cmd
		}
	}
	return m, nil
}

// filterUsers returns users whose FullName or Login contains the query (case-insensitive).
// Returns nil for special keywords (me, unassigned, etc.) so they are submitted as-is.
func (m formModel) filterUsers(query string) []ytcli.User {
	if len(m.allUsers) == 0 {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	// Special keywords bypass the suggestion list.
	if q == "me" || q == "unassigned" || q == "unassign" || q == "none" || q == "-" {
		return nil
	}
	if q == "" {
		// Show all when field is empty but focused
		result := make([]ytcli.User, len(m.allUsers))
		copy(result, m.allUsers)
		if len(result) > 8 {
			result = result[:8]
		}
		return result
	}
	var result []ytcli.User
	for _, u := range m.allUsers {
		if strings.Contains(strings.ToLower(u.FullName), q) ||
			strings.Contains(strings.ToLower(u.Login), q) {
			result = append(result, u)
			if len(result) >= 8 {
				break
			}
		}
	}
	return result
}

func (m formModel) assigneeForSubmission() string {
	for _, choice := range m.applicableChoiceFields() {
		if strings.EqualFold(choice.Name, "Assignee") && strings.HasPrefix(choice.ValueType, "user[") {
			return ""
		}
	}
	return m.assigneeInput.Value()
}

func (m formModel) isFieldAvailable(field formField) bool {
	if field == fieldProject && m.isEdit {
		return false
	}
	if field == fieldType || field == fieldPriority {
		return false
	}
	if field == fieldAssignee {
		for _, choice := range m.applicableChoiceFields() {
			if strings.EqualFold(choice.Name, "Assignee") && strings.HasPrefix(choice.ValueType, "user[") {
				return false
			}
		}
	}
	if field == fieldChoices {
		project := m.getSelectedProjectCode()
		return m.projectFieldsSeen[project] && len(m.applicableChoiceFields()) > 0
	}

	return true
}

func (m *formModel) nextField() {
	m.formScrollManual, m.sideScrollManual = false, false
	m.blurCurrent()
	for {
		m.focusIndex = (m.focusIndex + 1) % numFields
		if m.isFieldAvailable(m.focusIndex) {
			break
		}
	}
	m.focusCurrent()
}
func (m *formModel) prevField() {
	m.formScrollManual, m.sideScrollManual = false, false
	m.blurCurrent()
	for {
		m.focusIndex = (m.focusIndex - 1 + numFields) % numFields
		if m.isFieldAvailable(m.focusIndex) {
			break
		}
	}
	m.focusCurrent()
}

func (m *formModel) blurCurrent() {
	switch m.focusIndex {
	case fieldSummary:
		m.summaryInput.Blur()
	case fieldDescription:
		m.descTextArea.Blur()
	case fieldAssignee:
		m.assigneeInput.Blur()
	}
}

func (m *formModel) focusCurrent() {
	switch m.focusIndex {
	case fieldSummary:
		m.summaryInput.Focus()
	case fieldDescription:
		m.descTextArea.Focus()
	case fieldAssignee:
		m.assigneeInput.Focus()
		// Populate suggestions whenever the field gains focus
		if len(m.allUsers) > 0 {
			m.filteredUsers = m.filterUsers(m.assigneeInput.Value())
			m.userCursor = 0
		}
	}
}

func (m formModel) footerHelp() string {
	if m.filepickerActive {
		return StyleHelp.Render("↑↓ Navigate · Enter Select · Esc Back")
	}
	if m.projectPickerOpen || m.choiceOpen {
		return StyleHelp.Render("Type to find · " + configuredActionHint(m.cfg, "picker.previous") + "/" + configuredActionHint(m.cfg, "picker.next") + " Move · " + configuredActionHint(m.cfg, "picker.open") + " Choose · " + configuredActionHint(m.cfg, "picker.cancel") + " Close")
	}
	if m.dateOpen {
		return StyleHelp.Render(configuredActionHint(m.cfg, "calendar.previousDay") + "/" + configuredActionHint(m.cfg, "calendar.nextDay") + " Day · " + configuredActionHint(m.cfg, "calendar.select") + " Choose · " + configuredActionHint(m.cfg, "calendar.cancel") + " Close")
	}
	return StyleHelp.Render("Tab/Shift+Tab Fields · " + configuredActionHint(m.cfg, "form.submit") + " Save · Esc Cancel")
}

func (m formModel) View() string {
	view, _, _ := m.renderForm()
	return view
}

func (m formModel) renderForm() (string, []formHitbox, formViewportState) {
	// Non-popup errors (e.g. load failures before form is shown) fall through to
	// the spinner/loading path or are shown inline. Popup errors are rendered as
	// an overlay after building the full form view below.

	if m.loading {
		statusText := "Creating issue..."
		if m.isClone {
			statusText = "Loading clone details..."
		} else if m.isEdit {
			statusText = "Loading issue details..."
		}
		if m.summaryInput.Value() != "" {
			if m.isEdit {
				statusText = "Updating issue..."
			} else if m.isClone {
				statusText = "Creating cloned issue..."
			} else {
				statusText = "Creating issue..."
			}
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			lipgloss.JoinHorizontal(lipgloss.Center, m.spinner.View(), " "+statusText)), nil, formViewportState{}
	}

	titleText := "New issue"
	if m.isClone {
		titleText = "Clone: " + m.cloneKey
	}
	if m.isEdit {
		titleText = "Edit: " + m.editKey
	}
	title := StyleTitle.Render(titleText)
	width := m.formTargetWidth()
	wide := m.wideFormLayout()
	sideWidth := m.formSideWidth()
	m.applyInputSizes()
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSubtext))
	focusedLabel := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet)).Bold(true)
	var blocks, sideBlocks []string
	choiceFields := m.applicableChoiceFields()
	var hitboxes []formHitbox
	focusLine, sideFocusLine := 0, 0
	line, sideLine := 0, 2
	add := func(field formField, value string) {
		side := wide && (field == fieldChoices || field == fieldAssignee)
		start := line
		if side {
			start = sideLine - 2
		}
		if field == fieldChoices {
			for index := range choiceFields {
				hitboxes = append(hitboxes, formHitbox{field: fieldChoices, choiceIndex: index, row: start + index, side: side})
			}
		} else {
			hitboxes = append(hitboxes, formHitbox{field: field, row: start, height: lipgloss.Height(value), side: side})
		}
		if side {
			if field == m.focusIndex {
				sideFocusLine = sideLine
			}
			sideBlocks = append(sideBlocks, value)
			sideLine += lipgloss.Height(value)
			return
		}
		if field == m.focusIndex {
			focusLine = line
		}
		blocks = append(blocks, value)
		line += lipgloss.Height(value)
	}
	row := func(field formField, name, value string, targetWidth int) string {
		focus := field == m.focusIndex
		style := labelStyle
		prefix := "  "
		if focus {
			style = focusedLabel
			prefix = "▸ "
		}
		label := style.Render(prefix + fmt.Sprintf("%-13s", name))
		value = truncateCells(value, max(10, targetWidth-18))
		if focus && (field == fieldProject || field == fieldType || field == fieldPriority) {
			value = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorCyan)).Render(value)
		}
		return label + " " + value
	}
	project := "Loading projects..."
	if len(m.projects) > 0 && m.projectIndex < len(m.projects) {
		selected := m.projects[m.projectIndex]
		project = terminalLine(selected.ShortName + " · " + selected.Name)
	} else if m.initialProjectCode != "" {
		project = m.initialProjectCode
	}
	if m.isEdit {
		project += " (read only)"
	} else {
		project = "‹ " + project + " ›"
	}
	add(fieldProject, row(fieldProject, "Project", project, width))
	add(fieldSummary, row(fieldSummary, "Summary", m.summaryInput.View(), width))
	descLabel := labelStyle
	descPrefix := "  "
	if m.focusIndex == fieldDescription {
		descLabel = focusedLabel
		descPrefix = "▸ "
	}
	add(fieldDescription, descLabel.Render(descPrefix+"Description")+"\n"+m.descTextArea.View())
	if len(choiceFields) > 0 {
		focusStart := line
		if wide {
			focusStart = sideLine
		}
		renderWidth := width
		if wide {
			renderWidth = sideWidth - 4
		}
		add(fieldChoices, m.renderChoiceFields(renderWidth))
		if m.focusIndex == fieldChoices {
			if wide {
				sideFocusLine = focusStart + m.choiceFieldIndex
			} else {
				focusLine = focusStart + m.choiceFieldIndex
			}
		}
	}
	if m.isFieldAvailable(fieldAssignee) {
		renderWidth := width
		if wide {
			renderWidth = sideWidth - 4
		}
		add(fieldAssignee, row(fieldAssignee, "Assignee", m.assigneeInput.View(), renderWidth))
	}
	if m.focusIndex == fieldAssignee && len(m.filteredUsers) > 0 {
		suggestions := renderAssigneeSuggestions(m.filteredUsers, m.userCursor)
		if wide {
			sideBlocks = append(sideBlocks, suggestions)
		} else {
			blocks = append(blocks, suggestions)
		}
	}
	if m.choiceErr != nil {
		if wide {
			sideBlocks = append(sideBlocks, StyleErrorMessage.Render(terminalLine(m.choiceErr.Error())))
		} else {
			blocks = append(blocks, StyleErrorMessage.Render(terminalLine(m.choiceErr.Error())))
		}
	}
	bodyHeight := m.height - 4
	if bodyHeight < 3 {
		bodyHeight = 3
	}
	v := viewport.New(width+2, bodyHeight)
	mainContent := strings.Join(blocks, "\n")
	v.SetContent(mainContent)
	if m.formScrollManual {
		v.SetYOffset(m.formScroll)
	} else if focusLine >= bodyHeight-2 {
		v.SetYOffset(focusLine - bodyHeight/2)
	}
	state := formViewportState{mainOffset: v.YOffset, mainMax: max(0, lipgloss.Height(mainContent)-bodyHeight)}
	editorContent := v.View()
	if wide {
		sideContent := lipgloss.JoinVertical(lipgloss.Left,
			StyleTitle.Render("Project fields"), "",
			strings.Join(sideBlocks, "\n"))
		sideHeight := max(4, min(bodyHeight-2, lipgloss.Height(sideContent)+1))
		sideViewport := viewport.New(max(12, sideWidth-4), sideHeight)
		sideViewport.SetContent(sideContent)
		if m.sideScrollManual {
			sideViewport.SetYOffset(m.sideScroll)
		} else if sideFocusLine >= sideViewport.Height-2 {
			sideViewport.SetYOffset(sideFocusLine - sideViewport.Height/2)
		}
		state.sideOffset = sideViewport.YOffset
		state.sideMax = max(0, lipgloss.Height(sideContent)-sideViewport.Height)
		state.sideHeader = lipgloss.Height(lipgloss.JoinVertical(lipgloss.Left, StyleTitle.Render("Project fields"), ""))
		state.sideHeight = sideViewport.Height
		border := lipgloss.Color(ColorOverlay)
		if m.focusIndex == fieldChoices || m.focusIndex == fieldAssignee {
			border = lipgloss.Color(ColorViolet)
		}
		rail := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
			BorderForeground(border).Width(sideWidth - 2).
			Render(sideViewport.View())
		editorContent = lipgloss.JoinHorizontal(lipgloss.Top, v.View(), "  ", rail)
	}
	if m.draftRestored {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleSubtext.Render("Unfinished draft restored · "+configuredActionHint(m.cfg, "form.submit")+" Save · Esc Discard"))
	}
	if m.draftWarning != "" {
		title = lipgloss.JoinVertical(lipgloss.Left, title, StyleErrorMessage.Render(terminalLine(m.draftWarning)))
	}
	view := lipgloss.JoinVertical(lipgloss.Left, title, editorContent)
	if m.filepickerActive {
		view = overlayFilepickerPopups(view, m.renderFilePickerPopup(), m.zoxide.render(m.width, m.height), m.width, m.height)
	}

	// Map interaction rows from the exact blocks and viewport offsets used to
	// paint them. Field names, punctuation and translations do not define hits.
	titleRows := lipgloss.Height(title)
	for i := range hitboxes {
		hit := &hitboxes[i]
		if hit.side {
			hit.x0 = width + 5 // viewport, two-cell gap, left border
			hit.x1 = hit.x0 + max(1, sideWidth-4)
			hit.y0 = titleRows + 1 + state.sideHeader + hit.row - state.sideOffset
			hit.clipTop = titleRows + 1
			hit.clipBottom = hit.clipTop + state.sideHeight
		} else {
			hit.x0, hit.x1 = 0, width+2
			hit.y0 = titleRows + hit.row - state.mainOffset
			hit.clipTop = titleRows
			hit.clipBottom = titleRows + bodyHeight
		}
		if hit.height == 0 {
			hit.height = 1
		}
	}
	return view, hitboxes, state
}

func (m formModel) renderRetryPrompt() string {
	width := min(54, max(16, m.width-8))
	message := "The previous create may already exist. Verify in YouTrack before retrying to avoid a duplicate."
	lines := []string{
		StyleTitle.Render("Create outcome unknown"),
		"",
		ansi.Wrap(message, max(12, width-4), " "),
		"",
		StyleHelp.Render("y Retry deliberately · Esc Keep draft"),
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Padding(1, 1).Width(width).Render(strings.Join(lines, "\n"))
}

func (m formModel) renderErrorPopup() string {
	title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true).Render("Error")
	// Preserve the actions in every terminal. The complete server error can
	// always be copied if the terminal is too short for every detail.
	width := min(56, max(12, m.width-8))
	wrapped := ansi.Wrap(terminalText(m.err.Error()), max(8, width-2), " ")
	lines := strings.Split(wrapped, "\n")
	visible := max(1, m.height-10)
	if len(lines) > visible {
		lines = append(lines[:max(0, visible-1)], "… (y to copy the full error)")
	}
	actions := "y Copy full error · Esc Dismiss"
	if m.width < 55 {
		actions = "y Copy · Esc Dismiss"
	}
	content := lipgloss.JoinVertical(lipgloss.Left,
		title, "", strings.Join(lines, "\n"), "",
		StyleHelp.Render(actions))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorRed)).
		Background(lipgloss.Color(ColorSurface)).
		Padding(1, 2).Width(width).Render(content)
}

func (m formModel) renderFilePickerPopup() string {
	var fpView strings.Builder
	fpView.WriteString(lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(ColorViolet)).
		Background(lipgloss.Color(ColorSurface)).
		Render("📂  Select File to Attach") + "\n\n")

	fpView.WriteString(lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorSubtext)).
		Background(lipgloss.Color(ColorSurface)).
		Render("Dir: "+terminalLine(m.filepicker.CurrentDirectory)) + "\n\n")

	fpView.WriteString(m.filepicker.View())

	sortInfo := fmt.Sprintf("Sort: %s (%s)  [s] Toggle Type  [o] Toggle Order  [z] zoxide", m.filepicker.SortBy.String(), m.filepicker.SortOrder.String())
	fpView.WriteString(lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorCyan)).
		Background(lipgloss.Color(ColorSurface)).
		Render(sortInfo) + "\n")

	popupContent := fpView.String()

	popup := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Background(lipgloss.Color(ColorSurface)).
		Padding(1, 2).
		Render(popupContent)

	return popup
}

// renderAssigneeSuggestions renders a vertical dropdown list of user suggestions.
func renderAssigneeSuggestions(users []ytcli.User, cursor int) string {
	var lines []string
	for i, u := range users {
		label := u.FullName
		if label == "" {
			label = u.Login
		} else if u.Login != "" {
			label = fmt.Sprintf("%s (%s)", u.FullName, u.Login)
		}
		label = terminalLine(label)
		if i == cursor {
			lines = append(lines, lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorCyan)).
				Bold(true).
				Render("  ▶ "+label))
		} else {
			lines = append(lines, lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorSubtext)).
				Render("    "+label))
		}
	}
	return strings.Join(lines, "\n")
}
