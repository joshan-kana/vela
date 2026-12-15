package ui

import (
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/joshan-kana/vela/apps/tui/filepicker"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"time"
)

// Each domain owns its transient UI state. Embedded fields preserve the
// screen's existing interface while requests and controls are factored out.

type detailRelationshipState struct {
	// Links selection
	linkedIssues     []linkedIssue
	linkTypes        []ytcli.IssueLinkType
	selectedLinkType ytcli.IssueLinkType
	linkTypeFilter   textinput.Model
	linkTypeCursor   int
	linkTargets      []ytcli.Issue
	linkTargetCursor int
	linkSearch       textinput.Model
	linkSearchError  string
	linkSearching    bool
	linkResultQuery  string
	linksCursor      int
	linksLineNumbers []int
	linksHeights     []int
}

type detailAttachmentState struct {
	// Attachments selection
	attachmentsCursor      int
	attachmentsLineNumbers []int
	attachmentsHeights     []int

	pendingUploads            []SelectedFile
	pendingUploadsRevision    string
	pendingUploadError        string
	attachmentUnknown         bool
	attachmentIntentID        string
	attachmentRecoveryConfirm bool

	filepicker       filepicker.Model
	filepickerActive bool
	zoxide           zoxideOverlay
}

type detailWorkEntryState struct {
	// Track Time fields
	trackTimeDate          time.Time
	trackTimeDateInput     textinput.Model
	trackTimeDurationInput textinput.Model
	trackTimeTypeIndex     int
	trackTimeCommentInput  textarea.Model
	trackTimeActiveField   int
	trackTimeTypes         []ytcli.WorkItemType
	trackTypesLoaded       bool
	trackTypesError        string
	trackTypePickerOpen    bool
	trackTypePickerInput   textinput.Model
	trackTypePickerCursor  int
	trackTimeError         string
	workIntentUnknown      bool
	workIntentID           string
	workIntentError        string
	workRecoveryConfirm    bool
}

// Activity owns paging, filtering, and the selected comments.
type detailActivityState struct {
	activities            []ytcli.ActivityItem
	activityCursor        string
	activityHasMore       bool
	activityLoading       bool
	activityError         string
	activityReverse       bool
	activityEpoch         uint64
	filterCursor          int
	tempFilters           map[string]bool
	tempActivitySortOrder string
	// Comments selection
	commentsCursor      int
	commentsLineNumbers []int
	commentsHeights     []int
}

// Project custom-field editing owns its schema choices and board controls.
type detailFieldState struct {
	stateOptions      []string
	projectFields     []ytcli.ChoiceField
	projectFieldsErr  error
	fieldFilter       textinput.Model
	fieldCursor       int
	editField         ytcli.ChoiceField
	fieldValueFilter  textinput.Model
	fieldValueInitial string
	fieldValueCursor  int
	fieldChosen       map[string]bool
	fieldError        string
	stateCursor       int
	boardsOptions     []string
	boardsFieldName   string
	boardsHasField    bool
	boardsUsesAgile   bool
	boardsAgileID     string
	boardsValues      []string
	boardsPending     bool
	boardsCursor      int
	tempBoards        map[string]bool
}

// Comment editing keeps mention suggestions and durable draft state together.
type detailCommentState struct {
	commentInput textarea.Model
	// @ mention autocomplete for comment input/edit
	mentionUsers    []ytcli.User
	mentionFiltered []ytcli.User
	mentionCursor   int
	mentionActive   bool
	mentionStart    int

	pastedCommentImages     []SelectedFile
	commentInitialText      string
	commentDraftServer      string
	commentDraftTarget      string
	commentDraftRevision    uint64
	commentPersistRevision  string
	commentDraftRestored    bool
	commentDraftPersisted   bool
	commentDraftUnavailable bool
	commentDraftWarning     string
	commentUncertain        bool
	commentRetryConfirm     bool
}

type detailAssignmentState struct {
	// Assignee autocomplete for modeAssignInput
	assignUsers    []ytcli.User
	assignFiltered []ytcli.User
	assignCursor   int
}
