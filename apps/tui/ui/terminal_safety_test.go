package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestRemoteYouTrackTextCannotControlTerminal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	payload := "東京 🧰 " + "\x1b]52;c;YWJj\a" + "\u202e" + " End"
	requireSafe := func(t *testing.T, view string) {
		t.Helper()
		if strings.Contains(view, "\x1b]52;") || strings.Contains(view, "YWJj\a") || strings.Contains(view, "\u202e") {
			t.Fatal("remote text emitted a terminal escape or directional override")
		}
		if !strings.Contains(stripAnsi(view), "東京 🧰") {
			t.Fatal("display lost harmless Unicode")
		}
	}
	t.Run("SavedPicker", func(t *testing.T) {
		m := NewAppModel("")
		m.width, m.height = 80, 24
		m.savedShow = true
		m.savedFilter = textinput.New()
		m.savedSearches = []ytcli.SavedSearch{{Name: payload, Query: "project: TEST"}}
		requireSafe(t, m.renderSavedSearches())
	})
	t.Run("Dashboard", func(t *testing.T) {
		m := newDashboardModel(nil, nil)
		m.width, m.height = 80, 24
		m.loadingIssues = false
		m.issues = []ytcli.Issue{{IDReadable: "TEST-1", Summary: payload}}
		requireSafe(t, strings.Join(m.sectionLines(60, 18), "\n"))
	})
	t.Run("DetailLoading", func(t *testing.T) {
		m := newDetailModel(nil, nil)
		m.width, m.height = 80, 24
		m.loading = true
		m.loadingText = payload
		requireSafe(t, m.View())
	})
	t.Run("DetailStatus", func(t *testing.T) {
		m := newDetailModel(nil, nil)
		m.width, m.height = 80, 24
		m.issue = &ytcli.Issue{IDReadable: "TEST-1"}
		m.statusMessage = payload
		requireSafe(t, m.footerHelp())
	})
	t.Run("Metadata", func(t *testing.T) {
		m := newDetailModel(nil, nil)
		m.width, m.height = 80, 24
		m.issue = &ytcli.Issue{IDReadable: "TEST-1", Summary: payload}
		requireSafe(t, m.metadataView())
	})
	t.Run("ProjectList", func(t *testing.T) {
		m := newProjectsModel(nil)
		m.width, m.height = 80, 24
		m.loading = false
		m.projects = []ytcli.Project{{ID: "proj", ShortName: "TEST", Name: payload}}
		m.rebuildRows()
		requireSafe(t, m.View())
	})
	t.Run("ProjectFields", func(t *testing.T) {
		m := newDetailModel(nil, nil)
		m.width, m.height = 80, 24
		m.issue = &ytcli.Issue{IDReadable: "TEST-1"}
		m.projectFields = []ytcli.ChoiceField{{Name: payload, ValueType: "enum", Options: []string{"One"}}}
		m.openFieldInspector()
		requireSafe(t, m.renderFieldInspector())
	})
	t.Run("GroupedIssues", func(t *testing.T) {
		cfg := &config.Config{Fields: []string{"ID", "Summary"}, PageSize: 20, MaxIssues: 100}
		m := newIssuesModel(nil, cfg)
		m.width, m.height = 80, 24
		m.loading = false
		m.groupBy = "Summary"
		m.issues = []ytcli.Issue{{IDReadable: "TEST-1", Summary: payload}}
		m.updateTableRows()
		requireSafe(t, strings.Join(m.table.Rows()[0], " "))
	})
	t.Run("BoardList", func(t *testing.T) {
		m := newBoardsModel(nil)
		m.width, m.height = 80, 24
		m.loading = false
		m.boards = []ytcli.Agile{{ID: "board", Name: payload}}
		m.rebuildTable()
		requireSafe(t, m.table.View())
	})
	t.Run("ArticleEditor", func(t *testing.T) {
		m := newArticlesModel(nil)
		m.width, m.height = 80, 24
		m.article = &ytcli.Article{IDReadable: "TEST-A", Summary: payload, Content: payload}
		m.startEditor()
		requireSafe(t, m.View(true))
	})
	t.Run("ArticleList", func(t *testing.T) {
		m := newArticlesModel(nil)
		m.width, m.height = 80, 24
		m.loading = false
		m.visible = []ytcli.Article{{IDReadable: "TEST-A", Summary: payload}}
		requireSafe(t, m.View(false))
	})
}

func TestTerminalTextSanitizingPreservesContentAndLayout(t *testing.T) {
	text := "世界 ✨\nSecond line"
	if got := terminalText(text); got != text {
		t.Fatalf("multiline content was changed: %q", got)
	}
	if got := terminalLine(text); got != "世界 ✨ Second line" {
		t.Fatalf("single-line content was not kept on one row: %q", got)
	}
}

func TestUntrustedContextualLabelsCannotEmitTerminalControls(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	payload := "Good name \x1b]52;c;YWJj\a malicious"
	noControls := func(label, s string) {
		t.Helper()
		if strings.Contains(s, "\x1b]52;") || strings.Contains(s, "YWJj\a") {
			t.Errorf("%s emitted terminal control sequence", label)
		}
	}
	noControls("Assignee suggestions", renderAssigneeSuggestions([]ytcli.User{{FullName: payload, Login: "demo"}}, 0))
	m := NewAppModel("")
	m.width, m.height = 80, 24
	m.status = payload
	noControls("App status", m.View())
	d := newDetailModel(nil, nil)
	d.width, d.height = 80, 24
	d.issue = &ytcli.Issue{IDReadable: "TEST-1"}
	d.mode = modeBoardsSelect
	d.boardsOptions = []string{payload}
	d.tempBoards = map[string]bool{}
	noControls("Board selector", d.View())
}
