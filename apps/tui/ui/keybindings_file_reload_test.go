package ui

import (
	"os"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestReloadingKeybindingsFileChangesActionsWithoutRebuilding(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	settings := &config.Config{
		Keybindings: map[string][]string{"detail.comment": {"x"}},
	}
	if err := config.SaveConfig(settings); err != nil {
		t.Fatal(err)
	}
	app := AppModel{
		state: stateDetail, width: 90,
		cfg: &config.Config{},
	}
	app.detail = newDetailModel(nil, app.cfg)
	app.detail.issueKey = "EXAMPLE-8"
	app.detail.issue = &ytcli.Issue{IDReadable: "EXAMPLE-8"}
	app.detail.loading = false
	for _, newKey := range []string{"x", "z"} {
		settings.Keybindings["detail.comment"] = []string{newKey}
		if err := config.SaveConfig(settings); err != nil {
			t.Fatal(err)
		}
		keys, err := config.ReadKeybindings()
		if err != nil {
			t.Fatal(err)
		}
		next, _ := app.Update(bindingsReloadMsg{keys: keys})
		app = next.(AppModel)
		if app.actionHint("detail.comment") != newKey {
			t.Fatalf("remap %s did not update key hints", newKey)
		}
		app.detail.mode = modeNormal
		app.detail.commentInput.Blur()
		result, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
		app = result.(AppModel)
		if app.detail.mode != modeNormal {
			t.Fatal("released default opened comment editor")
		}
		result, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(newKey)})
		app = result.(AppModel)
		if app.detail.mode != modeCommentInput {
			t.Fatalf("configured key %s did not open comment editor", newKey)
		}
	}
	app.detail.mode = modeNormal
	app.detail.commentInput.Blur()
	result, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if result.(AppModel).detail.mode != modeNormal {
		t.Fatal("previous user remap was not released when it changed")
	}
}

func TestAppModelRearmsWatcherAfterEachKeybindingChange(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	settings := &config.Config{
		Keybindings: map[string][]string{"detail.comment": {"x"}},
	}
	if err := config.SaveConfig(settings); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	first := watchKeybindings([32]byte{}, fsnotify.NewWatcher)().(bindingsReloadMsg)
	if first.err != nil {
		t.Fatalf("initial keybindings did not load: %+v", first)
	}

	created := make(chan *fsnotify.Watcher, 1)
	app := AppModel{
		cfg: &config.Config{},
		newKeybindingWatcher: func() (*fsnotify.Watcher, error) {
			watcher, err := fsnotify.NewWatcher()
			if err == nil {
				created <- watcher
			}
			return watcher, err
		},
	}
	next, pending := app.Update(first)
	app = next.(AppModel)
	if hint := app.actionHint("detail.comment"); hint != "x" {
		t.Fatalf("initial binding was not applied: %q", hint)
	}

	revision := first.revision
	for _, key := range []string{"z", "w"} {
		if pending == nil {
			t.Fatalf("watcher was not rearmed before binding %q", key)
		}
		received := make(chan tea.Msg, 1)
		go func(cmd tea.Cmd) {
			received <- cmd()
		}(pending)

		var watcher *fsnotify.Watcher
		select {
		case watcher = <-created:
		case msg := <-received:
			t.Fatalf("watcher completed before a binding change: %+v", msg)
		case <-time.After(3 * time.Second):
			t.Fatal("watcher was not started")
		}
		defer func() { _ = watcher.Close() }()

		// An unrelated event must be consumed before changing the file.
		// The unbuffered event channel proves a subscription is active.
		select {
		case watcher.Events <- fsnotify.Event{Name: path + ".unrelated", Op: fsnotify.Write}:
		case msg := <-received:
			t.Fatalf("watcher stopped without a binding change: %+v", msg)
		case <-time.After(3 * time.Second):
			t.Fatal("watcher did not consume filesystem events")
		}

		settings.Keybindings["detail.comment"] = []string{key}
		if err := config.SaveConfig(settings); err != nil {
			t.Fatal(err)
		}
		var reloaded bindingsReloadMsg
		select {
		case msg := <-received:
			var ok bool
			reloaded, ok = msg.(bindingsReloadMsg)
			if !ok || reloaded.err != nil || reloaded.revision == revision {
				t.Fatalf("watcher did not observe binding %q: %+v", key, msg)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("watcher missed binding change to %q", key)
		}
		next, pending = app.Update(reloaded)
		app = next.(AppModel)
		if hint := app.actionHint("detail.comment"); hint != key {
			t.Fatalf("binding %q was not applied: %q", key, hint)
		}
		revision = reloaded.revision
	}
	if pending == nil {
		t.Fatal("watcher was not rearmed after the second binding change")
	}
}

func TestConfigWatcherObservesAtomicRemapsWithoutPolling(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	settings := &config.Config{
		Keybindings: map[string][]string{"detail.comment": {"x"}},
	}
	if err := config.SaveConfig(settings); err != nil {
		t.Fatal(err)
	}
	first := watchKeybindings([32]byte{}, fsnotify.NewWatcher)().(bindingsReloadMsg)
	if first.err != nil || first.keys["detail.comment"][0] != "x" {
		t.Fatalf("initial binding snapshot failed: %+v", first)
	}
	revision := first.revision
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"z", "w"} {
		created := make(chan *fsnotify.Watcher, 1)
		factory := func() (*fsnotify.Watcher, error) {
			watcher, err := fsnotify.NewWatcher()
			if err == nil {
				created <- watcher
			}
			return watcher, err
		}
		received := make(chan bindingsReloadMsg, 1)
		go func(previous [32]byte) {
			received <- watchKeybindings(previous, factory)().(bindingsReloadMsg)
		}(revision)
		var watcher *fsnotify.Watcher
		select {
		case watcher = <-created:
		case <-time.After(3 * time.Second):
			t.Fatal("production watcher was not created")
		}
		// The production entry point must consume an unrelated event before
		// the file is changed. Polling implementations cannot satisfy this.
		select {
		case watcher.Events <- fsnotify.Event{Name: path + ".unrelated", Op: fsnotify.Write}:
		case <-time.After(3 * time.Second):
			_ = watcher.Close()
			t.Fatal("production watcher did not consume filesystem events")
		}
		settings.Keybindings["detail.comment"] = []string{key}
		if err := config.SaveConfig(settings); err != nil {
			_ = watcher.Close()
			t.Fatal(err)
		}
		select {
		case msg := <-received:
			if msg.err != nil || len(msg.keys["detail.comment"]) != 1 ||
				msg.keys["detail.comment"][0] != key || msg.revision == revision {
				t.Fatalf("production watcher did not apply remap to %q: %+v", key, msg)
			}
			revision = msg.revision
		case <-time.After(3 * time.Second):
			_ = watcher.Close()
			t.Fatalf("production watcher never observed atomic remap to %q", key)
		}
	}
}

// A changed config must not be consumed until its own filesystem event arrives.
// Unbuffered event channels make event consumption observable without sleeps.
func TestConfigWatcherRequiresMatchingEvents(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	settings := &config.Config{
		Keybindings: map[string][]string{"detail.comment": {"x"}},
	}
	if err := config.SaveConfig(settings); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	original := readKeybindingRevision(path)
	if original.err != nil {
		t.Fatal(original.err)
	}
	settings.Keybindings["detail.comment"] = []string{"z"}
	if err := config.SaveConfig(settings); err != nil {
		t.Fatal(err)
	}

	send := func(watcher *fsnotify.Watcher, event fsnotify.Event) {
		t.Helper()
		select {
		case watcher.Events <- event:
		case <-time.After(3 * time.Second):
			t.Fatal("watcher did not consume the filesystem event")
		}
	}
	receive := func(results <-chan bindingsReloadMsg) bindingsReloadMsg {
		t.Helper()
		select {
		case result := <-results:
			return result
		case <-time.After(3 * time.Second):
			t.Fatal("watcher did not respond to the filesystem event")
			return bindingsReloadMsg{}
		}
	}
	observe := func() (*fsnotify.Watcher, <-chan bindingsReloadMsg) {
		t.Helper()
		watcher := &fsnotify.Watcher{
			Events: make(chan fsnotify.Event),
			Errors: make(chan error),
		}
		results := make(chan bindingsReloadMsg, 1)
		go func() {
			results <- awaitKeybindingEvent(path, watcher, original.revision)
		}()
		return watcher, results
	}

	unrelated, ignored := observe()
	send(unrelated, fsnotify.Event{Name: path + ".unrelated", Op: fsnotify.Write})
	close(unrelated.Events)
	if result := receive(ignored); result.err == nil || result.keys != nil {
		t.Fatalf("unrelated event caused an early config reload: %+v", result)
	}

	matching, received := observe()
	send(matching, fsnotify.Event{Name: path, Op: fsnotify.Write})
	result := receive(received)
	close(matching.Events)
	if result.err != nil || result.revision == original.revision ||
		len(result.keys["detail.comment"]) != 1 || result.keys["detail.comment"][0] != "z" {
		t.Fatalf("matching event did not reload the changed bindings: %+v", result)
	}
}

func TestDeclarativeBindingChangesUseTheActiveActionRegistry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	app.state = stateDetail
	app.detail.issue = &ytcli.Issue{IDReadable: "EXAMPLE-3"}
	app.detail.issueKey = "EXAMPLE-3"
	app.detail.loading = false
	managedPath, err := config.ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managedPath, []byte(`{"keybindings":{"detail.yank":["z"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	msg := readKeybindingRevision(path)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	next, _ := app.Update(msg)
	app = next.(AppModel)
	if hint := app.actionHint("detail.yank"); hint != "z" {
		t.Fatalf("declarative shortcut was not applied: %q", hint)
	}
	for _, key := range []string{"y", "z"} {
		next, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		app = next.(AppModel)
		if key == "y" && app.detail.mode != modeNormal {
			t.Fatal("default shortcut remained active after declarative remap")
		}
	}
	if app.detail.mode != modeYank {
		t.Fatal("remapped declarative shortcut did not activate its action")
	}
}

func TestEmptyDeclarativeFileIsNotTreatedAsMissing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := config.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	previous := readKeybindingRevision(path)
	if previous.err != nil {
		t.Fatal(previous.err)
	}
	managed, err := config.ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte{}, 0600); err != nil {
		t.Fatal(err)
	}
	changed := readKeybindingRevision(path)
	if changed.err == nil || changed.revision == previous.revision {
		t.Fatal("empty managed file silently replaced the absent configuration")
	}
}
