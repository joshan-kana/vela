package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestArticleBrowseAndReadNavigation(t *testing.T) {
	m := newArticlesModel(nil)
	m.width = 90
	m.height = 28
	m, _ = m.Update(articleListMsg{items: []ytcli.Article{
		{ID: "1", IDReadable: "A-1", Summary: "Build guide", Project: &ytcli.Project{ShortName: "EX"}},
		{ID: "2", IDReadable: "A-2", Summary: "Design notes", Project: &ytcli.Project{ShortName: "EX"}},
	}}, false)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")}, false)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("design")}, false)
	if len(m.visible) != 1 || m.visible[0].IDReadable != "A-2" {
		t.Fatal("article fuzzy find selected wrong resource")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}, false)
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}, false)
	if cmd == nil {
		t.Fatal("article Enter didn't navigate")
	}
	dst, ok := cmd().(pushStateMsg)
	if !ok || dst.state != stateArticleDetail || dst.data != "A-2" {
		t.Fatalf("incorrect article route: %+v", dst)
	}
	m.article = &ytcli.Article{IDReadable: "A-2"}
	m, _ = m.Update(articleDetailMsg{id: "A-2", item: &ytcli.Article{IDReadable: "A-2", Summary: "Design notes", Content: "# Header\n\nProject documentation."}}, true)
	if !strings.Contains(m.View(true), "Design notes") {
		t.Fatal("article reader failed")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")}, true)
	if !m.editing {
		t.Fatal("article editor didn't open")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}, true)
	if m.discardPrompt {
		t.Fatal("unchanged article unexpectedly prompts discard")
	}
}
