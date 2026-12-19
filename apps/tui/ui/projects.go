package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type projectsModel struct {
	client         *ytcli.Client
	projects       []ytcli.Project
	visible        []ytcli.Project
	table          table.Model
	searchInput    textinput.Model
	searchMode     bool
	previousSearch string
	loading        bool
	err            error
	spinner        spinner.Model
	width          int
	height         int
}

func newProjectsModel(client *ytcli.Client) projectsModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Find projects by name or key..."
	t := table.New(table.WithColumns([]table.Column{{Title: "Project", Width: 12}, {Title: "Name", Width: 36}}), table.WithFocused(true))
	styles := table.DefaultStyles()
	styles.Header = styles.Header.BorderStyle(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color(ColorOverlay)).BorderBottom(true).Bold(true)
	styles.Selected = styles.Selected.Foreground(lipgloss.Color(ColorBg)).Background(lipgloss.Color(ColorCyan)).Bold(true)
	t.SetStyles(styles)
	return projectsModel{client: client, table: t, searchInput: input, loading: true, spinner: s}
}

type projectsDataMsg struct {
	projects []ytcli.Project
	err      error
}

func (m projectsModel) loadProjectsCmd() tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg { projects, err := client.ListProjects(); return projectsDataMsg{projects, err} }
}
func (m projectsModel) Init() tea.Cmd { return tea.Batch(m.spinner.Tick, m.loadProjectsCmd()) }

func (m *projectsModel) resizeTable() {
	width := max(20, m.width-7)
	keyWidth := min(18, max(8, width/5))
	nameWidth := max(12, width-keyWidth-4)
	m.table.SetColumns([]table.Column{{Title: "Project", Width: keyWidth}, {Title: "Name", Width: nameWidth}})
	m.table.SetWidth(width)
	m.table.SetHeight(max(3, min(len(m.visible)+2, max(4, m.height-9))))
}
func (m *projectsModel) rebuildRows() {
	selectedID := ""
	if index := m.table.Cursor(); index >= 0 && index < len(m.visible) {
		selectedID = m.visible[index].ID
	}
	m.visible = fuzzyFilter(m.projects, m.searchInput.Value(), func(p ytcli.Project) string { return p.ShortName + " " + p.Name + " " + p.Description })
	rows := make([]table.Row, 0, len(m.visible))
	for _, p := range m.visible {
		rows = append(rows, table.Row{terminalLine(p.ShortName), terminalLine(p.Name)})
	}
	m.table.SetRows(rows)
	if selectedID != "" {
		for i, p := range m.visible {
			if p.ID == selectedID {
				m.table.SetCursor(i)
				break
			}
		}
	}
	m.resizeTable()
}

func (m projectsModel) Update(msg tea.Msg) (projectsModel, tea.Cmd) {
	m.resizeTable()
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case projectsDataMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.projects = msg.projects
			m.rebuildRows()
		}
		return m, nil
	case tea.KeyMsg:
		if m.searchMode {
			switch msg.String() {
			case "esc":
				m.searchInput.SetValue(m.previousSearch)
				m.searchInput.Blur()
				m.searchMode = false
				m.rebuildRows()
				return m, nil
			case "enter":
				m.searchInput.Blur()
				m.searchMode = false
				return m, nil
			}
			previous := m.searchInput.Value()
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			if previous != m.searchInput.Value() {
				m.rebuildRows()
				m.table.SetCursor(0)
			}
			return m, cmd
		}
		switch msg.String() {
		case "esc", "backspace":
			return m, func() tea.Msg { return popStateMsg{} }
		case "/":
			m.previousSearch = m.searchInput.Value()
			m.searchMode = true
			m.searchInput.Focus()
			return m, nil
		case "enter", "n":
			cursor := m.table.Cursor()
			if cursor < 0 || cursor >= len(m.visible) {
				return m, nil
			}
			code := m.visible[cursor].ShortName
			state := stateIssues
			if msg.String() == "n" {
				state = stateForm
			}
			return m, func() tea.Msg { return pushStateMsg{state: state, data: code} }
		case "r":
			m.loading = true
			m.err = nil
			return m, m.loadProjectsCmd()
		}
		if m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.table, cmd = m.table.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m projectsModel) View() string {
	if m.loading {
		return lipgloss.JoinHorizontal(lipgloss.Left, m.spinner.View(), " Loading projects...")
	}
	if m.err != nil {
		return StyleErrorMessage.Render(terminalLine(fmt.Sprintf("Could not load projects: %v · r Retry", m.err)))
	}
	title := StyleTitle.Render(fmt.Sprintf("Projects  ·  %d of %d", len(m.visible), len(m.projects)))
	lines := []string{title, ""}
	if len(m.visible) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching projects."))
	} else {
		lines = append(lines, m.table.View())
	}
	if m.searchMode {
		lines = append(lines, "", m.searchInput.View())
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
