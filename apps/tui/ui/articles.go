package ui

import (
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

type articlesModel struct {
	client        *ytcli.Client
	list          []ytcli.Article
	visible       []ytcli.Article
	article       *ytcli.Article
	cursor        int
	search        textinput.Model
	searchActive  bool
	loading       bool
	err           error
	width, height int
	reader        viewport.Model
	editing       bool
	editingTitle  bool
	draftTitle    textinput.Model
	draftContent  textarea.Model
	initialTitle  string
	initialBody   string
	discardPrompt bool
	editError     error
}

type articleListMsg struct {
	items []ytcli.Article
	err   error
}
type articleDetailMsg struct {
	id   string
	item *ytcli.Article
	err  error
}
type articleSavedMsg struct {
	id  string
	err error
}

func newArticlesModel(client *ytcli.Client) articlesModel {
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Find article by title, project or ID..."
	input.Blur()
	title := textinput.New()
	title.Prompt = ""
	body := textarea.New()
	body.ShowLineNumbers = false
	body.SetHeight(12)
	return articlesModel{client: client, search: input, draftTitle: title, draftContent: body, reader: viewport.New(0, 0)}
}
func (m articlesModel) loadCmd() tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg { items, err := client.ListArticles(); return articleListMsg{items, err} }
}
func (m articlesModel) loadDetailCmd(id string) tea.Cmd {
	client := m.client.Snapshot()
	return func() tea.Msg { item, err := client.GetArticle(id); return articleDetailMsg{id, item, err} }
}
func (m *articlesModel) filter() {
	m.visible = fuzzyFilter(m.list, m.search.Value(), func(article ytcli.Article) string {
		project := ""
		if article.Project != nil {
			project = article.Project.Name + " " + article.Project.ShortName
		}
		return article.IDReadable + " " + article.Summary + " " + project
	})
	m.cursor = min(max(0, m.cursor), max(0, len(m.visible)-1))
}
func (m *articlesModel) updateViewport() {
	width := max(10, m.width-10)
	height := max(3, m.height-13)
	m.reader.Width = width
	m.reader.Height = height
	if m.article == nil {
		return
	}
	content := terminalText(m.article.Content)
	if content == "" {
		content = "This article has no content."
	}
	rendered := lipgloss.NewStyle().Width(width).Render(content)
	if md, err := glamour.NewTermRenderer(markdownStyle(), glamour.WithWordWrap(width)); err == nil {
		if formatted, err := md.Render(content); err == nil {
			rendered = formatted
		}
	}
	offset := m.reader.YOffset
	m.reader.SetContent(rendered)
	m.reader.SetYOffset(offset)
}
func (m *articlesModel) startEditor() {
	if m.article == nil {
		return
	}
	m.editing = true
	m.editingTitle = true
	m.discardPrompt = false
	m.editError = nil
	m.draftTitle.SetValue(terminalLine(m.article.Summary))
	m.draftTitle.Width = max(20, m.width-12)
	m.draftTitle.Focus()
	m.draftContent.SetValue(terminalText(m.article.Content))
	m.initialTitle = m.draftTitle.Value()
	m.initialBody = m.draftContent.Value()
	m.draftContent.SetWidth(max(20, m.width-10))
	m.draftContent.SetHeight(max(4, m.height-15))
	m.draftContent.Blur()
}

func (m articlesModel) editorChanged() bool {
	return m.article != nil && (m.draftTitle.Value() != m.initialTitle ||
		m.draftContent.Value() != m.initialBody)
}

func (m articlesModel) Update(msg tea.Msg, detail bool) (articlesModel, tea.Cmd) {
	switch msg := msg.(type) {
	case articleListMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.list = msg.items
			sortArticleProjects(m.list)
			m.filter()
		}
		return m, nil
	case articleDetailMsg:
		if !detail || m.article == nil || m.article.IDReadable != msg.id {
			return m, nil
		}
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.article = msg.item
			m.updateViewport()
		}
		return m, nil
	case articleSavedMsg:
		if !detail || m.article == nil || m.article.IDReadable != msg.id {
			return m, nil
		}
		m.loading = false
		m.editError = msg.err
		if msg.err == nil {
			m.editing = false
			return m, m.loadDetailCmd(msg.id)
		}
		return m, nil
	case tea.KeyMsg:
		if m.loading {
			if msg.String() == "esc" {
				return m, func() tea.Msg { return popStateMsg{} }
			}
			return m, nil
		}
		if m.editing {
			if m.discardPrompt {
				switch msg.String() {
				case "y":
					m.editing = false
					m.discardPrompt = false
				case "n", "esc":
					m.discardPrompt = false
				}
				return m, nil
			}
			switch msg.String() {
			case "esc":
				if m.editorChanged() {
					m.discardPrompt = true
				} else {
					m.editing = false
				}
				return m, nil
			case "tab", "shift+tab":
				m.editingTitle = !m.editingTitle
				if m.editingTitle {
					m.draftContent.Blur()
					m.draftTitle.Focus()
				} else {
					m.draftTitle.Blur()
					m.draftContent.Focus()
				}
				return m, nil
			case "ctrl+s":
				// Untrusted bytes are removed from the editable preview, never
				// from a server field that the user has not changed.
				title, content := m.article.Summary, m.article.Content
				if m.draftTitle.Value() != m.initialTitle {
					title = strings.TrimSpace(m.draftTitle.Value())
				}
				if m.draftContent.Value() != m.initialBody {
					content = m.draftContent.Value()
				}
				if title == m.article.Summary && content == m.article.Content {
					m.editing = false
					return m, nil
				}
				if strings.TrimSpace(title) == "" {
					m.editError = fmt.Errorf("article title cannot be empty")
					return m, nil
				}
				id := m.article.IDReadable
				updated := m.article.Updated
				client := m.client.Snapshot()
				m.loading = true
				m.editError = nil
				return m, func() tea.Msg { return articleSavedMsg{id, client.UpdateArticle(id, updated, title, content)} }
			}
			var cmd tea.Cmd
			if m.editingTitle {
				m.draftTitle, cmd = m.draftTitle.Update(msg)
			} else {
				m.draftContent, cmd = m.draftContent.Update(msg)
			}
			return m, cmd
		}
		if detail {
			switch msg.String() {
			case "esc", "backspace":
				return m, func() tea.Msg { return popStateMsg{} }
			case "e":
				m.startEditor()
				return m, nil
			case "r":
				m.loading = true
				return m, m.loadDetailCmd(m.article.IDReadable)
			case "up", "k", "pgup", "ctrl+u":
				m.reader.ScrollUp(3)
				return m, nil
			case "down", "j", "pgdown", "ctrl+d":
				m.reader.ScrollDown(3)
				return m, nil
			case "home":
				m.reader.GotoTop()
				return m, nil
			case "end":
				m.reader.GotoBottom()
				return m, nil
			}
			return m, nil
		}
		if m.searchActive {
			switch msg.String() {
			case "esc":
				m.searchActive = false
				m.search.SetValue("")
				m.search.Blur()
				m.filter()
				return m, nil
			case "enter":
				m.searchActive = false
				m.search.Blur()
				return m, nil
			}
			old := m.search.Value()
			input, cmd := m.search.Update(msg)
			m.search = input
			if old != input.Value() {
				m.cursor = 0
				m.filter()
			}
			return m, cmd
		}
		switch msg.String() {
		case "esc", "backspace":
			return m, func() tea.Msg { return popStateMsg{} }
		case "/":
			m.searchActive = true
			m.search.Focus()
			return m, nil
		case "r":
			m.loading = true
			m.err = nil
			return m, m.loadCmd()
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = min(max(0, len(m.visible)-1), m.cursor+1)
		case "enter":
			if m.cursor < len(m.visible) {
				id := m.visible[m.cursor].IDReadable
				return m, func() tea.Msg { return pushStateMsg{state: stateArticleDetail, data: id} }
			}
		}
	}
	return m, nil
}

func (m articlesModel) View(detail bool) string {
	width := max(24, m.width-7)
	if m.loading && m.article == nil && detail {
		return StyleSubtext.Render("Loading article...")
	}
	if m.loading && !detail && len(m.list) == 0 {
		return StyleSubtext.Render("Loading articles...")
	}
	if m.err != nil {
		return StyleErrorMessage.Render(terminalLine(m.err.Error()) + " · r Retry or Esc Back")
	}
	if detail && m.article != nil {
		title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render(terminalLine(m.article.Summary))
		project := ""
		if m.article.Project != nil {
			project = m.article.Project.Name
		}
		subtitle := StyleSubtext.Render(terminalLine(m.article.IDReadable + "  ·  " + project))
		if m.editing {
			lines := []string{StyleTitle.Render("Edit article"), "", m.draftTitle.View(), "", m.draftContent.View()}
			if m.editError != nil {
				lines = append(lines, "", StyleErrorMessage.Render(terminalLine(m.editError.Error())))
			}
			if m.discardPrompt {
				lines = append(lines, "", StyleErrorMessage.Render("Discard unsaved changes?  y Yes · n No"))
			}
			return lipgloss.JoinVertical(lipgloss.Left, lines...)
		}
		lines := []string{title, subtitle, "", m.reader.View()}
		return lipgloss.JoinVertical(lipgloss.Left, lines...)
	}
	lines := []string{StyleTitle.Render(fmt.Sprintf("Knowledge base · %d articles", len(m.list))), StyleSubtext.Render("YouTrack Articles"), ""}
	if m.searchActive {
		lines = append(lines, m.search.View(), "")
	}
	if len(m.visible) == 0 {
		lines = append(lines, StyleSubtext.Render("No accessible articles match this search."))
	}
	shown := max(3, m.height-10)
	first := max(0, m.cursor-shown+1)
	if first == 0 {
		first = 0
	}
	for i := first; i < len(m.visible) && i < first+shown; i++ {
		article := m.visible[i]
		label := article.IDReadable + "  " + article.Summary
		if article.Project != nil {
			label += "  · " + article.Project.ShortName
		}
		if article.ParentArticle != nil {
			label = "  ↳ " + label
		}
		label = truncateString(terminalLine(label), width-4)
		if i == m.cursor {
			lines = append(lines, StyleSelected.Render("▸ "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// Sort articles by project before fuzzy ranking without interpreting YouTrack
// projects or article categories through local configuration.
func sortArticleProjects(items []ytcli.Article) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := "", ""
		if items[i].Project != nil {
			a = items[i].Project.ShortName
		}
		if items[j].Project != nil {
			b = items[j].Project.ShortName
		}
		if a == b {
			return items[i].Summary < items[j].Summary
		}
		return a < b
	})
}
