package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestOlderDetailResponseCannotReplaceNewerRefresh(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDetail
	app.stateData = "DEMO-7"
	app.detail.issueKey = "DEMO-7"
	app.detail.loading = true
	app.detail.requestVersion = 4
	newest := &ytcli.Issue{IDReadable: "DEMO-7", Summary: "Latest revision"}
	old := &ytcli.Issue{IDReadable: "DEMO-7", Summary: "Obsolete revision"}
	oldReply := detailBaseMsg{requestKey: "DEMO-7", requestVersion: 3, issue: old}
	next, _ := app.Update(oldReply)
	app = next.(AppModel)
	if app.detail.issue != nil {
		t.Fatalf("stale reply replaced current detail: %q", app.detail.issue.Summary)
	}
	next, _ = app.Update(detailBaseMsg{requestKey: "DEMO-7", requestVersion: 4, issue: newest})
	app = next.(AppModel)
	if app.detail.issue == nil || app.detail.issue.Summary != newest.Summary {
		t.Fatal("current request was discarded")
	}
	if app.detail.loading {
		t.Fatal("current request did not finish")
	}
}

func TestWrongServerDetailAndActionResultsCannotChangeActiveIssue(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDetail
	app.stateData = "DEMO-7"
	app.detail.issueKey = "DEMO-7"
	app.detail.requestVersion = 5
	app.detail.loading = true
	server := app.client.GetConfiguredBaseURL()
	if server == "" {
		server = "https://current.example"
		app.client.SetCredentials(server, "token")
	}
	previous := "https://other.example"
	next, _ := app.Update(detailBaseMsg{
		requestKey: "DEMO-7", requestVersion: 5, requestServer: previous,
		issue: &ytcli.Issue{IDReadable: "DEMO-7", Summary: "Other account"},
	})
	app = next.(AppModel)
	if app.detail.issue != nil {
		t.Fatal("response from a different server was accepted")
	}
	next, _ = app.Update(detailActionFinishedMsg{
		requestKey: "DEMO-7", requestVersion: 3, requestServer: previous,
	})
	app = next.(AppModel)
	if !app.detail.loading {
		t.Fatal("stale write completion changed current loading state")
	}
	_, _ = app.Update(tea.WindowSizeMsg{Width: 81, Height: 26})
}
