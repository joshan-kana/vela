package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type welcomeModel struct {
	client              *ytcli.Client
	config              *config.Config
	spinner             spinner.Model
	checking            bool
	loggedIn            bool
	err                 error
	configErr           error
	width               int
	height              int
	urlInput            textinput.Model
	tokenInput          textinput.Model
	focusIndex          int
	servers             []config.ServerConfig
	selectingServer     bool
	selectedServerIndex int
	pendingServer       *config.ServerConfig
}

func newWelcomeModel(client *ytcli.Client, cfg *config.Config, configErr error, prefilledURL string) welcomeModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))

	url := textinput.New()
	url.Placeholder = "YouTrack Base URL (e.g., https://company.youtrack.cloud)"
	url.Width = 45

	prevURL := client.GetConfiguredBaseURL()
	if prevURL != "" {
		url.SetValue(prevURL)
	} else {
		url.SetValue("")
	}
	url.Focus()

	token := textinput.New()
	token.Placeholder = "Permanent API Token (hidden)"
	token.Width = 45
	token.EchoMode = textinput.EchoPassword
	token.EchoCharacter = '•'

	m := welcomeModel{
		client:     client,
		config:     cfg,
		spinner:    s,
		checking:   false,
		urlInput:   url,
		tokenInput: token,
		focusIndex: 0,
		err:        configErr,
		configErr:  configErr,
	}

	if prefilledURL != "" {
		m.urlInput.SetValue(prefilledURL)
		m.urlInput.Blur()
		m.tokenInput.Focus()
		m.focusIndex = 1
		m.selectingServer = false
		m.checking = false
	} else {
		if cfg != nil {
			m.servers = cfg.Servers
		}
		// Reconnect to the last valid server automatically; the chooser is
		// recovery/navigation, not a login step on every launch.
		if prevURL != "" && client.HasCredentials() {
			m.checking = true
		} else if len(m.servers) > 0 {
			m.selectingServer = true
		}
	}

	m.fitInputs()
	return m
}

type authCheckMsg struct {
	authenticated bool
	err           error
	client        *ytcli.Client
}

func (m welcomeModel) checkAuthCmd() tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		auth, err := client.CheckAuth()
		return authCheckMsg{authenticated: auth, err: err, client: client}
	}
}

func (m welcomeModel) Init() tea.Cmd {
	if m.selectingServer {
		return m.spinner.Tick
	}
	return tea.Batch(m.spinner.Tick, m.checkAuthCmd())
}

// Keep the textinput viewport narrower than its bordered frame, including
// its prompt and cursor. Recompute offsets on a resize so long URLs scroll
// within one line instead of wrapping into the next form row.
func (m *welcomeModel) fitInputs() int {
	width, height := m.width, m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	paddingX := 4
	if width < 80 || height < 24 {
		paddingX = 1
	}
	available := min(45, max(1, min(72, max(3, width))-2-2*paddingX-14))
	for _, input := range []*textinput.Model{&m.urlInput, &m.tokenInput} {
		input.Width = max(1, available-lipgloss.Width(input.Prompt)-1)
		input.SetCursor(input.Position())
	}
	return available
}

func (m welcomeModel) Update(msg tea.Msg) (welcomeModel, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case authCheckMsg:
		m.checking = false
		if msg.err != nil {
			m.err = msg.err
			m.selectingServer = len(m.servers) > 0
			return m, nil
		}
		m.loggedIn = msg.authenticated
		if m.loggedIn {
			if err := bindAuthenticatedAccount(msg.client); err != nil {
				m.err = fmt.Errorf("cannot access private account state: %w", err)
				m.loggedIn = false
				return m, nil
			}
			if m.pendingServer != nil {
				if err := msg.client.SaveCredentials(m.pendingServer.URL, m.pendingServer.Token); err != nil {
					m.err = fmt.Errorf("could not remember active server: %w", err)
					m.loggedIn = false
					m.checking = false
					return m, nil
				}
				if m.config != nil {
					m.config.URL = m.pendingServer.URL
					m.config.Token = m.pendingServer.Token
				}
				m.pendingServer = nil
			}
			m.client = msg.client
			return m, func() tea.Msg {
				return switchStateMsg{state: stateDashboard}
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.err != nil {
			if msg.String() == "ctrl+c" || msg.String() == "q" {
				return m, tea.Quit
			}
			m.err = nil
			return m, nil
		}

		if !m.checking && !m.loggedIn {
			if m.selectingServer {
				switch msg.String() {
				case "up", "k":
					if m.selectedServerIndex > 0 {
						m.selectedServerIndex--
					}
					return m, nil

				case "down", "j":
					if m.selectedServerIndex < len(m.servers) {
						m.selectedServerIndex++
					}
					return m, nil

				case "enter":
					if m.selectedServerIndex == len(m.servers) {
						m.selectingServer = false
						m.urlInput.Focus()
						m.focusIndex = 0
						return m, nil
					}

					selected := m.servers[m.selectedServerIndex]
					m.pendingServer = &selected
					m.checking = true
					m.err = nil
					client := m.client.Snapshot()
					client.SetCredentials(selected.URL, selected.Token)
					return m, func() tea.Msg {
						auth, err := client.CheckAuth()
						return authCheckMsg{authenticated: auth, err: err, client: client}
					}

				case "ctrl+c", "q":
					return m, tea.Quit
				}
				return m, nil
			}

			switch msg.String() {
			case "esc":
				if len(m.servers) > 0 {
					m.selectingServer = true
					return m, nil
				}

			case "tab", "down":
				m.focusIndex = (m.focusIndex + 1) % 2
				if m.focusIndex == 0 {
					m.tokenInput.Blur()
					m.urlInput.Focus()
				} else {
					m.urlInput.Blur()
					m.tokenInput.Focus()
				}
				return m, nil

			case "shift+tab", "up":
				m.focusIndex = (m.focusIndex - 1 + 2) % 2
				if m.focusIndex == 0 {
					m.tokenInput.Blur()
					m.urlInput.Focus()
				} else {
					m.urlInput.Blur()
					m.tokenInput.Focus()
				}
				return m, nil

			case "enter":
				baseURL := strings.TrimSpace(m.urlInput.Value())
				token := strings.TrimSpace(m.tokenInput.Value())
				if baseURL == "" || token == "" {
					m.err = fmt.Errorf("both Base URL and Token are required")
					return m, nil
				}

				m.checking = true
				m.err = nil
				selected := config.ServerConfig{URL: baseURL, Token: token}
				m.pendingServer = &selected
				client := m.client.Snapshot()
				client.SetCredentials(baseURL, token)
				return m, func() tea.Msg {
					authenticated, err := client.CheckAuth()
					return authCheckMsg{authenticated: authenticated, err: err, client: client}
				}

			case "ctrl+c":
				return m, tea.Quit
			}

			// Forward keys to active input
			if m.focusIndex == 0 {
				m.urlInput, cmd = m.urlInput.Update(msg)
			} else {
				m.tokenInput, cmd = m.tokenInput.Update(msg)
			}
			return m, cmd
		}
	}
	return m, nil
}

func (m welcomeModel) View() string {
	width, height := m.width, m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	compact := width < 80 || height < 24
	paddingX, paddingY := 4, 2
	if compact {
		paddingX, paddingY = 1, 0
	}
	frameWidth := min(72, max(3, width))
	contentWidth := max(1, frameWidth-2-2*paddingX)
	line := func(text string) string {
		return truncateCells(terminalLine(text), contentWidth)
	}
	spacing := "\n\n"
	if compact {
		spacing = "\n"
	}
	showConfigurationError := m.configErr != nil && (m.err == nil || m.err.Error() != m.configErr.Error())
	var body string
	titleText := " Welcome to Vela"
	if hint := configuredModifiedHelpHint(m.config); hint != "" {
		titleText += " · " + hint + " Help"
	}
	titleText += " "

	if m.checking {
		body = lipgloss.JoinHorizontal(lipgloss.Center,
			m.spinner.View(),
			" Checking YouTrack credentials...",
		)
	} else if m.err != nil {
		title := "Error checking connection:"
		if m.configErr != nil && m.err.Error() == m.configErr.Error() {
			title = "Error loading configuration:"
		}
		body = lipgloss.JoinVertical(lipgloss.Left,
			StyleErrorMessage.Render(title),
			line(m.err.Error()),
			"",
			StyleSubtext.Render(line("Press any key to continue or q to quit.")),
		)
	} else if !m.loggedIn {
		var builder strings.Builder
		if m.selectingServer {
			builder.WriteString(StyleTitle.Render(line(titleText)) + spacing)
			builder.WriteString(line("Please select a YouTrack server to connect to:") + spacing)

			// Keep the current selection visible on shorter screens.
			start, visible := m.serverChoiceWindow()
			for i := start; i < start+visible; i++ {
				var itemText string
				if i == len(m.servers) {
					itemText = " ➕ Connect to another YouTrack..."
				} else {
					srv := m.servers[i]
					name := srv.Name
					if name == "" {
						name = srv.URL
					} else {
						name = fmt.Sprintf("%s (%s)", name, srv.URL)
					}
					itemText = " 🌐 " + name
				}

				if i == m.selectedServerIndex {
					builder.WriteString(lipgloss.NewStyle().
						Foreground(lipgloss.Color(ColorBg)).
						Background(lipgloss.Color(ColorCyan)).
						Bold(true).
						Width(contentWidth).
						Render(line(itemText)) + "\n")
				} else {
					builder.WriteString(lipgloss.NewStyle().
						Foreground(lipgloss.Color(ColorText)).
						Width(contentWidth).
						Render(line(itemText)) + "\n")
				}
			}
			builder.WriteString("\n")
			builder.WriteString(StyleHelp.Render(line(" [↑/↓] Navigate  [Enter] Select  [Q/Ctrl+C] Quit ")))
			body = builder.String()
		} else {
			builder.WriteString(StyleTitle.Render(line(titleText)) + spacing)
			builder.WriteString(line("Please configure your YouTrack API connection:") + spacing)

			inputWidth := m.fitInputs()
			// URL input
			urlLabelStyle := lipgloss.NewStyle().Width(12)
			urlLabel := urlLabelStyle.Render("Base URL:")
			urlView := m.urlInput.View()
			if m.focusIndex == 0 {
				urlView = lipgloss.NewStyle().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(lipgloss.Color(ColorViolet)).
					Width(inputWidth).
					Render(urlView)
			} else {
				urlView = lipgloss.NewStyle().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(lipgloss.Color(ColorOverlay)).
					Width(inputWidth).
					Render(urlView)
			}
			urlRow := lipgloss.JoinHorizontal(lipgloss.Center, urlLabel, urlView)
			builder.WriteString(urlRow + spacing)

			// Token input
			tokenLabelStyle := lipgloss.NewStyle().Width(12)
			tokenLabel := tokenLabelStyle.Render("API Token:")
			tokenView := m.tokenInput.View()
			if m.focusIndex == 1 {
				tokenView = lipgloss.NewStyle().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(lipgloss.Color(ColorViolet)).
					Width(inputWidth).
					Render(tokenView)
			} else {
				tokenView = lipgloss.NewStyle().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(lipgloss.Color(ColorOverlay)).
					Width(inputWidth).
					Render(tokenView)
			}
			tokenRow := lipgloss.JoinHorizontal(lipgloss.Center, tokenLabel, tokenView)
			builder.WriteString(tokenRow + spacing)

			if compact {
				help := " [Tab] Next  [Enter] Login  [Ctrl+C] Quit "
				if len(m.servers) > 0 {
					help = " [Tab] Next  [Enter] Login  [Esc] Back  [Ctrl+C] Quit "
				}
				builder.WriteString(StyleHelp.Render(line(help)))
			} else if len(m.servers) > 0 {
				builder.WriteString(StyleHelp.Render(line(" [Tab] Switch Fields  [Enter] Save & Login  [Esc] Back  [Ctrl+C] Quit ")))
			} else {
				builder.WriteString(StyleHelp.Render(line(" [Tab] Switch Fields  [Enter] Save & Login  [Ctrl+C] Quit ")))
			}
			body = builder.String()
		}
	} else {
		body = "Authenticated! Loading dashboard..."
	}

	if showConfigurationError {
		body = lipgloss.JoinVertical(lipgloss.Left,
			StyleErrorMessage.Render(line("Configuration error: "+m.configErr.Error())),
			"", body)
	}

	// Preserve the spacious normal layout without overflowing compact terminals.
	box := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Padding(paddingY, paddingX).
		Width(frameWidth-2).
		Align(lipgloss.Center, lipgloss.Center)
	if !compact {
		boxHeight := 14
		if !m.checking && !m.loggedIn {
			if m.selectingServer {
				boxHeight = 12 + len(m.servers)
			} else {
				boxHeight = 16
			}
		}
		if showConfigurationError {
			boxHeight += 2
		}
		// Height measures content; border and padding also occupy terminal cells.
		box = box.Height(min(boxHeight, max(1, height-2-2*paddingY)))
	}

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box.Render(body))

}

// The chooser reserves rows for headings, spacing, footer, borders and the
// optional configuration warning before deciding how many servers can fit.
func (m welcomeModel) serverChoiceWindow() (int, int) {
	width, height := m.width, m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	compact := width < 80 || height < 24
	paddingY, headingRows := 2, 7
	if compact {
		paddingY, headingRows = 0, 5
	}
	warningRows := 0
	if m.configErr != nil && (m.err == nil || m.err.Error() != m.configErr.Error()) {
		warningRows = 2
	}
	visible := max(1, min(len(m.servers)+1, height-2-2*paddingY-headingRows-warningRows))
	start := max(0, min(m.selectedServerIndex-visible/2, len(m.servers)+1-visible))
	return start, visible
}
