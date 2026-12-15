package ui

import (
	"fmt"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/filepicker"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"os"
	"path/filepath"
	"strings"
)

var clipboardWriteAll = clipboard.WriteAll

type detailMode int

const (
	modeNormal detailMode = iota
	modeCommentInput
	modeCommentEdit
	modeStateSelect
	modeAssignInput
	modeYank
	modeYankUrlSelect
	modeTrackTime
	modeFilterSelect
	modeBoardsSelect
	modeDeleteAttachmentConfirm
	modeDeleteLinkConfirm
	modeActionSelect
	modeOpenUrlSelect
	modeEditEstimation
	modeLinkTypeSelect
	modeLinkIssueSearch
	modeLinkConfirm
	modeFieldList
	modeFieldValue
	modeFieldText
)

type linkedIssue struct {
	idReadable    string
	summary       string
	relation      string
	state         string
	resolved      bool
	linkID        string
	targetIssueID string
}

type detailModel struct {
	detailActivityState
	detailFieldState
	detailCommentState
	detailAssignmentState

	detailRelationshipState
	detailAttachmentState
	detailWorkEntryState

	client              *ytcli.Client
	cfg                 *config.Config
	issueKey            string
	requestVersion      uint64
	auxRequestVersion   uint64
	issue               *ytcli.Issue
	loading             bool
	loadingText         string
	err                 error
	errPopupShow        bool
	spinner             spinner.Model
	width               int
	height              int
	activeViewport      int // 0 = description, 1 = comments, 2 = links, 3 = attachments
	fullView            bool
	descViewport        viewport.Model
	commentsViewport    viewport.Model
	linksViewport       viewport.Model
	attachmentsViewport viewport.Model

	// Sub-modes fields
	mode            detailMode
	textInput       textinput.Model
	actionCursor    int
	actionScroll    int
	isModified      bool
	statusMessage   string
	statusMessageID int

	// URL Yanking / Opening
	yankUrls      []string
	yankUrlCursor int
	openUrls      []string
	openUrlCursor int

	// Estimation fields
	estimationInput textinput.Model
	estimationError string
}

func expandLinkDirections(types []ytcli.IssueLinkType) []ytcli.IssueLinkType {
	var choices []ytcli.IssueLinkType
	for _, kind := range types {
		if !kind.Directed {
			choices = append(choices, kind)
			continue
		}
		for _, direction := range []struct {
			suffix string
			label  string
		}{
			{"s", kind.SourceToTarget},
			{"t", kind.TargetToSource},
		} {
			if direction.label == "" {
				continue
			}
			choice := kind
			choice.ID += direction.suffix
			choice.SourceToTarget = direction.label
			choices = append(choices, choice)
		}
	}
	return choices
}

func newDetailModel(client *ytcli.Client, cfg *config.Config) detailModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))

	ti := textinput.New()
	ti.Prompt = " ✏️  "

	dateIn := textinput.New()
	dateIn.Prompt = "📅  "
	dateIn.Placeholder = "YYYY-MM-DD"
	dateIn.TextStyle = dateIn.TextStyle.Background(lipgloss.Color(ColorSurface))
	dateIn.PlaceholderStyle = dateIn.PlaceholderStyle.Background(lipgloss.Color(ColorSurface))
	dateIn.PromptStyle = dateIn.PromptStyle.Background(lipgloss.Color(ColorSurface))

	durIn := textinput.New()
	durIn.Prompt = "⏱️  "
	durIn.Placeholder = "e.g. 1w 1d 1h 1m"
	durIn.TextStyle = durIn.TextStyle.Background(lipgloss.Color(ColorSurface))
	durIn.PlaceholderStyle = durIn.PlaceholderStyle.Background(lipgloss.Color(ColorSurface))
	durIn.PromptStyle = durIn.PromptStyle.Background(lipgloss.Color(ColorSurface))

	linkInput := textinput.New()
	linkInput.Placeholder = "Search by issue ID or text..."
	linkInput.Prompt = " / "

	estIn := textinput.New()
	estIn.Prompt = "⏱️  "
	estIn.Placeholder = "e.g. 1w 1d 1h 1m"
	estIn.TextStyle = estIn.TextStyle.Background(lipgloss.Color(ColorSurface))
	estIn.PlaceholderStyle = estIn.PlaceholderStyle.Background(lipgloss.Color(ColorSurface))
	estIn.PromptStyle = estIn.PromptStyle.Background(lipgloss.Color(ColorSurface))

	commIn := textarea.New()
	commIn.Placeholder = "Add a comment..."
	commIn.ShowLineNumbers = false
	commIn.SetHeight(4)
	commIn.FocusedStyle.Base = commIn.FocusedStyle.Base.Background(lipgloss.Color(ColorSurface))
	commIn.BlurredStyle.Base = commIn.BlurredStyle.Base.Background(lipgloss.Color(ColorSurface))
	commIn.FocusedStyle.Text = commIn.FocusedStyle.Text.Background(lipgloss.Color(ColorSurface))
	commIn.BlurredStyle.Text = commIn.BlurredStyle.Text.Background(lipgloss.Color(ColorSurface))

	commentInput := textarea.New()
	commentInput.Placeholder = "Add a comment..."
	commentInput.ShowLineNumbers = false
	commentInput.SetHeight(5)
	commentInput.FocusedStyle.Base = commentInput.FocusedStyle.Base.Background(lipgloss.Color(ColorSurface))
	commentInput.BlurredStyle.Base = commentInput.BlurredStyle.Base.Background(lipgloss.Color(ColorSurface))
	commentInput.FocusedStyle.Text = commentInput.FocusedStyle.Text.Background(lipgloss.Color(ColorSurface))
	commentInput.BlurredStyle.Text = commentInput.BlurredStyle.Text.Background(lipgloss.Color(ColorSurface))

	var states []string
	if cfg != nil {
		states = cfg.GetCustomStates("")
	}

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

	return detailModel{
		client:              client,
		cfg:                 cfg,
		spinner:             s,
		loading:             true,
		mode:                modeNormal,
		textInput:           ti,
		detailCommentState:  detailCommentState{commentInput: commentInput},
		detailFieldState:    detailFieldState{stateOptions: states},
		descViewport:        viewport.New(0, 0),
		commentsViewport:    viewport.New(0, 0),
		linksViewport:       viewport.New(0, 0),
		attachmentsViewport: viewport.New(0, 0),
		detailWorkEntryState: detailWorkEntryState{
			trackTimeDateInput:     dateIn,
			trackTimeDurationInput: durIn,
			trackTimeCommentInput:  commIn,
		},
		estimationInput:         estIn,
		detailRelationshipState: detailRelationshipState{linkSearch: linkInput},
		detailAttachmentState:   detailAttachmentState{filepicker: fp, zoxide: newZoxideOverlay()},
		errPopupShow:            false,
	}
}

type detailDataMsg struct {
	requestKey      string
	requestVersion  uint64
	requestServer   string
	issue           *ytcli.Issue
	stateOptions    []string
	projectFields   []ytcli.ChoiceField
	activities      []ytcli.ActivityItem
	activityPage    ytcli.ActivityPage
	trackTimeTypes  []ytcli.WorkItemType
	trackTypesError string
	boardsOptions   []string
	boardsFieldName string
	boardsHasField  bool
	boardsUsesAgile bool
	boardsAgileID   string
	boardsValues    []string
	err             error
}

type detailActionFinishedMsg struct {
	requestKey       string
	requestVersion   uint64
	requestServer    string
	err              error
	comment          bool
	commentAttempted bool
	workEntry        bool
	uploaded         []string
}

// Detail-scoped background operations must not update a different issue,
// an earlier visit to the same issue, or a subsequently opened dialog.
type detailAuxRequest struct {
	issueKey string
	version  uint64
	server   string
	sequence uint64
}

type detailPendingUploadResultMsg struct {
	request  detailAuxRequest
	uploaded []string
	err      error
}

type issueLinkTypesLoadedMsg struct {
	request detailAuxRequest
	types   []ytcli.IssueLinkType
	err     error
}

type usersForAssignLoadedMsg struct {
	request detailAuxRequest
	users   []ytcli.User
}

type usersForMentionLoadedMsg struct {
	request detailAuxRequest
	users   []ytcli.User
}

type boardsLoadedMsg struct {
	request   detailAuxRequest
	options   []string
	fieldName string
	usesAgile bool
	agileID   string
	values    []string
	err       error
}

func (m *detailModel) nextAuxRequest() detailAuxRequest {
	m.auxRequestVersion++
	server := ""
	if m.client != nil {
		server = m.client.GetConfiguredBaseURL()
	}
	return detailAuxRequest{
		issueKey: m.issueKey, version: m.requestVersion,
		server: server, sequence: m.auxRequestVersion,
	}
}

func (m detailModel) matchesAuxRequest(req detailAuxRequest) bool {
	return req.sequence == m.auxRequestVersion &&
		m.matchesRequest(req.issueKey, req.version, req.server)
}

type clearStatusMsg struct {
	id int
}

type openFileFinishedMsg struct {
	request  detailRequest
	fileName string
	filePath string
	err      error
}

type detailBaseMsg struct {
	requestKey     string
	requestVersion uint64
	requestServer  string
	issue          *ytcli.Issue
	err            error
}

type detailExtrasMsg struct {
	data             detailDataMsg
	activityErr      error
	projectFieldsErr error
}
type additionalActivityMsg struct {
	issueKey string
	epoch    uint64
	cursor   string
	page     ytcli.ActivityPage
	err      error
}

func (m *detailModel) beginDetailLoad() tea.Cmd {
	m.boardsPending = false
	m.requestVersion++
	return m.loadDetailCmd()
}

func (m detailModel) matchesRequest(key string, version uint64, server string) bool {
	if key != "" && key != m.issueKey || version != m.requestVersion {
		return false
	}
	if server != "" && (m.client == nil ||
		normalizeURL(server) != normalizeURL(m.client.GetConfiguredBaseURL())) {
		return false
	}
	return true
}

func (m detailModel) loadDetailCmd() tea.Cmd {
	requestKey := m.issueKey
	version := m.requestVersion
	client := m.client.Snapshot()
	server := ""
	if client != nil {
		server = client.GetConfiguredBaseURL()
	}
	return func() tea.Msg {
		if client == nil {
			return detailBaseMsg{requestKey: requestKey, requestVersion: version, err: fmt.Errorf("YouTrack client is not configured")}
		}
		issue, err := client.GetIssue(requestKey)
		return detailBaseMsg{requestKey: requestKey, requestVersion: version, requestServer: server, issue: issue, err: err}
	}
}

func (m detailModel) loadDetailExtrasCmd(issue *ytcli.Issue) tea.Cmd {
	requestKey := m.issueKey
	version := m.requestVersion
	client := m.client.Snapshot()
	server := ""
	if client != nil {
		server = client.GetConfiguredBaseURL()
	}
	return func() tea.Msg {
		if client == nil {
			return detailExtrasMsg{data: detailDataMsg{
				requestKey: requestKey, requestVersion: version,
				err: fmt.Errorf("YouTrack client is not configured"),
			}}
		}
		// Fetch activities using the configured filters
		var categories []string
		if m.cfg != nil {
			categories = mapFiltersToCategories(m.cfg.ActivityFilters)
		} else {
			categories = []string{"CommentsCategory"}
		}
		type activityResult struct {
			page ytcli.ActivityPage
			err  error
		}
		reverse := m.cfg == nil || !strings.EqualFold(m.cfg.ActivitySortOrder, "asc")
		activityResults := make(chan activityResult, 1)
		go func() {
			page, err := client.ListActivityPage(issue.IDReadable, categories, "", reverse)
			activityResults <- activityResult{page: page, err: err}
		}()

		// Only work types that this project's time tracking settings permit.
		var wTypes []ytcli.WorkItemType
		var workTypeError error
		if issue.Project != nil {
			projectID := issue.Project.ID
			if projectID == "" {
				projectID = issue.Project.ShortName
			}
			wTypes, workTypeError = client.ListProjectWorkItemTypes(projectID)
		} else {
			workTypeError = fmt.Errorf("issue has no project metadata for work types")
		}

		// State choices follow the project's actual state-type field.
		var stateOptions []string
		var projectFields []ytcli.ChoiceField
		var projectFieldsErr error
		if issue.Project != nil {
			projectFields, projectFieldsErr = client.GetProjectChoiceFields(issue.Project.ShortName)
			if projectFieldsErr == nil {
				for _, field := range projectFields {
					if field.IssueType == "StateIssueCustomField" {
						stateOptions = field.Options
						break
					}
				}
			}
		}

		var boardsOpts []string
		var boardsUsesAgile bool
		var boardsAgileID string
		var boardsValues []string
		boardsFieldName := issue.BoardsFieldName()
		boardsHasField := boardsFieldName != ""
		projectID := ""
		projectShortName := ""
		if issue.Project != nil {
			projectID = issue.Project.ID
			projectShortName = issue.Project.ShortName
		}
		if issue.Project != nil {
			if info, err := client.GetBoardsFieldInfoForIssue(issue.IDReadable, projectID, projectShortName); err == nil && info != nil {
				if len(info.Options) > 0 {
					boardsOpts = info.Options
					boardsHasField = true
				}
				if info.FieldName != "" {
					boardsFieldName = info.FieldName
					boardsHasField = true
				}
				boardsUsesAgile = info.UsesAgileSprints
				boardsAgileID = info.AgileID
			}
		}
		if boardsUsesAgile {
			if sprints, err := client.GetIssueSprints(issue.IDReadable); err == nil {
				for _, sprint := range sprints {
					if sprint.Archived || sprint.Name == "" || !sprint.MatchesAgile(boardsAgileID) {
						continue
					}
					boardsValues = append(boardsValues, sprint.Name)
				}
			}
			boardsHasField = true
			if boardsFieldName == "" {
				boardsFieldName = ytcli.BoardsFieldLabel()
			}
		} else if boardsFieldName == "" && m.cfg != nil {
			if cfgName := m.cfg.GetBoardsFieldName(projectShortName); cfgName != "" {
				boardsFieldName = cfgName
				boardsHasField = true
			} else if cfgName := m.cfg.GetBoardsFieldName(projectID); cfgName != "" {
				boardsFieldName = cfgName
				boardsHasField = true
			}
		}
		if boardsFieldName == "" {
			if resolved, err := client.ResolveBoardsFieldNameFromProject(projectID); err == nil && resolved != "" {
				boardsFieldName = resolved
				boardsHasField = true
			} else if resolved, err := client.ResolveBoardsFieldNameFromProject(projectShortName); err == nil && resolved != "" {
				boardsFieldName = resolved
				boardsHasField = true
			}
		}
		if boardsHasField && len(boardsOpts) == 0 && boardsFieldName != "" && issue.Project != nil {
			projectRef := projectID
			if projectRef == "" {
				projectRef = projectShortName
			}
			if opts, err := client.GetProjectCustomFieldOptions(projectRef, boardsFieldName); err == nil && len(opts) > 0 {
				boardsOpts = opts
			}
		}
		if len(boardsOpts) == 0 && m.cfg != nil && m.cfg.BoardsOptions != nil && issue.Project != nil {
			if opts, ok := m.cfg.BoardsOptions[issue.Project.ShortName]; ok && len(opts) > 0 {
				boardsOpts = opts
				boardsHasField = true
			} else if opts, ok := m.cfg.BoardsOptions[issue.Project.ID]; ok && len(opts) > 0 {
				boardsOpts = opts
				boardsHasField = true
			}
		}
		if len(boardsOpts) > 0 {
			boardsHasField = true
		}
		if boardsFieldName == "" && len(boardsOpts) > 0 {
			if name, err := client.ResolveBoardsFieldNameForSprints(projectID, projectShortName, boardsOpts); err == nil && name != "" {
				boardsFieldName = name
			}
		}

		result := <-activityResults
		activities, err2 := result.page.Activities, result.err
		return detailExtrasMsg{data: detailDataMsg{
			requestKey:     requestKey,
			requestVersion: version,
			requestServer:  server,
			issue:          issue,
			stateOptions:   stateOptions,
			projectFields:  projectFields,
			activities:     activities,
			activityPage:   result.page,
			trackTimeTypes: wTypes,
			trackTypesError: func() string {
				if workTypeError != nil {
					return workTypeError.Error()
				}
				return ""
			}(),
			boardsOptions:   boardsOpts,
			boardsFieldName: boardsFieldName,
			boardsHasField:  boardsHasField,
			boardsUsesAgile: boardsUsesAgile,
			boardsAgileID:   boardsAgileID,
			boardsValues:    boardsValues,
			err:             nil,
		}, activityErr: err2, projectFieldsErr: projectFieldsErr}
	}
}

func (m detailModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadDetailCmd())
}
