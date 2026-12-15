package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestExecutableQuickActionKindsMatchDeclarativeContract(t *testing.T) {
	for _, kind := range config.ActionCommandTypes() {
		t.Run(kind, func(t *testing.T) {
			var method, path string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method, path = r.Method, r.URL.Path
				if kind == config.ActionUpdateField || kind == config.ActionUpdateBoard {
					// These operations start by fetching the project's schema.
					http.Error(w, "schema unavailable", http.StatusServiceUnavailable)
					return
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()
			client := ytcli.NewClient()
			client.SetCredentials(server.URL, "fixture-token")
			command := config.ActionCommand{Type: kind, Field: "Priority", Value: "High", Values: []string{"Sprint A"}}
			err := executeActionCommand(client, "DEMO-1", command)
			if method == "" {
				t.Fatalf("advertised command %q never reached its request handler: %v", kind, err)
			}
			expectedMethod, expectedPath := http.MethodGet, "/api/issues/DEMO-1"
			switch kind {
			case config.ActionComment:
				expectedMethod, expectedPath = http.MethodPost, "/api/issues/DEMO-1/comments"
			case config.ActionAssign:
				expectedMethod = http.MethodPost
			}
			if method != expectedMethod || path != expectedPath {
				t.Fatalf("advertised command %q executed %s %s instead of %s %s", kind, method, path, expectedMethod, expectedPath)
			}
		})
	}
	if err := executeActionLocked(nil, "DEMO-1", config.ActionConfig{Name: "Example", Commands: []config.ActionCommand{{Type: "field"}}}); err == nil || !strings.Contains(err.Error(), "unsupported command") {
		t.Fatalf("unsupported declarative command passed execution validation: %v", err)
	}
}

func TestIssueActionMenuRemainsAvailableWithoutCustomActions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDetail
	app.width, app.height = 100, 32
	app.detail.width, app.detail.height = 100, 32
	app.detail.issue = &ytcli.Issue{IDReadable: "DEMO-1"}
	app.detail.issueKey = "DEMO-1"
	app.detail.loading = false
	app.cfg.Keybindings = map[string][]string{"detail.quickActions": {"z"}}
	if err := validateActionBindings(app.cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	if !app.actionAvailable("detail.quickActions") {
		t.Fatal("Full View menu is unavailable without custom actions")
	}
	for _, key := range []string{" ", "z"} {
		next, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		app = next.(AppModel)
		if key == " " && app.detail.mode != modeNormal {
			t.Fatal("released shortcut still opens issue actions")
		}
	}
	if app.detail.mode != modeActionSelect || !strings.Contains(app.detail.View(), "Toggle Full View") {
		t.Fatal("remapped shortcut does not open the available Full View menu")
	}
	app.detail.mode = modeNormal
	app.paletteKind = paletteCommands
	listed := false
	for _, item := range app.paletteItems() {
		if item.actionID == "detail.quickActions" {
			listed = true
			break
		}
	}
	if !listed {
		t.Fatal("command palette hides the available issue action menu")
	}
	app.detail.mode = modeActionSelect
	next, _ := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	if app.detail.mode != modeNormal || !app.detail.fullView {
		t.Fatal("Full View cannot be activated without custom actions")
	}
}

func TestInvalidManagedShortcutIsVisibleOnDirectGitHubLaunch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := config.ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"keybindings":{"detail.comment":["e"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("owner/repo#12")
	if app.state != stateGitHub || !app.isStatusErr || !strings.Contains(app.status, "conflicts") {
		t.Fatalf("direct GitHub launch concealed invalid declarative settings: state=%v status=%q", app.state, app.status)
	}
	app.width, app.height = 100, 32
	if !strings.Contains(app.View(), "Configuration error") {
		t.Fatal("configuration error is not visible on initial screen")
	}
}

func TestInvalidCommandsNeverCreateAmbiguousRecoveryCheckpoints(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "fixture-token")
	for _, action := range []config.ActionConfig{
		{Name: "No comment", Commands: []config.ActionCommand{{Type: config.ActionComment}}},
		{Name: "No field", Commands: []config.ActionCommand{{Type: config.ActionUpdateField, Value: "Done"}}},
		{Name: "Invalid second step", Commands: []config.ActionCommand{{Type: config.ActionComment, Value: "first"}, {Type: config.ActionComment}}},
	} {
		if err := executeAction(client, "EX-1", action); err == nil {
			t.Fatalf("invalid action %q was accepted", action.Name)
		}
		_, exists, err := readQuickAction(client, "EX-1")
		if err != nil || exists {
			t.Fatalf("invalid action %q created an ambiguous checkpoint: exists=%t err=%v", action.Name, exists, err)
		}
	}
}

func TestConfigurationErrorsPersistUntilFixed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := config.ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"keybindings":{"detail.comment":["e"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("")
	app.state, app.width, app.height = stateDashboard, 80, 24
	if app.configurationError == "" {
		t.Fatal("initial invalid config was not retained")
	}
	welcome := NewAppModel("")
	welcome.width, welcome.height = 80, 24
	if welcome.welcome.err == nil {
		t.Fatal("welcome omitted initial configuration error")
	}
	dismissed, _ := welcome.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	welcome = dismissed.(AppModel)
	if welcome.welcome.err != nil || !strings.Contains(welcome.View(), "Configuration error") {
		t.Fatal("welcome screen hides the unresolved configuration error after dismissal")
	}
	next, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	app = next.(AppModel)
	if app.configurationError == "" || !strings.Contains(app.View(), "Configuration error") {
		t.Fatal("configuration warning disappeared after an unrelated key")
	}
	app.switchState(stateProjects, "", false)
	if app.configurationError == "" || !strings.Contains(app.View(), "Configuration error") {
		t.Fatal("configuration warning disappeared after navigation")
	}
	if err := os.WriteFile(path, []byte(`{"keybindings":{"detail.comment":["x"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	keys, err := config.ReadKeybindings()
	if err != nil {
		t.Fatal(err)
	}
	next, _ = app.Update(bindingsReloadMsg{keys: keys})
	app = next.(AppModel)
	if app.configurationError != "" || strings.Contains(app.View(), "Configuration error") {
		t.Fatalf("warning remained after corrected managed configuration: %q", app.configurationError)
	}
}
