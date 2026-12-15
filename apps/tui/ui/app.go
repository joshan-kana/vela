package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/github"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/fsnotify/fsnotify"
)

// Compare effective preferences without the keybindings applied by the
// watcher. Private file baselines are not runtime settings.
func unappliedSettingsChanged(active, validated *config.Config) bool {
	oldSettings, newSettings := *active, *validated
	oldSettings.Keybindings, newSettings.Keybindings = nil, nil
	previous, previousErr := json.Marshal(oldSettings)
	current, currentErr := json.Marshal(newSettings)
	return previousErr != nil || currentErr != nil || !bytes.Equal(previous, current)
}

type State string

const (
	stateWelcome       State = "welcome"
	stateDashboard     State = "dashboard"
	stateProjects      State = "projects"
	stateBoards        State = "boards"
	stateIssues        State = "issues"
	stateDetail        State = "detail"
	stateForm          State = "form"
	stateArticles      State = "articles"
	stateArticleDetail State = "article-detail"
	stateGitHub        State = "github"
)

// navEntry tracks screens for back-navigation.
type navEntry struct {
	state State
	data  string
}

// Custom Messages
type switchStateMsg struct {
	state State
	data  string
}

type pushStateMsg struct {
	state State
	data  string
}

type popStateMsg struct {
	projectCodeToInvalidate string
}

type detailSnapshot struct {
	data      detailDataMsg
	retrieved time.Time
}

type bindingsReloadMsg struct {
	keys     map[string][]string
	err      error
	revision [32]byte
}

type globalSearchResultMsg struct {
	issues     []ytcli.Issue
	err        error
	query      string
	generation uint64
}
type globalSearchQueryMsg struct {
	query      string
	generation uint64
}

// AppModel is the root Bubble Tea model.
type AppModel struct {
	client             *ytcli.Client
	bindingsRevision   [32]byte
	activeServer       string
	accountEpoch       uint64
	restoredIssue      bool
	cfg                *config.Config
	state              State
	stateData          string
	history            []navEntry
	width              int
	height             int
	status             string
	isStatusErr        bool
	configurationError string
	quickRecovery      *quickRecoveryState

	newKeybindingWatcher func() (*fsnotify.Watcher, error)

	paletteShow       bool
	paletteKind       paletteKind
	paletteInput      textinput.Model
	paletteCursor     int
	paletteRemote     []ytcli.Issue
	paletteErr        error
	paletteQuery      string
	paletteGeneration uint64

	// Global Search Popup fields
	searchShow        bool
	searchInInputMode bool
	searchInput       textinput.Model
	searchResults     []ytcli.Issue
	searchLoading     bool
	searchErr         error
	searchCursor      int
	searchGeneration  uint64

	savedShow     bool
	savedLoading  bool
	savedLoaded   bool
	savedSearches []ytcli.SavedSearch
	savedCursor   int
	savedFilter   textinput.Model
	savedErr      error

	detailCache   map[string]detailSnapshot
	resumeSession *sessionLocation

	// Help is an independent, searchable overlay that preserves its parent focus.
	helpShow      bool
	helpScroll    int
	helpSearching bool
	helpFilter    textinput.Model

	// Sub-models
	welcome   welcomeModel
	dashboard dashboardModel
	projects  projectsModel
	boards    boardsModel
	issues    issuesModel
	detail    detailModel
	form      formModel
	articles  articlesModel
	github    githubModel
}

func NewAppModel(initialURL string) AppModel {
	client := ytcli.NewClient()
	cfg, err := config.LoadConfig()

	if cfg != nil {
		if bindingErr := validateActionBindings(cfg.Keybindings); bindingErr != nil {
			err = bindingErr
			cfg.Keybindings = nil
		}
		if actionErr := config.ValidateActionBindings(cfg.Actions, cfg.Keybindings); actionErr != nil {
			err = actionErr
			// An invalid write shortcut must not remain executable merely because
			// the application also displays the configuration error.
			cfg.Actions = nil
		}
		SetTheme(cfg.Theme)
	} else {
		SetTheme("terminal")
	}

	var startState State = stateWelcome
	var startData string
	var prefilledURL string
	var history []navEntry

	if initialURL != "" {
		if ref, err := github.ParseRef(initialURL); err == nil {
			startState = stateGitHub
			startData = ref.String()
			history = []navEntry{{state: stateDashboard}}
		}
		if issueIDRegex.MatchString(initialURL) && client.GetConfiguredBaseURL() != "" {
			startState = stateDetail
			startData = initialURL
			history = []navEntry{{state: stateDashboard}}
		}
		targetBaseURL, targetIssueID := parseYouTrackURL(initialURL)
		if targetBaseURL != "" && targetIssueID != "" {
			var matchedServer *config.ServerConfig
			if cfg != nil {
				normalizedTarget := normalizeURL(targetBaseURL)
				for i := range cfg.Servers {
					if normalizeURL(cfg.Servers[i].URL) == normalizedTarget {
						matchedServer = &cfg.Servers[i]
						break
					}
				}
				if matchedServer == nil && normalizeURL(cfg.URL) == normalizedTarget {
					matchedServer = &config.ServerConfig{
						URL:   cfg.URL,
						Token: cfg.Token,
					}
				}
			}

			if matchedServer != nil {
				client.SetCredentials(matchedServer.URL, matchedServer.Token)
				startState = stateDetail
				startData = targetIssueID
				history = []navEntry{{state: stateDashboard}}
			} else {
				prefilledURL = targetBaseURL
			}
		}
	}

	var resume *sessionLocation
	if initialURL == "" {
		resume = readSession(client.AccountStorageKey())
	}
	detail := newDetailModel(client, cfg)
	if startState == stateDetail {
		detail.issueKey = startData
		detail.loading = true
		detail.err = nil
		detail.mode = modeNormal
		detail.isModified = false
		detail.activeViewport = 0
		detail.linksCursor = 0
		detail.attachmentsCursor = 0
		detail.loadingText = ""
		detail.errPopupShow = false
	}

	githubScreen := newGithubModel()
	if startState == stateGitHub {
		githubScreen.prepare(startData)
	}
	status := ""
	configurationError := ""
	if err != nil {
		configurationError = err.Error()
		status = "Configuration error: " + configurationError
	}
	return AppModel{
		configurationError: configurationError,
		status:             status,
		isStatusErr:        err != nil,
		github:             githubScreen,
		client:             client,
		activeServer:       client.GetConfiguredBaseURL(),
		cfg:                cfg,
		state:              startState,
		stateData:          startData,
		history:            history,
		welcome:            newWelcomeModel(client, cfg, err, prefilledURL),
		dashboard:          newDashboardModel(client, cfg),
		projects:           newProjectsModel(client),
		boards:             newBoardsModel(client),
		issues:             newIssuesModel(client, cfg),
		detail:             detail,
		form:               newFormModel(client, cfg),
		articles:           newArticlesModel(client),
		detailCache:        make(map[string]detailSnapshot),
		resumeSession:      resume,
	}
}

func (m AppModel) bindingWatch() tea.Cmd {
	newWatcher := m.newKeybindingWatcher
	if newWatcher == nil {
		newWatcher = fsnotify.NewWatcher
	}
	return watchKeybindings(m.bindingsRevision, newWatcher)
}

func (m AppModel) Init() tea.Cmd {
	var initial tea.Cmd
	switch m.state {
	case stateGitHub:
		initial = tea.Batch(m.github.load("pull"), m.github.load("user"))
	case stateDetail:
		initial = authenticateDirectIssue(m.client, m.stateData)
	default:
		initial = m.welcome.Init()
	}
	// Keybindings are process-level settings, not tied to one login epoch.
	return tea.Batch(m.accountCommand(initial), m.bindingWatch())
}

func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, globalBindings := msg.(bindingsReloadMsg)
	if result, ok := msg.(accountResult); ok {
		if result.epoch != m.accountEpoch {
			return m, nil
		}
		msg = result.message
	}
	updated, cmd := m.update(msg)
	current := updated.(AppModel)
	if globalBindings {
		return current, cmd
	}
	return current, current.accountCommand(cmd)
}

func (m AppModel) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd
	childMsg := msg

	// 1. Handle global/window messages. Draft ticks remain valid after
	// navigation away, but never after their form is saved or discarded.
	switch msg := msg.(type) {
	case directIssueAuthMsg:
		if m.state != stateDetail || m.stateData != msg.issueKey {
			return m, nil
		}
		if msg.err != nil {
			m.detail.loading = false
			m.detail.err = msg.err
			return m, nil
		}
		return m, m.detail.loadDetailCmd()
	case bindingsReloadMsg:
		m.bindingsRevision = msg.revision
		if msg.err != nil {
			m.configurationError = msg.err.Error()
			m.status = "Could not reload keybindings: " + msg.err.Error()
			m.isStatusErr = true
		} else if m.cfg != nil {
			if err := config.ValidateActionBindings(m.cfg.Actions, msg.keys); err != nil {
				m.configurationError = err.Error()
				m.status = "Invalid keybindings: " + err.Error()
				m.isStatusErr = true
			} else {
				changed := !reflect.DeepEqual(m.cfg.Keybindings, msg.keys)
				if err := m.cfg.AdoptReloadedKeybindings(msg.keys); err != nil {
					m.configurationError = err.Error()
					m.status = "Could not apply keybindings: " + err.Error()
					m.isStatusErr = true
				} else {
					wasInvalid := m.configurationError != ""
					if wasInvalid {
						if current, err := config.LoadConfig(); err != nil {
							m.configurationError = err.Error()
							m.status = "Configuration error: " + m.configurationError
							m.isStatusErr = true
						} else {
							m.configurationError = ""
							m.isStatusErr = false
							if unappliedSettingsChanged(m.cfg, current) {
								m.status = "Configuration valid; restart to apply other settings"
							} else if changed {
								m.status = "Keybindings updated"
							} else {
								m.status = "Configuration valid"
							}
						}
					} else if changed {
						m.status = "Keybindings updated"
						m.isStatusErr = false
					}
				}
			}
		}
		if m.configurationError == "" {
			if m.welcome.configErr != nil && m.welcome.err != nil && m.welcome.err.Error() == m.welcome.configErr.Error() {
				m.welcome.err = nil
			}
			m.welcome.configErr = nil
		} else {
			m.welcome.configErr = fmt.Errorf("%s", m.configurationError)
		}
		if msg.err != nil && msg.revision == ([32]byte{}) {
			return m, nil
		}
		return m, m.bindingWatch()
	case commentDraftTick:
		if m.state == stateDetail &&
			msg.Target == m.detail.commentDraftTarget &&
			msg.Revision == m.detail.commentDraftRevision &&
			(m.detail.mode == modeCommentInput || m.detail.mode == modeCommentEdit) {
			m.detail.showCommentDraftError(m.detail.persistCommentDraft())
		}
		return m, nil
	case issueDraftTick:
		if msg.Target == m.form.draftTarget &&
			msg.Revision == m.form.draftRevision &&
			!m.form.draftDiscarded && m.form.draftPending == nil &&
			m.form.hasUnsavedChanges() {
			if err := m.form.persistDraft(); err != nil {
				m.form.draftWarning = fmt.Sprintf("Could not save unfinished draft: %v", err)
			} else {
				m.form.draftWarning = ""
			}
		}
		return m, nil
	case quickRecoveryFinishedMsg:
		m.quickRecovery = nil
		if msg.err != nil {
			m.status = "Quick action recovery: " + msg.err.Error()
			m.isStatusErr = true
			return m, nil
		}
		if m.dashboard.actionIssue == msg.issue {
			m.dashboard.actionErr = nil
			m.dashboard.actionIssue = ""
		}
		m.isStatusErr = false
		if msg.decision == "discard" {
			m.status = "Remaining action steps discarded locally; earlier YouTrack changes remain"
			return m, nil
		}
		m.status = "Quick action recovery completed"
		clear(m.detailCache)
		switch m.state {
		case stateIssues:
			m.issues.err = nil
			next, cmd := m.issues.performIssueAction("issues.refresh")
			m.issues = next
			return m, cmd
		case stateDashboard:
			m.dashboard.err = nil
			m.dashboard.loadingIssues = true
			m.dashboard.loadingProj = true
			m.dashboard.loadingSaved = true
			m.dashboard.generation++
			return m, m.dashboard.loadDataCmd()
		case stateDetail:
			m.detail.err = nil
			m.detail.loading = true
			return m, m.detail.beginDetailLoad()
		}
		return m, nil
	case tea.KeyMsg:
		if m.quickRecovery != nil && !m.helpShow {
			if m.actionKeyMatches("global.help", msg.String()) {
				m.openHelp()
				return m, nil
			}
			return m, m.handleQuickRecoveryKey(msg)
		}
		if m.state == stateGitHub {
			return m, m.updateGitHubKey(msg)
		}
		rawKey := msg.String()
		msg = m.navigationKey(msg)
		childMsg = msg
		if m.state == stateWelcome && m.actionKeyMatches("global.github", msg.String()) {
			return m, m.switchState(stateGitHub, "", false)
		}
		m.status = ""
		m.isStatusErr = false

		if msg.String() == "ctrl+c" {
			if m.state == stateDetail && m.detail.commentDraftTarget != "" {
				if err := m.detail.persistCommentDraft(); err != nil {
					m.detail.showCommentDraftError(err)
					return m, nil
				}
			}
			if m.state == stateForm && !m.form.draftDiscarded && m.form.hasUnsavedChanges() {
				if err := m.form.persistDraft(); err != nil {
					m.form.draftWarning = fmt.Sprintf("Cannot save draft before quitting: %v", err)
					m.form.err = err
					m.form.errPopupShow = true
					return m, nil
				}
			}
			return m, tea.Quit
		}

		if !m.helpShow && (m.paletteShow || m.savedShow || m.searchShow) &&
			m.modifiedHelpHint() != "" && m.actionKeyMatches("global.help", msg.String()) {
			m.openHelp()
			return m, nil
		}
		if m.paletteShow && !m.helpShow {
			return m, m.updatePalette(msg)
		}

		if m.helpShow {
			raw := msg.String()
			// Modified Help is always a safe way out of a focused filter.
			if m.actionKeyMatches("global.help", raw) &&
				(!m.helpSearching || strings.HasPrefix(raw, "ctrl+") || strings.HasPrefix(raw, "alt+")) {
				m.helpShow = false
				m.helpSearching = false
				return m, nil
			}
			if m.helpSearching {
				switch raw {
				case "esc":
					m.helpSearching = false
					m.helpFilter.Blur()
					return m, nil
				case "up", "ctrl+p":
					m.helpScroll = max(0, m.helpScroll-1)
					return m, nil
				case "down", "ctrl+n":
					m.helpScroll = min(max(0, m.helpScrollMax()), m.helpScroll+1)
					return m, nil
				}
				before := m.helpFilter.Value()
				var inputCmd tea.Cmd
				m.helpFilter, inputCmd = m.helpFilter.Update(msg)
				if before != m.helpFilter.Value() {
					m.helpScroll = 0
				}
				return m, inputCmd
			}
			if raw == "/" {
				m.helpSearching = true
				m.helpFilter.Focus()
				return m, nil
			}
			msg = m.helpNavigationKey(msg)
			if msg.String() == "esc" || msg.String() == "enter" {
				m.helpShow = false
				return m, nil
			}
			switch msg.String() {
			case "up", "k":
				m.helpScroll = max(0, m.helpScroll-1)
			case "down", "j":
				m.helpScroll = min(max(0, m.helpScrollMax()), m.helpScroll+1)
			case "pgup":
				m.helpScroll = max(0, m.helpScroll-max(1, m.height/2))
			case "pgdown":
				m.helpScroll = min(max(0, m.helpScrollMax()), m.helpScroll+max(1, m.height/2))
			}
			return m, nil
		}

		if m.savedShow {
			return m, m.updateSavedSearches(msg)
		}

		if m.searchShow {
			switch {
			case matchesConfiguredAction(m.cfg, "picker.cancel", msg.String()):
				m.searchShow = false
				m.searchInput.Blur()
				return m, nil
			case matchesConfiguredAction(m.cfg, "picker.previous", msg.String()):
				m.searchCursor = max(0, m.searchCursor-1)
				return m, nil
			case matchesConfiguredAction(m.cfg, "picker.next", msg.String()) || matchesConfiguredAction(m.cfg, "picker.tab", msg.String()):
				m.searchCursor = min(max(0, len(m.searchResults)-1), m.searchCursor+1)
				return m, nil
			case matchesConfiguredAction(m.cfg, "picker.open", msg.String()):
				if !m.searchLoading && m.searchCursor >= 0 && m.searchCursor < len(m.searchResults) {
					selected := m.searchResults[m.searchCursor]
					m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
					cmd := m.switchState(stateDetail, selected.IDReadable, false)
					m.searchShow = false
					return m, cmd
				}
				return m, nil
			}
			before := m.searchInput.Value()
			next, inputCmd := m.searchInput.Update(msg)
			m.searchInput = next
			if before != next.Value() {
				return m, tea.Batch(inputCmd, m.scheduleGlobalSearch(next.Value()))
			}
			return m, inputCmd
		}

		// An explicitly modified Help binding remains available in editors,
		// without stealing ordinary characters from a focused search field.
		if (strings.HasPrefix(msg.String(), "ctrl+") || strings.HasPrefix(msg.String(), "alt+")) &&
			m.actionKeyMatches("global.help", msg.String()) {
			m.openHelp()
			return m, nil
		}

		// Child editors and overlays exclusively own their keyboard events.
		// Escape, q, and navigation keys must never leak into their parent.
		if m.childOwnsKeyboard() {
			break
		}

		// Screen shortcuts execute their semantic action directly. Translating
		// them into former keypresses could bypass availability and modal focus.
		if !m.isAnyInputFocused() && !m.paletteShow && !m.savedShow && !m.searchShow && !m.helpShow {
			if action := m.actionForKey([]string{string(m.state)}, rawKey); action != "" && m.actionAvailable(action) {
				return m, m.performAction(action)
			}
		}

		if m.state != stateWelcome && !m.isAnyInputFocused() && !m.childOwnsKeyboard() {
			if m.actionKeyMatches("global.github", msg.String()) {
				m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
				return m, m.switchState(stateGitHub, "", false)
			}
			if m.actionKeyMatches("global.jump", rawKey) {
				return m, m.openPalette(paletteJump)
			}
			if m.actionKeyMatches("global.commands", rawKey) {
				return m, m.openPalette(paletteCommands)
			}
		}
		if m.actionKeyMatches("global.saved", rawKey) && m.state != stateWelcome && !m.isAnyInputFocused() {
			return m, m.openSavedSearches()
		}

		if m.actionKeyMatches("global.search", rawKey) {
			if m.state != stateWelcome && !m.isAnyInputFocused() {
				return m, m.openGlobalSearch()
			}
		}

		if m.actionKeyMatches("global.help", rawKey) {
			if m.state != stateWelcome && !m.isAnyInputFocused() {
				m.openHelp()
				return m, nil
			}
		}

		if m.actionKeyMatches("dashboard.favourite", rawKey) && m.state == stateDashboard {
			if cfg, err := config.LoadConfig(); err == nil {
				*m.cfg = *cfg
			}
			favView := m.cfg.GetFavoriteView(m.client.AccountStorageKey())
			if favView == "" {
				m.status = "No favourite view set yet."
				m.isStatusErr = true
				return m, nil
			}
			m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
			cmd := m.switchState(stateIssues, favView, false)
			return m, cmd
		}
		if m.actionKeyMatches("global.quit", rawKey) {
			canQuit := false
			switch m.state {
			case stateDashboard:
				canQuit = true
			case stateProjects:
				canQuit = true
			case stateBoards, stateArticles, stateArticleDetail:
				canQuit = true
			case stateIssues:
				canQuit = !m.issues.searchMode
			case stateDetail:
				canQuit = m.detail.mode == modeNormal
			}
			if canQuit {
				return m, tea.Quit
			}
		}
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		m.resizeChildModels()

		// A full redraw prevents stale wide-terminal cells from overlapping
		// a smaller layout when the renderer changes dimensions.
		return m, tea.ClearScreen

	case githubLoadedMsg, githubMutationMsg, githubDraftTick, githubLoginResultMsg:
		if m.state == stateGitHub {
			m.github, cmd = m.github.update(msg)
			return m, cmd
		}
		return m, nil
	case paletteQueryMsg:
		if m.paletteShow && m.paletteKind == paletteJump && msg.query == m.paletteInput.Value() && msg.generation == m.paletteGeneration {
			return m, m.paletteSearchCmd(msg.query)
		}
		return m, nil
	case paletteSearchMsg:
		if m.paletteShow && m.paletteKind == paletteJump && msg.query == m.paletteInput.Value() && msg.generation == m.paletteGeneration {
			m.paletteRemote = msg.issues
			m.paletteErr = msg.err
			m.paletteCursor = 0
		}
		return m, nil

	case savedSearchesMsg:
		m.savedLoading = false
		m.savedErr = msg.err
		if msg.err == nil {
			m.savedSearches = alphabeticalSavedSearches(msg.searches)
			m.savedLoaded = true
			if m.savedCursor >= len(m.filteredSavedSearches()) {
				m.savedCursor = 0
			}
		}
		return m, nil

	case formSubmittedMsg:
		if m.state != stateForm || msg.generation != m.form.generation {
			return m, nil
		}
		if msg.err == nil {
			delete(m.detailCache, msg.issueID)
		}

	case articleDetailMsg:
		if m.state != stateArticleDetail || m.stateData != msg.id {
			return m, nil
		}
		if msg.err != nil {
			m.status = "Article is unavailable; opened the knowledge base instead"
			m.isStatusErr = true
			return m, m.switchState(stateArticles, "", true)
		}
	case detailBaseMsg:
		if m.state != stateDetail || !m.detail.matchesRequest(msg.requestKey, msg.requestVersion, msg.requestServer) {
			return m, nil
		}
		if m.restoredIssue {
			m.restoredIssue = false
			if msg.err != nil {
				m.history = nil
				cmd := m.switchState(stateDashboard, "", false)
				m.status = "Previous issue is no longer available"
				m.isStatusErr = true
				return m, cmd
			}
		}
	case detailExtrasMsg:
		if m.state != stateDetail || !m.detail.matchesRequest(msg.data.requestKey, msg.data.requestVersion, msg.data.requestServer) {
			return m, nil
		}
		if msg.data.issue != nil {
			m.detailCache[msg.data.requestKey] = detailSnapshot{data: msg.data, retrieved: time.Now()}
		}
	case detailDataMsg:
		if m.state != stateDetail || !m.detail.matchesRequest(msg.requestKey, msg.requestVersion, msg.requestServer) {
			return m, nil
		}
		if msg.err == nil && msg.issue != nil && m.state == stateDetail && msg.issue.IDReadable == m.stateData {
			m.detailCache[m.stateData] = detailSnapshot{data: msg, retrieved: time.Now()}
		}
	case detailActionFinishedMsg:
		if msg.err == nil && (msg.requestServer == "" || normalizeURL(msg.requestServer) == normalizeURL(m.activeServer)) {
			if msg.requestKey != "" {
				delete(m.detailCache, msg.requestKey)
			} else if m.state == stateDetail {
				delete(m.detailCache, m.stateData)
			}
		}
	case actionFinishedMsg:
		if msg.err == nil {
			clear(m.detailCache)
		}
	case dashboardActionFinishedMsg:
		if msg.err == nil {
			clear(m.detailCache)
		}

	case globalSearchQueryMsg:
		if m.searchShow && msg.query == m.searchInput.Value() && msg.generation == m.searchGeneration {
			return m, m.globalSearchCmd(msg.query, msg.generation)
		}
		return m, nil
	case globalSearchResultMsg:
		if m.searchShow && msg.query == m.searchInput.Value() && msg.generation == m.searchGeneration {
			m.searchLoading = false
			m.searchResults = msg.issues
			m.searchErr = msg.err
			m.searchCursor = 0
		}
		return m, nil

	case switchStateMsg:
		if m.state == stateWelcome && msg.state == stateDashboard {
			currentServer := m.client.GetConfiguredBaseURL()
			if normalizeURL(currentServer) != normalizeURL(m.activeServer) {
				oldGeneration := m.dashboard.generation
				m.activeServer = currentServer
				m.dashboard = newDashboardModel(m.client, m.cfg)
				m.dashboard.generation = oldGeneration + 1
				m.projects = newProjectsModel(m.client)
				m.boards = newBoardsModel(m.client)
				m.issues = newIssuesModel(m.client, m.cfg)
				m.detail = newDetailModel(m.client, m.cfg)
				m.form = newFormModel(m.client, m.cfg)
				m.articles = newArticlesModel(m.client)
				m.resizeChildModels()
				m.detailCache = make(map[string]detailSnapshot)
				m.savedSearches = nil
				m.savedLoaded = false
				m.savedShow = false
				m.paletteRemote = nil
				m.history = nil
				if m.resumeSession == nil {
					m.resumeSession = readSession(m.client.AccountStorageKey())
				}
			}
			if m.resumeSession != nil && normalizeURL(m.resumeSession.Server) == normalizeURL(m.client.AccountStorageKey()) {
				location := m.resumeSession
				m.resumeSession = nil
				m.dashboard.active = activePanel(max(0, min(2, location.HomeSection)))
				m.restoredIssue = location.Screen == stateDetail
				if location.Screen == stateArticleDetail {
					m.history = []navEntry{{state: stateDashboard}, {state: stateArticles}}
				} else if location.Screen != stateDashboard {
					m.history = []navEntry{{state: stateDashboard}}
				}
				return m, m.switchState(location.Screen, location.Data, false)
			}
			m.resumeSession = nil
			m.restoredIssue = false
		}
		cmd := m.switchState(msg.state, msg.data, false)
		return m, cmd

	case pushStateMsg:
		// Push current state to history
		m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
		cmd := m.switchState(msg.state, msg.data, false)
		return m, cmd

	case formContinueToIssueMsg:
		if m.state != stateForm || msg.generation != m.form.generation {
			return m, nil
		}
		clear(m.detailCache)
		return m, m.switchState(stateDetail, msg.issueID, false)
	case cloneSubmittedMsg:
		if m.state != stateForm || msg.generation != m.form.generation {
			return m, nil
		}
		if msg.projectCodeToInvalidate != "" {
			m.issues.invalidateCache(msg.projectCodeToInvalidate)
		}
		cmd := m.switchState(stateDetail, msg.issueID, false)
		return m, cmd

	case popStateMsg:
		if len(m.history) > 0 {
			if msg.projectCodeToInvalidate != "" {
				m.issues.invalidateCache(msg.projectCodeToInvalidate)
			}
			// Pop last state
			last := m.history[len(m.history)-1]
			m.history = m.history[:len(m.history)-1]
			cmd := m.switchState(last.state, last.data, true)
			return m, cmd
		} else {
			// No history, exit on double back in welcome/dashboard
			if m.state == stateDashboard {
				return m, tea.Quit
			}
		}
	}

	// 2. Delegate to currently active sub-model
	switch m.state {
	case stateWelcome:
		m.welcome, cmd = m.welcome.Update(childMsg)
		if m.welcome.loggedIn && m.welcome.client != m.client {
			// A verified login opens a new identity even on the same URL.
			// Rebuild every screen and invalidate in-flight responses.
			m.client = m.welcome.client
			m.accountEpoch++
			m.activeServer = ""
			m.resumeSession = nil

		}
		cmds = append(cmds, cmd)

	case stateDashboard:
		oldSection := m.dashboard.active
		m.dashboard, cmd = m.dashboard.Update(childMsg)
		if oldSection != m.dashboard.active {
			m.persistLocation()
		}
		cmds = append(cmds, cmd)

	case stateProjects:
		m.projects, cmd = m.projects.Update(childMsg)
		cmds = append(cmds, cmd)

	case stateBoards:
		m.boards, cmd = m.boards.Update(childMsg)
		cmds = append(cmds, cmd)

	case stateIssues:
		m.issues, cmd = m.issues.Update(childMsg)
		cmds = append(cmds, cmd)

	case stateDetail:
		m.detail, cmd = m.detail.Update(childMsg)
		cmds = append(cmds, cmd)
		_, typed := childMsg.(tea.KeyMsg)
		_, returned := childMsg.(editorFinishedMsg)
		if (typed || returned) && m.detail.commentDraftTarget != "" &&
			!m.detail.commentDraftUnavailable && !m.detail.loading &&
			(m.detail.mode == modeCommentInput || m.detail.mode == modeCommentEdit) {
			m.detail.commentDraftRevision++
			revision := m.detail.commentDraftRevision
			target := m.detail.commentDraftTarget
			cmds = append(cmds, tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg {
				return commentDraftTick{Target: target, Revision: revision}
			}))
		}

	case stateForm:
		m.form, cmd = m.form.Update(childMsg)
		cmds = append(cmds, cmd)
		_, typed := childMsg.(tea.KeyMsg)
		_, returned := childMsg.(editorFinishedMsg)
		if (typed || returned) && m.form.draftTarget != "" &&
			!m.form.draftUnavailable && m.form.draftPending == nil &&
			!m.form.draftDiscarded && !m.form.loading &&
			m.form.hasUnsavedChanges() {
			m.form.draftRevision++
			revision := m.form.draftRevision
			target := m.form.draftTarget
			cmds = append(cmds, tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg {
				return issueDraftTick{Target: target, Revision: revision}
			}))
		}
	case stateGitHub:
		m.github, cmd = m.github.update(msg)
		cmds = append(cmds, cmd)
	case stateArticles, stateArticleDetail:
		m.articles, cmd = m.articles.Update(childMsg, m.state == stateArticleDetail)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *AppModel) openLinkedGitHub() tea.Cmd {
	var refs []github.Ref
	if m.detail.issue != nil {
		content := m.detail.issue.Description
		for _, comment := range m.detail.issue.Comments {
			content += "\n" + comment.Text
		}
		refs = github.LinkedPulls(content)
	}
	m.history = append(m.history, navEntry{state: m.state, data: m.stateData})
	cmd := m.switchState(stateGitHub, "", false)
	if len(refs) > 0 {
		cmd = m.github.offerLinked(refs)
	}
	return cmd
}

func (m *AppModel) resizeChildModels() {
	// Propagate sizes to child models (adjusting for headers and footers)
	// The application owns a single footer line and a two-line route bar.
	// Horizontal padding belongs to the application, not each child.
	childWidth := max(12, m.width-4)
	childHeight := max(3, m.height-3)

	m.welcome.width = m.width
	m.welcome.height = m.height
	m.welcome.fitInputs()

	m.github.width = childWidth
	m.github.height = childHeight
	m.github.editor.SetWidth(max(12, childWidth-8))
	m.github.editor.SetHeight(max(3, min(10, childHeight-9)))
	m.github.prompt.Width = max(12, childWidth-8)

	m.dashboard.width = childWidth
	m.dashboard.height = childHeight

	m.projects.width = childWidth
	m.projects.height = childHeight

	m.boards.width = childWidth
	m.boards.height = childHeight

	m.issues.width = childWidth
	m.issues.height = childHeight
	if cursor := m.issues.table.Cursor(); cursor >= 0 && cursor < len(m.issues.visibleIssueIDs) {
		m.issues.lastSelectedIssueID = m.issues.visibleIssueIDs[cursor]
	}
	m.issues.updateTableColumns()
	m.issues.updateTableRows()
	m.issues.restoreCursor()

	m.detail.width = childWidth
	m.detail.height = childHeight

	m.form.width = childWidth
	m.form.height = childHeight
	m.form.applyInputSizes()

	m.articles.width = childWidth
	m.articles.height = childHeight
	m.articles.search.Width = max(10, childWidth-12)
	if m.articles.article != nil {
		m.articles.updateViewport()
	}
	if m.articles.editing {
		m.articles.draftTitle.Width = max(10, childWidth-12)
		m.articles.draftContent.SetWidth(max(10, childWidth-12))
		m.articles.draftContent.SetHeight(max(3, childHeight-15))
	}

	// We need to reload viewport sizes since height/width changed
	if m.state == stateDetail {
		m.detail.updateViewportSizes()
	}
}

func (m *AppModel) switchState(state State, data string, isBack bool) tea.Cmd {
	if m.state == stateDetail && (state != stateDetail || data != m.detail.issueKey) &&
		m.detail.commentDraftTarget != "" {
		if err := m.detail.persistCommentDraft(); err != nil {
			m.detail.showCommentDraftError(err)
			return nil
		}
		m.detail.commentDraftTarget = ""
		m.detail.commentDraftRevision++
	}
	if m.state == stateForm && state != stateForm &&
		!m.form.draftDiscarded && m.form.draftTarget != "" &&
		m.form.draftPending == nil && m.form.hasUnsavedChanges() {
		if err := m.form.persistDraft(); err != nil {
			m.status = fmt.Sprintf("Could not preserve draft: %v", err)
			m.isStatusErr = true
			return nil
		}
	}
	m.state = state
	m.stateData = data
	m.persistLocation()

	// Clear any errors/status updates
	m.status = ""
	m.isStatusErr = false

	// Parameterize models if they accept inputs and return appropriate init commands
	switch state {
	case stateGitHub:
		return m.github.open(data)
	case stateWelcome:
		if m.welcome.selectingServer {
			return nil
		}
		return m.welcome.checkAuthCmd()
	case stateDashboard:
		if isBack && m.dashboard.projects != nil && !m.dashboard.loadingIssues && !m.dashboard.loadingProj {
			return nil
		}
		return m.dashboard.loadDataCmd()
	case stateProjects:
		return m.projects.loadProjectsCmd()
	case stateBoards:
		return m.boards.loadBoardsCmd()
	case stateIssues:
		if data == "my-work" {
			return m.issues.initMyWork(m.dashboard.currentWorkQueries(), isBack)
		}
		if strings.HasPrefix(data, "query:") {
			queryStr := strings.TrimPrefix(data, "query:")
			return m.issues.initContext("", queryStr, isBack)
		}
		if strings.HasPrefix(data, "sprint:") {
			return m.issues.initContext("", data, isBack)
		}
		return m.issues.initProject(data, isBack)
	case stateDetail:
		if cached, ok := m.detailCache[data]; ok && time.Since(cached.retrieved) < 2*time.Minute {
			m.detail.issueKey = data
			m.detail.mode = modeNormal
			m.detail.err = nil
			m.detail.loading = false
			m.detail.isModified = false
			m.detail.activeViewport = 0
			m.detail.fullView = false
			m.detail.errPopupShow = false
			m.detail.requestVersion++
			cached.data.requestVersion = m.detail.requestVersion
			cached.data.requestServer = m.client.GetConfiguredBaseURL()
			m.detail, _ = m.detail.Update(cached.data)
			return nil
		}
		m.detail.issueKey = data
		m.detail.loading = true
		m.detail.err = nil
		m.detail.mode = modeNormal
		m.detail.isModified = false
		m.detail.activeViewport = 0
		m.detail.linksCursor = 0
		m.detail.attachmentsCursor = 0
		m.detail.loadingText = ""
		m.detail.fullView = false
		m.detail.errPopupShow = false
		return m.detail.beginDetailLoad()
	case stateForm:
		return m.form.setupForm(data)
	case stateArticles:
		if isBack && m.articles.list != nil {
			return nil
		}
		m.articles.loading = true
		m.articles.err = nil
		return m.articles.loadCmd()
	case stateArticleDetail:
		m.articles.article = &ytcli.Article{IDReadable: data}
		m.articles.loading = true
		m.articles.err = nil
		m.articles.editing = false
		return m.articles.loadDetailCmd(data)
	}
	return nil
}

// The application owns the only persistent footer. Individual screens
// provide content and local dialog instructions, never competing bottom bars.
func (m AppModel) footerHelp() string {
	if m.helpShow || m.paletteShow || m.savedShow || m.searchShow || m.quickRecovery != nil ||
		(m.state == stateDashboard && m.dashboard.actionMode) ||
		(m.state == stateDetail && m.detail.mode == modeActionSelect) ||
		(m.state == stateIssues && (m.issues.actionMode || m.issues.groupPickerOpen ||
			m.issues.columnsOpen || m.issues.schemaFilterOpen || m.issues.sortMode)) {
		return ""
	}
	if m.state == stateForm && (m.form.confirmRetry || m.form.discardPrompt || m.form.errPopupShow) {
		return ""
	}
	if m.state == stateDetail && m.detail.mode != modeNormal {
		hints := m.detail.footerHelp()
		helpKey := m.modifiedHelpHint()
		if helpKey != "" {
			if strings.Contains(hints, "? Help") {
				return strings.ReplaceAll(hints, "? Help", helpKey+" Help")
			}
			if ansi.StringWidth(hints)+ansi.StringWidth(helpKey)+8 <= max(8, m.width-8) {
				return hints + " · " + helpKey + " Help"
			}
		}
		return strings.ReplaceAll(hints, " · ? Help", "")
	}
	if m.state == stateForm && (m.form.filepickerActive || m.form.projectPickerOpen || m.form.choiceOpen || m.form.dateOpen) {
		hints := m.form.footerHelp()
		if help := m.modifiedHelpHint(); help != "" &&
			ansi.StringWidth(hints)+ansi.StringWidth(help)+8 <= max(8, m.width-8) {
			return hints + " · " + help + " Help"
		}
		return hints
	}

	if m.state == stateForm {
		parts := []string{}
		if m.width >= 75 {
			parts = append(parts, "Tab/Shift+Tab Fields")
		}
		parts = append(parts, configuredActionHint(m.cfg, "form.submit")+" Save", "Esc Back")
		if help := m.modifiedHelpHint(); help != "" {
			parts = append(parts, help+" Help")
		}
		return StyleHelp.Render(strings.Join(parts, " · "))
	}

	type hint struct{ action, label string }
	hints := []hint{{"navigation.back", "Back"}}
	switch m.state {
	case stateDashboard:
		hints = []hint{{"navigation.nextSection", "Sections"}, {"navigation.up", "Move"}, {"navigation.open", "Open"}, {"dashboard.create", "New"}, {"dashboard.actions", "Actions"}, {"global.jump", "Find"}, {"global.help", "Help"}}
		if m.width >= 95 {
			hints = append(hints, hint{"dashboard.actionRecover", "Recover"})
			hints = append(hints, hint{"global.github", "GitHub"}, hint{"global.saved", "Views"}, hint{"global.commands", "Actions"})
		}
	case stateIssues:
		hints = append(hints, hint{"navigation.up", "Move"}, hint{"navigation.open", "Open"}, hint{"issues.find", "Find"}, hint{"issues.columns", "Fields"}, hint{"global.help", "Help"})
		if m.width >= 105 {
			hints = append(hints, hint{"issues.actionRecover", "Recover"})
			hints = append(hints, hint{"issues.group", "Group"}, hint{"issues.filter", "Filter"}, hint{"issues.sort", "Sort"}, hint{"issues.create", "New"})
		}
	case stateDetail:
		if m.width >= 100 {
			hints = append(hints, hint{"detail.actionRecover", "Recover"})
		}
		hints = append(hints, hint{"navigation.nextSection", "Sections"}, hint{"navigation.up", "Scroll"}, hint{"detail.field", "Fields"}, hint{"detail.link", "Link"}, hint{"detail.comment", "Comment"}, hint{"global.help", "Help"})
	case stateForm:
		hints = append(hints, hint{"navigation.nextSection", "Next"}, hint{"form.editor", "Editor"}, hint{"form.attach", "Attach"}, hint{"form.submit", "Save"}, hint{"global.help", "Help"})
	case stateProjects:
		hints = append(hints, hint{"navigation.up", "Move"}, hint{"navigation.open", "Issues"}, hint{"projects.find", "Find"}, hint{"projects.create", "New"}, hint{"global.help", "Help"})
	case stateBoards:
		hints = append(hints, hint{"navigation.up", "Move"}, hint{"navigation.open", "Expand"}, hint{"boards.find", "Find"}, hint{"global.help", "Help"})
	case stateArticles:
		hints = append(hints, hint{"navigation.up", "Move"}, hint{"navigation.open", "Read"}, hint{"articles.find", "Find"}, hint{"articles.refresh", "Refresh"}, hint{"global.help", "Help"})
	case stateGitHub:
		return m.github.footerHelp(m.actionHint)
	case stateArticleDetail:
		if m.articles.editing {
			return StyleHelp.Render("Esc Cancel · Tab Fields · Ctrl+S Save")
		}
		hints = append(hints, hint{"navigation.up", "Scroll"}, hint{"article-detail.edit", "Edit"})
	default:
		hints = []hint{{"global.jump", "Find"}, {"global.commands", "Actions"}, {"global.help", "Help"}}
	}
	parts := make([]string, 0, len(hints))
	// The footer has two cells of horizontal padding on each side, inside
	// the application's four-cell content inset.
	budget := max(8, m.width-8)
	help := ""
	for _, item := range hints {
		if item.action == "global.help" && m.actionAvailable(item.action) {
			help = m.actionHint(item.action) + " " + item.label
			break
		}
	}
	for _, item := range hints {
		if item.action == "global.help" || !m.actionAvailable(item.action) {
			continue
		}
		key := m.actionHint(item.action)
		if key == "" || key == "Unbound" {
			continue
		}
		switch item.action {
		case "navigation.nextSection":
			if m.actionAvailable("navigation.previousSection") {
				key += "/" + m.actionHint("navigation.previousSection")
			}
		case "navigation.up":
			if m.actionAvailable("navigation.down") {
				key += "/" + m.actionHint("navigation.down")
			}
		}
		part := key + " " + item.label
		candidate := append(append([]string(nil), parts...), part)
		if help != "" {
			candidate = append(candidate, help)
		}
		if ansi.StringWidth(strings.Join(candidate, " · ")) <= budget {
			parts = append(parts, part)
		}
	}
	if help != "" && ansi.StringWidth(strings.Join(append(parts, help), " · ")) <= budget {
		parts = append(parts, help)
	}
	return StyleHelp.Render(strings.Join(parts, " · "))
}

func (m AppModel) View() string {
	// Welcome owns the fullscreen layout; global Help still overlays it.
	if m.state == stateWelcome {
		view := m.welcome.View()
		if m.helpShow {
			return centeredOverlay(view, m.renderHelpPopup(), m.width, m.height)
		}
		return view
	}

	var childView string
	switch m.state {
	case stateDashboard:
		childView = m.dashboard.View()
	case stateProjects:
		childView = m.projects.View()
	case stateBoards:
		childView = m.boards.View()
	case stateIssues:
		childView = m.issues.View()
	case stateDetail:
		childView = m.detail.View()
	case stateForm:
		childView = m.form.View()
	case stateArticles, stateArticleDetail:
		childView = m.articles.View(m.state == stateArticleDetail)
	case stateGitHub:
		childView = m.github.view(m.actionHint)
	}

	// Routes identify the work item rather than exposing internal screen names.
	crumbs := []string{"Home"}
	routeName := func(state State, data string) string {
		switch state {
		case stateDashboard:
			return ""
		case stateIssues:
			if data == "my-work" {
				return "My work"
			}
			if data != "" && !strings.HasPrefix(data, "query:") {
				return data
			}
			return "Issues"
		case stateDetail:
			if data != "" {
				if m.state == stateDetail && data == m.stateData && m.detail.issue != nil &&
					m.detail.issue.IDReadable != "" {
					return m.detail.issue.IDReadable
				}
				return data
			}
			return "Issue"
		case stateGitHub:
			if data != "" {
				return "GitHub " + data
			}
			return "GitHub review"
		case stateArticles:
			return "Articles"
		case stateArticleDetail:
			if data != "" {
				return data
			}
			return "Article"
		case stateProjects:
			return "Projects"
		case stateBoards:
			return "Agile boards"
		case stateForm:
			if m.form.isClone {
				return "Clone issue"
			}
			if m.form.isEdit {
				return "Edit issue"
			}
			return "New issue"
		default:
			return ""
		}
	}
	for _, entry := range m.history {
		// A recently visited issue is navigation history, not the parent of
		// the issue opened from the jump picker.
		if (entry.state == stateDetail && m.state == stateDetail) ||
			(entry.state == stateArticleDetail && m.state == stateArticleDetail) {
			continue
		}
		if label := routeName(entry.state, entry.data); label != "" {
			crumbs = append(crumbs, label)
		}
	}
	if label := routeName(m.state, m.stateData); label != "" {
		crumbs = append(crumbs, label)
	}
	breadcrumbStr := terminalLine(strings.Join(crumbs, " ❯ "))

	var statusPart string
	statusText := m.status
	if m.configurationError != "" {
		warning := "Configuration error: " + m.configurationError
		if statusText != "" && statusText != warning {
			statusText = warning + " · " + statusText
		} else {
			statusText = warning
		}
	}
	if statusText != "" {
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGreen)).Bold(true)
		if m.isStatusErr || m.configurationError != "" {
			style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true)
		}
		statusPart = "  " + style.Render(terminalLine(statusText))
	}

	route := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Render(" 🧭 " + breadcrumbStr)
	barBudget := max(10, m.width-1)
	if statusPart != "" {
		statusBudget := min(ansi.StringWidth(statusPart), max(0, barBudget-12))
		route = truncateCells(route, barBudget-statusBudget)
		statusPart = truncateCells(statusPart, statusBudget)
	} else {
		route = truncateCells(route, barBudget)
	}
	statusBarText := route + statusPart

	statusBar := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), true, false, false, false).
		BorderForeground(lipgloss.Color(ColorOverlay)).
		Width(m.width).
		Render(statusBarText)

	footerHints := m.footerHelp()
	width := max(12, m.width-4)
	bodyHeight := max(3, m.height-3)
	body := lipgloss.NewStyle().Padding(0, 2).Width(width).
		Height(bodyHeight).MaxHeight(bodyHeight).Render(childView)
	helpRow := lipgloss.NewStyle().Padding(0, 2).Width(width).
		Height(1).MaxHeight(1).Render(truncateCells(footerHints, width))
	baseView := lipgloss.JoinVertical(lipgloss.Left, body, helpRow, statusBar)

	// A single modal surface owns focus and is composed over the terminal
	// frame, independent of which screen opened it.
	var popup string
	switch {
	case m.helpShow:
		popup = m.renderHelpPopup()
	case m.quickRecovery != nil:
		popup = m.renderQuickRecovery()
	case m.paletteShow:
		popup = m.renderPalette()
	case m.savedShow:
		popup = m.renderSavedSearches()
	case m.searchShow:
		popup = m.renderSearchPopup()
	case m.state == stateForm && m.form.errPopupShow && m.form.err != nil:
		popup = m.form.renderErrorPopup()
	case m.state == stateForm && m.form.confirmRetry:
		popup = m.form.renderRetryPrompt()
	case m.state == stateForm && m.form.discardPrompt:
		popup = m.form.renderDiscardPrompt()
	case m.state == stateForm && m.form.projectPickerOpen:
		popup = m.form.renderProjectPicker()
	case m.state == stateForm && (m.form.choiceOpen || m.form.dateOpen):
		popup = m.form.renderChoicePicker()
	}
	if popup != "" {
		return centeredOverlay(baseView, popup, m.width, m.height)
	}
	return baseView
}

var issueIDRegex = regexp.MustCompile(`(?i)^[a-z0-9]+-\d+$`)
var issueURLRegex = regexp.MustCompile(`(?i)(?:/projects/[a-z0-9_-]+/issues/|/issue/|/issues/)([a-z0-9]+-\d+)`)

func normalizeURL(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.TrimSuffix(u, "/")
	return u
}

func parseYouTrackURL(u string) (string, string) {
	loc := issueURLRegex.FindStringSubmatchIndex(u)
	if loc == nil {
		return "", ""
	}

	baseURL := u[:loc[0]]
	issueID := u[loc[2]:loc[3]]

	if !issueIDRegex.MatchString(issueID) {
		return "", ""
	}

	return baseURL, issueID
}

func extractIssueIDFromURL(val string) string {
	matches := issueURLRegex.FindStringSubmatch(val)
	if len(matches) > 1 {
		return matches[1]
	}
	return val
}

// ValidIssueTarget reports whether a command-line target is an issue ID or a
// YouTrack issue URL that the TUI can route without interpreting extra path or
// query text as part of an API request.
func ValidIssueTarget(target string) bool {
	if issueIDRegex.MatchString(target) {
		return true
	}
	baseURL, issueID := parseYouTrackURL(target)
	if issueID == "" || baseURL == "" {
		return false
	}
	lower := strings.ToLower(baseURL)
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

func (m *AppModel) openGlobalSearch() tea.Cmd {
	m.searchShow = true
	m.searchInInputMode = true
	ti := textinput.New()
	ti.Placeholder = "Search task ID or summary..."
	ti.Prompt = " 🔍 "
	ti.Focus()
	ti.SetValue("")
	m.searchInput = ti
	m.searchResults = nil
	m.searchLoading = false
	m.searchErr = nil
	m.searchCursor = 0
	m.searchGeneration++
	return nil
}

func (m *AppModel) scheduleGlobalSearch(query string) tea.Cmd {
	m.searchGeneration++
	m.searchResults = nil
	m.searchErr = nil
	m.searchCursor = 0
	m.searchLoading = strings.TrimSpace(query) != ""
	if !m.searchLoading {
		return nil
	}
	generation := m.searchGeneration
	return tea.Tick(220*time.Millisecond, func(time.Time) tea.Msg { return globalSearchQueryMsg{query: query, generation: generation} })
}

func (m AppModel) globalSearchCmd(query string, generation uint64) tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		clean := strings.TrimSpace(strings.ReplaceAll(query, "\"", ""))
		if clean == "" {
			return globalSearchResultMsg{issues: nil, err: nil, query: query, generation: generation}
		}

		var ytQuery string
		if issueIDRegex.MatchString(clean) {
			ytQuery = fmt.Sprintf("summary: \"%s\" or issue id: %s", clean, clean)
		} else {
			words := strings.Fields(clean)
			var wordQueries []string
			for _, w := range words {
				escapedW := strings.ReplaceAll(w, ")", "\\)")
				escapedW = strings.ReplaceAll(escapedW, "(", "\\(")
				wordQueries = append(wordQueries, escapedW+"*")
			}
			ytQuery = fmt.Sprintf("summary: (%s)", strings.Join(wordQueries, " "))
		}

		issues, err := client.ListIssueSummaries("", ytQuery, 50, 0)

		if err != nil && strings.Contains(strings.ToLower(err.Error()), "invalid_query") {
			ytQuery = fmt.Sprintf("\"%s\"", clean)
			issues, err = client.ListIssueSummaries("", ytQuery, 50, 0)
		}

		return globalSearchResultMsg{issues: issues, err: err, query: query, generation: generation}
	}
}

func (m AppModel) renderSearchPopup() string {
	width := min(72, max(20, m.width-10))
	availableRows := max(1, min(8, m.height-12))
	lines := []string{StyleTitle.Render("Find issues"), m.searchInput.View(), ""}
	switch {
	case m.searchLoading:
		lines = append(lines, StyleSubtext.Render("Searching YouTrack..."))
	case m.searchErr != nil:
		lines = append(lines, StyleErrorMessage.Render(truncateString(terminalLine(m.searchErr.Error()), width-5)))
	case strings.TrimSpace(m.searchInput.Value()) == "":
		lines = append(lines, StyleSubtext.Render("Search by issue ID or title."))
	case len(m.searchResults) == 0:
		lines = append(lines, StyleSubtext.Render("No matching issues."))
	default:
		first := max(0, m.searchCursor-availableRows+1)
		if first == 0 {
			first = 0
		}
		for i := first; i < len(m.searchResults) && i < first+availableRows; i++ {
			issue := m.searchResults[i]
			label := truncateString(terminalLine(issue.IDReadable+"  "+issue.Summary), width-7)
			if i == m.searchCursor {
				lines = append(lines, StyleSelected.Render("▸ "+label))
			} else {
				lines = append(lines, "  "+label)
			}
		}
	}
	lines = append(lines, "", StyleHelp.Render("Type to search · "+configuredActionHint(m.cfg, "picker.previous")+"/"+configuredActionHint(m.cfg, "picker.next")+" Move · "+configuredActionHint(m.cfg, "picker.open")+" Open · "+configuredActionHint(m.cfg, "picker.cancel")+" Close"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).
		Render(strings.Join(lines, "\n"))
}

func (m AppModel) childOwnsKeyboard() bool {
	switch m.state {
	case stateWelcome, stateForm:
		return true
	case stateIssues:
		return m.issues.searchMode || m.issues.groupPickerOpen || m.issues.schemaFilterOpen || m.issues.columnsOpen || m.issues.sortMode || m.issues.actionMode
	case stateDetail:
		return m.detail.mode != modeNormal || m.detail.filepickerActive
	case stateArticles:
		return m.articles.searchActive
	case stateArticleDetail:
		return m.articles.editing
	case stateProjects:
		return m.projects.searchMode
	case stateBoards:
		return m.boards.searchMode
	case stateDashboard:
		return m.dashboard.actionMode
	}
	return false
}

func (m AppModel) isAnyInputFocused() bool {
	switch m.state {
	case stateWelcome:
		return m.welcome.urlInput.Focused() || m.welcome.tokenInput.Focused()
	case stateIssues:
		return m.issues.searchMode || m.issues.groupPickerOpen || m.issues.schemaFilterOpen || m.issues.columnsOpen || m.issues.sortMode || m.issues.actionMode
	case stateArticles:
		return m.articles.searchActive
	case stateArticleDetail:
		return m.articles.editing
	case stateProjects:
		return m.projects.searchMode
	case stateBoards:
		return m.boards.searchMode
	case stateDetail:
		return m.detail.textInput.Focused() ||
			m.detail.commentInput.Focused() ||
			m.detail.trackTimeDateInput.Focused() ||
			m.detail.trackTimeDurationInput.Focused() ||
			m.detail.trackTimeCommentInput.Focused() ||
			m.detail.estimationInput.Focused()
	case stateForm:
		return m.form.projectPickerOpen || m.form.choiceOpen || m.form.dateOpen || m.form.filepickerActive ||
			m.form.summaryInput.Focused() ||
			m.form.descTextArea.Focused() ||
			m.form.assigneeInput.Focused()
	default:
		return false
	}
}
