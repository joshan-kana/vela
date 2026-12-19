package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestResolvedActionConfigurationClearsPreviousErrorStatus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := config.ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"actions":{"EX":[{"name":"Blank","shortcut":"b","commands":[{"type":"comment"}]}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("")
	configPath, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	bad := readKeybindingRevision(configPath)
	if bad.err == nil {
		t.Fatal("invalid action configuration was not detected")
	}
	next, _ := app.Update(bad)
	app = next.(AppModel)
	if !app.isStatusErr || !strings.Contains(app.status, "Could not reload") {
		t.Fatalf("expected an initial reload warning: %q", app.status)
	}
	if err := os.WriteFile(path, []byte(`{"actions":{"EX":[{"name":"Valid","shortcut":"b","commands":[{"type":"comment","value":"Hello"}]}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	fixed := readKeybindingRevision(configPath)
	if fixed.err != nil {
		t.Fatal(fixed.err)
	}
	next, _ = app.Update(fixed)
	app = next.(AppModel)
	if app.configurationError != "" || app.isStatusErr || strings.Contains(app.status, "Could not reload") {
		t.Fatalf("corrected configuration retained an obsolete warning: config=%q status=%q isErr=%t", app.configurationError, app.status, app.isStatusErr)
	}
	if app.status != "Configuration valid; restart to apply other settings" {
		t.Fatalf("corrected managed action should require restart, status=%q", app.status)
	}
	if got := app.cfg.GetActions("EX"); len(got) != 0 {
		t.Fatalf("action was unexpectedly applied before restart: %+v", got)
	}
}

func TestCorrectedKeybindingRequiresNoRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if _, err := config.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("")
	if err := os.WriteFile(path, []byte(`{"keybindings":{"detail.comment":["e"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	next, _ := app.Update(readKeybindingRevision(path))
	app = next.(AppModel)
	if app.configurationError == "" {
		t.Fatal("invalid keybinding not reported")
	}
	if err := os.WriteFile(path, []byte(`{"keybindings":{"detail.comment":["x"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	fixed := readKeybindingRevision(path)
	if fixed.err != nil {
		t.Fatal(fixed.err)
	}
	next, _ = app.Update(fixed)
	app = next.(AppModel)
	if app.configurationError != "" || app.isStatusErr || app.status != "Keybindings updated" {
		t.Fatalf("corrected keybinding should take effect without restart: config=%q status=%q", app.configurationError, app.status)
	}
}

func TestStillInvalidConfigurationCannotReportKeybindingSuccess(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg, err := config.LoadLocalConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Actions = config.ActionsMap{"EX": {{Name: "Broken", Shortcut: "x", Commands: []config.ActionCommand{{Type: "comment"}}}}}
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("")
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Keybindings = map[string][]string{"detail.comment": {"z"}}
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	next, _ := app.Update(readKeybindingRevision(path))
	app = next.(AppModel)
	if app.configurationError == "" || !app.isStatusErr || strings.Contains(app.status, "Keybindings updated") {
		t.Fatalf("new bindings hid unresolved action error: status=%q, config=%q", app.status, app.configurationError)
	}
}
