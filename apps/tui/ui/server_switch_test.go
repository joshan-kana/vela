package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestServerSwitchDiscardsPreviousServerData(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateWelcome
	m.activeServer = "https://one.example.test"
	m.client.SetCredentials("https://two.example.test", "fixture-secret")
	m.dashboard.issues = []ytcli.Issue{{IDReadable: "PRIVATE-4"}}
	m.issues.issues = []ytcli.Issue{{IDReadable: "PRIVATE-9"}}
	m.detailCache["PRIVATE-9"] = detailSnapshot{}
	m.savedSearches = []ytcli.SavedSearch{{Name: "Private view"}}
	m.savedLoaded = true
	m.resumeSession = &sessionLocation{Server: "https://one.example.test", Version: 1, Screen: stateDetail, Data: "PRIVATE-9"}
	next, _ := m.Update(switchStateMsg{state: stateDashboard})
	m = next.(AppModel)
	if m.state != stateDashboard || m.activeServer != "https://two.example.test" {
		t.Fatalf("wrong destination after switch: %v, %q", m.state, m.activeServer)
	}
	if len(m.dashboard.issues) != 0 || len(m.issues.issues) != 0 || len(m.detailCache) != 0 || len(m.savedSearches) != 0 {
		t.Fatal("old server data leaked into new server state")
	}
	if m.resumeSession != nil {
		t.Fatal("old server session survived switch")
	}
}

func TestMissingRestoredIssueFallsBackHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("")
	m.state = stateDetail
	m.stateData = "EX-99"
	m.detail.issueKey = "EX-99"
	m.restoredIssue = true
	next, _ := m.Update(detailBaseMsg{requestKey: "EX-99", err: errMissingIssue{}})
	m = next.(AppModel)
	if m.state != stateDashboard || !m.isStatusErr {
		t.Fatalf("missing restored issue stranded navigation: %v, %s", m.state, m.status)
	}
}

type errMissingIssue struct{}

func (errMissingIssue) Error() string { return "no longer available" }
