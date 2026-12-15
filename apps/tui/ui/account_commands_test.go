package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestAccountSwitchRejectsInflightSavedSearchFromSameServer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/users/me" {
			_, _ = w.Write([]byte(`{"id":"user-b","login":"bob"}`))
			return
		}
		if r.Header.Get("Authorization") == "Bearer account-a" {
			close(started)
			<-release
			_ = json.NewEncoder(w).Encode([]ytcli.SavedSearch{{Name: "private account A", Query: "project: A"}})
			return
		}
		_ = json.NewEncoder(w).Encode([]ytcli.SavedSearch{{Name: "account B", Query: "project: B"}})
	}))
	defer server.Close()

	model := NewAppModel("")
	model.state = stateWelcome
	model.client.SetCredentials(server.URL, "account-a")
	old := model.accountCommand(model.loadSavedSearchesCmd())
	results := make(chan tea.Msg, 1)
	go func() { results <- old() }()
	<-started

	candidate := model.client.Snapshot()
	candidate.SetCredentials(server.URL, "account-b")
	if authenticated, err := candidate.CheckAuth(); err != nil || !authenticated {
		t.Fatalf("candidate authentication failed: %v", err)
	}
	model.welcome.pendingServer = &config.ServerConfig{URL: server.URL, Token: "account-b"}
	updated, _ := model.Update(authCheckMsg{authenticated: true, client: candidate})
	model = updated.(AppModel)
	if model.accountEpoch != 1 {
		t.Fatalf("account identity was not changed: %d", model.accountEpoch)
	}
	close(release)
	updated, _ = model.Update(<-results)
	if len(updated.(AppModel).savedSearches) != 0 {
		t.Fatal("previous account's saved searches became visible in new account")
	}
}

func TestHelpFollowsRemappedNavigationKeys(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	model := NewAppModel("")
	model.state = stateDetail
	model.helpShow = true
	model.cfg.Keybindings = map[string][]string{"navigation.down": {"J"}}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	if updated.(AppModel).helpScroll != 1 {
		t.Fatal("new Down binding did not scroll help")
	}
	model = updated.(AppModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if updated.(AppModel).helpScroll != 1 {
		t.Fatal("released default key continued scrolling help")
	}
}

func TestIssueCompletionPreservesLoadedGeneration(t *testing.T) {
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example", "temporary")
	detail := newDetailModel(client, nil)
	detail.issueKey, detail.requestVersion = "TEST-7", 4
	result := detailActionFinishedMsg{requestKey: detail.requestIdentity().key, requestVersion: detail.requestIdentity().version, requestServer: detail.requestIdentity().server}
	if !detail.matchesRequest(result.requestKey, result.requestVersion, result.requestServer) {
		t.Fatal("current issue's own completion was rejected")
	}
}
