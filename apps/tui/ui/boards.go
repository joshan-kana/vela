package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type boardsTableRowType int

const (
	rowBoard boardsTableRowType = iota
	rowSprint
	rowStatus
)

type boardsTableRowMeta struct {
	rowType    boardsTableRowType
	boardID    string
	boardName  string
	sprintID   string
	sprintName string
}

type boardsModel struct {
	client  *ytcli.Client
	table   table.Model
	loading bool
	err     error
	spinner spinner.Model
	width   int
	height  int

	// Tree structure fields
	boards         []ytcli.Agile
	expanded       map[string]bool           // key: boardID
	sprints        map[string][]ytcli.Sprint // key: boardID
	loadingSprints map[string]bool           // key: boardID
	rowMetas       []boardsTableRowMeta
	searchMode     bool
	searchInput    textinput.Model
	previousSearch string
}

func newBoardsModel(client *ytcli.Client) boardsModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorViolet))

	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Find boards and loaded sprints..."
	// Initial placeholder table
	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Board / Sprint", Width: 50},
		}),
		table.WithFocused(true),
	)

	// Apply default table styling
	ts := table.DefaultStyles()
	ts.Header = ts.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(ColorOverlay)).
		BorderBottom(true).
		Bold(true)
	ts.Selected = ts.Selected.
		Foreground(lipgloss.Color(ColorBg)).
		Background(lipgloss.Color(ColorCyan)).
		Bold(true)
	t.SetStyles(ts)

	return boardsModel{
		client:         client,
		table:          t,
		loading:        true,
		spinner:        s,
		searchInput:    input,
		expanded:       make(map[string]bool),
		sprints:        make(map[string][]ytcli.Sprint),
		loadingSprints: make(map[string]bool),
	}
}

type boardsDataMsg struct {
	boards []ytcli.Agile
	err    error
}

type sprintsDataMsg struct {
	boardID string
	sprints []ytcli.Sprint
	err     error
}

func (m boardsModel) loadBoardsCmd() tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		boards, err := client.ListAgiles()
		return boardsDataMsg{boards: boards, err: err}
	}
}

func (m boardsModel) loadSprintsCmd(boardID string) tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg {
		sprints, err := client.ListSprints(boardID)
		return sprintsDataMsg{boardID: boardID, sprints: sprints, err: err}
	}
}

func (m boardsModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadBoardsCmd())
}

// All sprints remain available. Recent ones sort first, without silently
// dropping older or undated sprints from the board.
func filterSprints(sprints []ytcli.Sprint) []ytcli.Sprint {
	result := append([]ytcli.Sprint(nil), sprints...)
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Start == 0 {
			return false
		}
		if result[j].Start == 0 {
			return true
		}
		return result[i].Start > result[j].Start
	})
	return result
}

func (m *boardsModel) resizeTable() {
	width := max(20, m.width-8)
	m.table.SetColumns([]table.Column{{Title: "Board / Sprint", Width: width - 2}})
	m.table.SetWidth(width)
	m.table.SetHeight(max(3, min(len(m.rowMetas)+2, max(4, m.height-8))))
}

func (m *boardsModel) rebuildTable() {
	var rows []table.Row
	var metas []boardsTableRowMeta

	for _, board := range m.boards {
		if query := m.searchInput.Value(); query != "" {
			if _, match := fuzzyScore(query, board.Name); !match {
				found := false
				for _, sprint := range m.sprints[board.ID] {
					if _, match = fuzzyScore(query, sprint.Name); match {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
		}
		// Board row
		prefix := "▶  "
		isExpanded := m.expanded[board.ID]
		if isExpanded {
			prefix = "▼  "
		}
		rows = append(rows, table.Row{prefix + terminalLine(board.Name)})
		metas = append(metas, boardsTableRowMeta{
			rowType:   rowBoard,
			boardID:   board.ID,
			boardName: board.Name,
		})

		if isExpanded {
			if m.loadingSprints[board.ID] {
				rows = append(rows, table.Row{"   └─ (Loading sprints...)"})
				metas = append(metas, boardsTableRowMeta{
					rowType: rowStatus,
				})
			} else {
				sprints := m.sprints[board.ID]
				if len(sprints) == 0 {
					rows = append(rows, table.Row{"   └─ (No sprints found)"})
					metas = append(metas, boardsTableRowMeta{
						rowType: rowStatus,
					})
				} else {
					for i, sprint := range sprints {
						if query := m.searchInput.Value(); query != "" {
							if _, match := fuzzyScore(query, board.Name); !match {
								if _, match = fuzzyScore(query, sprint.Name); !match {
									continue
								}
							}
						}
						branch := "   ├─ "
						if i == len(sprints)-1 {
							branch = "   └─ "
						}
						// If the sprint is current (based on dates), mark it
						sprintLabel := sprint.Name
						now := time.Now()
						if sprint.Start != 0 && sprint.Finish != 0 {
							start := time.UnixMilli(sprint.Start)
							finish := time.UnixMilli(sprint.Finish)
							if (start.Before(now) || start.Equal(now)) && (finish.After(now) || finish.Equal(now)) {
								sprintLabel += " [Current]"
							}
						}
						rows = append(rows, table.Row{branch + terminalLine(sprintLabel)})
						metas = append(metas, boardsTableRowMeta{
							rowType:    rowSprint,
							boardID:    board.ID,
							boardName:  board.Name,
							sprintID:   sprint.ID,
							sprintName: sprint.Name,
						})
					}
				}
			}
		}
	}

	m.table.SetRows(rows)
	m.rowMetas = metas
	m.resizeTable()
}

func (m boardsModel) Update(msg tea.Msg) (boardsModel, tea.Cmd) {
	tableHeight := m.height - 7
	if tableHeight < 0 {
		tableHeight = 0
	}
	m.table.SetHeight(tableHeight)

	var cmd tea.Cmd
	switch msg := msg.(type) {
	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case boardsDataMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.boards = msg.boards
		m.rebuildTable()
		return m, nil

	case sprintsDataMsg:
		boardID := msg.boardID
		m.loadingSprints[boardID] = false
		if msg.err == nil {
			m.sprints[boardID] = filterSprints(msg.sprints)
		} else {
			m.sprints[boardID] = nil
		}
		cursor := m.table.Cursor()
		m.rebuildTable()
		m.table.SetCursor(cursor)
		return m, nil

	case tea.KeyMsg:
		if m.searchMode {
			switch msg.String() {
			case "esc":
				m.searchInput.SetValue(m.previousSearch)
				m.searchInput.Blur()
				m.searchMode = false
				m.rebuildTable()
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
				m.rebuildTable()
				m.table.SetCursor(0)
			}
			return m, cmd
		}
		if m.loading {
			return m, nil
		}

		cursor := m.table.Cursor()
		var hasMeta bool
		var meta boardsTableRowMeta
		if cursor >= 0 && cursor < len(m.rowMetas) {
			meta = m.rowMetas[cursor]
			hasMeta = true
		}

		switch msg.String() {
		case "/":
			m.previousSearch = m.searchInput.Value()
			m.searchMode = true
			m.searchInput.Focus()
			return m, nil
		case "esc", "backspace":
			return m, func() tea.Msg {
				return popStateMsg{}
			}
		case "right", " ":
			if hasMeta && meta.rowType == rowBoard {
				boardID := meta.boardID
				if !m.expanded[boardID] {
					m.expanded[boardID] = true
					var sprintCmd tea.Cmd
					if _, exists := m.sprints[boardID]; !exists {
						m.loadingSprints[boardID] = true
						sprintCmd = m.loadSprintsCmd(boardID)
					}
					m.rebuildTable()
					m.table.SetCursor(cursor)
					return m, sprintCmd
				}
			}
		case "left":
			if hasMeta && meta.rowType == rowBoard {
				boardID := meta.boardID
				if m.expanded[boardID] {
					m.expanded[boardID] = false
					m.rebuildTable()
					m.table.SetCursor(cursor)
					return m, nil
				}
			}
		case "enter":
			if hasMeta {
				switch meta.rowType {
				case rowBoard:
					boardID := meta.boardID
					m.expanded[boardID] = !m.expanded[boardID]
					var sprintCmd tea.Cmd
					if m.expanded[boardID] && m.sprints[boardID] == nil {
						m.loadingSprints[boardID] = true
						sprintCmd = m.loadSprintsCmd(boardID)
					}
					m.rebuildTable()
					m.table.SetCursor(cursor)
					return m, sprintCmd
				case rowSprint:
					boardName := meta.boardName
					sprintName := meta.sprintName
					return m, func() tea.Msg {
						sprintData := "sprint:" + meta.boardID + ":" + meta.sprintID + ":" + boardName + ":" + sprintName
						return pushStateMsg{state: stateIssues, data: sprintData}
					}
				}
			}
		case "r":
			m.loading = true
			m.err = nil
			m.expanded = make(map[string]bool)
			m.sprints = make(map[string][]ytcli.Sprint)
			m.loadingSprints = make(map[string]bool)
			return m, m.loadBoardsCmd()
		}

		m.table, cmd = m.table.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m boardsModel) View() string {
	if m.loading {
		return lipgloss.JoinHorizontal(lipgloss.Left, m.spinner.View(), " Loading boards...")
	}
	if m.err != nil {
		return StyleErrorMessage.Render(terminalLine(fmt.Sprintf("Could not load boards: %v · r Retry", m.err)))
	}
	title := StyleTitle.Render(fmt.Sprintf("Agile boards  ·  %d accessible", len(m.boards)))
	lines := []string{title, ""}
	if len(m.rowMetas) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching boards or loaded sprints."))
	} else {
		lines = append(lines, m.table.View())
	}
	if m.searchMode {
		lines = append(lines, "", m.searchInput.View())
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
