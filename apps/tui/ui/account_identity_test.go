package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestAuthenticatedAccountKeepsDraftsAndSessionsAfterTokenRotation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users/me" {
			http.NotFound(w, r)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer original", "Bearer renewed":
			_, _ = fmt.Fprint(w, `{"id":"7-3","login":"owner"}`)
		case "Bearer other":
			_, _ = fmt.Fprint(w, `{"id":"7-9","login":"colleague"}`)
		default:
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}
	}))
	defer server.Close()

	newClient := func(token string) *ytcli.Client {
		t.Helper()
		client := ytcli.NewClient()
		client.SetCredentials(server.URL, token)
		return client
	}
	original := newClient("original")
	legacyKey := original.AccountStorageKey()
	var revision string
	if err := saveDraftVersion(legacyKey, "comment", "EX-1", map[string]string{"text": "unfinished"}, &revision); err != nil {
		t.Fatal(err)
	}
	if authenticated, err := original.CheckAuth(); err != nil || !authenticated {
		t.Fatalf("original authentication: %v", err)
	}
	if err := bindAuthenticatedAccount(original); err != nil {
		t.Fatal(err)
	}
	if original.AccountStorageKey() != legacyKey {
		t.Fatal("existing private state was moved instead of retained")
	}
	if err := writeSession(sessionLocation{Version: 1, Server: legacyKey, Screen: stateDetail, Data: "EX-1"}); err != nil {
		t.Fatal(err)
	}
	renewed := newClient("renewed")
	if authenticated, err := renewed.CheckAuth(); err != nil || !authenticated {
		t.Fatalf("renewed authentication: %v", err)
	}
	if err := bindAuthenticatedAccount(renewed); err != nil {
		t.Fatal(err)
	}
	if renewed.AccountStorageKey() != legacyKey {
		t.Fatal("token renewal replaced the verified account's storage identity")
	}
	var recovered map[string]string
	exists, err := loadDraft(renewed.AccountStorageKey(), "comment", "EX-1", &recovered)
	if err != nil || !exists || recovered["text"] != "unfinished" {
		t.Fatalf("rotated token cannot recover the original draft: %v, %+v", err, recovered)
	}
	if session := readSession(renewed.AccountStorageKey()); session == nil || session.Data != "EX-1" {
		t.Fatal("rotated token cannot recover the original location")
	}
	other := newClient("other")
	if authenticated, err := other.CheckAuth(); err != nil || !authenticated {
		t.Fatalf("other authentication: %v", err)
	}
	if err := bindAuthenticatedAccount(other); err != nil {
		t.Fatal(err)
	}
	if other.AccountStorageKey() == legacyKey {
		t.Fatal("different account reused the first user's storage identity")
	}
	exists, err = loadDraft(other.AccountStorageKey(), "comment", "EX-1", &recovered)
	if err != nil || exists {
		t.Fatal("private draft leaked to a different authenticated account")
	}
	if session := readSession(other.AccountStorageKey()); session != nil {
		t.Fatal("private session leaked to a different authenticated account")
	}

	dir, err := stateDirectory()
	if err != nil {
		t.Fatal(err)
	}
	accounts := filepath.Join(dir, "accounts")
	files, err := os.ReadDir(accounts)
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]bool{legacyKey: false, other.AccountStorageKey(): false}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		info, err := file.Info()
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			t.Fatalf("account identity %q does not have private regular-file permissions: %v", file.Name(), info.Mode())
		}
		data, err := os.ReadFile(filepath.Join(accounts, file.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var record accountStorageAlias
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		if _, known := recorded[record.StorageKey]; !known {
			t.Fatalf("unexpected private storage identity in %q", file.Name())
		}
		recorded[record.StorageKey] = true
	}
	for _, exists := range recorded {
		if !exists {
			t.Fatal("authenticated account has no recoverable private storage identity")
		}
	}
}

func TestAccountIdentityRequiresVerifiedUser(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://example.test", "unverified")
	if err := bindAuthenticatedAccount(client); err == nil {
		t.Fatal("unverified credentials acquired an account namespace")
	}
}

func TestDirectIssueStartupAuthenticatesBeforeLoadingAccountState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var authReads, issueReads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/users/me":
			authReads.Add(1)
			_, _ = fmt.Fprint(w, `{"id":"7-12","login":"owner"}`)
		case "/api/issues/EXAMPLE-1":
			issueReads.Add(1)
			_, _ = fmt.Fprint(w, `{"id":"4-1","idReadable":"EXAMPLE-1","summary":"Verified issue"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	original := ytcli.NewClient()
	original.SetCredentials(server.URL, "old")
	if authenticated, err := original.CheckAuth(); err != nil || !authenticated {
		t.Fatalf("original authentication: %v", err)
	}
	if err := bindAuthenticatedAccount(original); err != nil {
		t.Fatal(err)
	}
	priorKey := original.AccountStorageKey()
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.URL = server.URL
	cfg.Token = "renewed"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	authReads.Store(0)

	app := NewAppModel("EXAMPLE-1")
	if app.state != stateDetail {
		t.Fatal("direct issue did not start in detail mode")
	}
	commands, ok := app.Init()().(tea.BatchMsg)
	if !ok || len(commands) < 1 {
		t.Fatal("initialization did not dispatch account verification")
	}
	authResult := commands[0]()
	if got := issueReads.Load(); got != 0 {
		t.Fatalf("issue was fetched before authenticated account ownership: %d reads", got)
	}
	next, load := app.Update(authResult)
	app = next.(AppModel)
	if authReads.Load() != 1 || load == nil || app.detail.err != nil ||
		app.client.AccountStorageKey() != priorKey {
		t.Fatalf("direct issue authentication did not recover the existing account: %v", app.detail.err)
	}
	if got := issueReads.Load(); got != 0 {
		t.Fatalf("issue was fetched before the authenticated account was installed: %d reads", got)
	}
	issueResult := load()
	if got := issueReads.Load(); got != 1 {
		t.Fatalf("authenticated direct issue did not load exactly once: %d reads", got)
	}
	next, _ = app.Update(issueResult)
	app = next.(AppModel)
	if app.detail.issue == nil || app.detail.issue.IDReadable != "EXAMPLE-1" ||
		app.detail.issue.Summary != "Verified issue" || app.detail.err != nil || app.detail.loading {
		t.Fatalf("direct issue did not display the response from YouTrack: %+v, %v", app.detail.issue, app.detail.err)
	}
}

func TestDirectIssueRejectsUnauthenticatedFetch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var issues atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/issues/") {
			issues.Add(1)
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer server.Close()
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.URL = server.URL
	cfg.Token = "expired"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("EXAMPLE-2")
	commands := app.Init()().(tea.BatchMsg)
	next, load := app.Update(commands[0]())
	app = next.(AppModel)
	if load != nil || app.detail.loading || app.detail.err == nil || issues.Load() != 0 {
		t.Fatalf("unauthenticated direct issue was not stopped: %+v, %v", app.detail.issue, app.detail.err)
	}
}
