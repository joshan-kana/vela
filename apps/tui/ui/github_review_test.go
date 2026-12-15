package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func typedKey(key string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}
func TestGitHubReviewNavigationAndInlineDraft(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := NewAppModel("https://github.com/example-organization/independent-repository/pull/37")
	if app.state != stateGitHub || app.github.ref.String() != "example-organization/independent-repository#37" {
		t.Fatalf("direct GitHub link unavailable: state=%s ref=%s", app.state, app.github.ref.String())
	}
	next, _ := app.Update(tea.WindowSizeMsg{Width: 45, Height: 16})
	app = next.(AppModel)
	head := "abc111"
	ref := app.github.ref
	next, _ = app.Update(githubLoadedMsg{generation: app.github.generation, ref: ref, kind: "pull",
		data: github.Pull{Number: 37, Title: "Replace an old architecture", Head: github.Head{SHA: head}, State: "open"}})
	app = next.(AppModel)
	next, _ = app.Update(githubLoadedMsg{generation: app.github.generation, ref: ref, kind: "user", data: github.User{Login: "reviewer"}})
	app = next.(AppModel)
	next, _ = app.Update(typedKey("2"))
	app = next.(AppModel)
	if app.github.pane != reviewFiles {
		t.Fatal("files key did not select the requested pane")
	}
	next, _ = app.Update(githubLoadedMsg{generation: app.github.generation, ref: ref, head: head, kind: "files",
		data: []github.File{{Filename: "lib/components/ui.go", Status: "modified", Patch: "@@ -4,2 +4,3 @@\n context\n+new change\n another"}}})
	app = next.(AppModel)
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	if !app.github.inDiff {
		t.Fatal("Enter did not open the selected diff")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app = next.(AppModel)
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app = next.(AppModel)
	next, _ = app.Update(typedKey("c"))
	app = next.(AppModel)
	if app.github.composer != reviewInlineComposer || app.github.draft.Line != 5 || app.github.draft.Side != "RIGHT" {
		t.Fatalf("lost selected GitHub diff location: %+v", app.github.draft)
	}
	app.github.editor.SetValue("This change needs an explanation")
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	app = next.(AppModel)
	if len(app.github.draft.Pending) != 1 || app.github.draft.Pending[0].Path != "lib/components/ui.go" {
		t.Fatalf("inline comment wasn't kept in review draft: %+v", app.github.draft.Pending)
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = next.(AppModel)
	next, _ = app.Update(typedKey("a"))
	app = next.(AppModel)
	if app.github.composer != reviewGeneralComposer {
		t.Fatal("approve action did not open composer")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	app = next.(AppModel)
	if app.github.confirm != "review" {
		t.Fatal("approval didn't require explicit confirmation")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = next.(AppModel)
	if app.github.confirm != "" || len(app.github.draft.Pending) != 1 {
		t.Fatal("cancelled approval discarded pending review or remained armed")
	}
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		next, _ = app.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app = next.(AppModel)
		view := app.View()
		if !strings.Contains(stripAnsi(view), "example-organization") {
			t.Errorf("%dx%d: GitHub identity not visible", size[0], size[1])
		}
	}
}
func TestGitHubRequestGenerationGuardsReferenceAndHead(t *testing.T) {
	model := newGithubModel()
	_ = model.open("acme/widget#14")
	oldGeneration := model.generation
	oldRef := model.ref
	_ = model.open("another/client#19")
	next, _ := model.update(githubLoadedMsg{generation: oldGeneration, ref: oldRef, kind: "pull",
		data: github.Pull{Title: "Stale"}})
	model = next
	if model.pull != nil {
		t.Fatal("old PR response crossed request identity")
	}
	currentRef := model.ref
	next, _ = model.update(githubLoadedMsg{generation: model.generation, ref: currentRef, kind: "pull",
		data: github.Pull{Title: "Current", State: "open", Head: github.Head{SHA: "current-sha"}}})
	model = next
	next, _ = model.update(githubLoadedMsg{generation: model.generation, ref: currentRef, head: "old-sha",
		kind: "files", data: []github.File{{Filename: "leaked.txt"}}})
	model = next
	if len(model.files) != 0 {
		t.Fatal("stale diff replaced current PR head")
	}
}
func TestGitHubAccessibleFromUnconfiguredYouTrackWelcome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("YOUTRACK_TOKEN", "")
	t.Setenv("YOUTRACK_BASE_URL", "")
	app := NewAppModel("")
	if app.state != stateWelcome {
		t.Fatalf("expected unconfigured welcome screen, got %s", app.state)
	}
	next, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	app = next.(AppModel)
	if app.state != stateGitHub {
		t.Fatal("GitHub depends on YouTrack authentication")
	}
}

func TestGitHubCommandsFollowLiveRemappedActionsAndHelp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/other-org/another-app/pull/18")
	next, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	app = next.(AppModel)
	app.github.pull = &github.Pull{Title: "Keyboard workflow", State: "open", Head: github.Head{SHA: "abc123"}}
	app.github.account = "reviewer"
	app.github.files = []github.File{{Filename: "src/app.go"}}
	app.github.loaded["files"] = true

	next, _ = app.Update(bindingsReloadMsg{keys: map[string][]string{
		"github.files":   {"z"},
		"github.approve": {"p"},
	}})
	app = next.(AppModel)
	if app.actionHint("github.files") != "z" {
		t.Fatalf("runtime binding not applied: %q", app.actionHint("github.files"))
	}

	next, _ = app.Update(typedKey("2"))
	app = next.(AppModel)
	if app.github.pane != reviewOverview {
		t.Fatal("replaced default still opens Files")
	}
	next, _ = app.Update(typedKey("z"))
	app = next.(AppModel)
	if app.github.pane != reviewFiles {
		t.Fatal("remapped key did not select Files")
	}
	if !strings.Contains(stripAnsi(app.View()), "z Files") {
		t.Fatal("tab labels do not reflect runtime remapping")
	}

	next, _ = app.Update(typedKey("a"))
	app = next.(AppModel)
	if app.github.composer != reviewNoComposer {
		t.Fatal("released approval key still executes")
	}
	next, _ = app.Update(typedKey("p"))
	app = next.(AppModel)
	if app.github.composer != reviewGeneralComposer {
		t.Fatal("new approval key does not work")
	}
	next, _ = app.Update(typedKey("p"))
	app = next.(AppModel)
	if app.github.editor.Value() != "p" {
		t.Fatal("text entry lost focus to a review shortcut")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = next.(AppModel)

	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = next.(AppModel)
	if !app.paletteShow {
		t.Fatal("GitHub command palette not open")
	}
	app.paletteInput.SetValue("changed files")
	items := app.paletteItems()
	if len(items) != 1 || items[0].actionID != "github.files" {
		t.Fatalf("palette does not derive semantic action: %+v", items)
	}
	if !strings.Contains(stripAnsi(app.renderPalette()), "z") {
		t.Fatal("palette hint does not reflect remapped key")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = next.(AppModel)
	next, _ = app.Update(typedKey("?"))
	app = next.(AppModel)
	if !app.helpShow || !strings.Contains(stripAnsi(app.renderHelpPopup()), "z") {
		t.Fatal("GitHub contextual help missing runtime binding")
	}
}

func TestReviewThreadResolutionUsesCurrentViewerPermissions(t *testing.T) {
	m := newGithubModel()
	m.ref = github.Ref{Owner: "independent-org", Repo: "library", Number: 99}
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "head"}}
	m.account = "reviewer"
	m.inThread = true
	m.threadIndex = 0
	m.threads = []github.Thread{{ID: "thread", IsResolved: false}}
	next, cmd := m.performAction("github.thread.resolve")
	if cmd != nil || next.confirm != "" || next.err == nil {
		t.Fatal("resolve offered without server-confirmed permission")
	}
	m.threads[0].ViewerCanResolve = true
	next, cmd = m.performAction("github.thread.resolve")
	if cmd != nil || next.confirm != "resolve" {
		t.Fatal("permitted resolve did not require confirmation")
	}
	m.confirm = ""
	m.err = nil
	m.threads[0].IsResolved = true
	m.threads[0].ViewerCanUnresolve = false
	next, cmd = m.performAction("github.thread.resolve")
	if cmd != nil || next.confirm != "" || next.err == nil {
		t.Fatal("reopen offered without permission")
	}
}

func TestCommentReviewRequiresSummaryBeforeConfirmation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := newGithubModel()
	m.account = "reviewer"
	m.ref = github.Ref{Owner: "independent", Repo: "project", Number: 11}
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "head"}}
	m.beginComposer(reviewGeneralComposer, "COMMENT")
	next, cmd := m.updateKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || next.confirm != "" || next.err == nil || next.composer != reviewGeneralComposer {
		t.Fatal("comment-only review attempted to submit without a required summary")
	}
	m.beginComposer(reviewGeneralComposer, "APPROVE")
	next, cmd = m.updateKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || next.confirm != "review" {
		t.Fatal("GitHub allows an approval without summary text")
	}
}

func TestGitHubHelpListsOnlyActionableShortcuts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/another/independent/pull/19")
	next, _ := app.Update(tea.WindowSizeMsg{Width: 45, Height: 16})
	app = next.(AppModel)
	var keys []string
	for _, entry := range app.helpEntries() {
		keys = append(keys, entry.key)
	}
	for _, key := range []string{"Ctrl+P", "S", "v", "q", "Home", "End"} {
		if slices.Contains(keys, key) {
			t.Errorf("GitHub Help advertised unsupported shortcut %q", key)
		}
	}
	for _, key := range []string{"Ctrl+K", "?", "2", "4", "Esc", "Enter"} {
		if !slices.Contains(keys, key) {
			t.Errorf("GitHub Help omitted usable shortcut %q", key)
		}
	}
}

func TestDeniedThreadActionsAreNotAdvertised(t *testing.T) {
	m := newGithubModel()
	m.ref = github.Ref{Owner: "test", Repo: "project", Number: 3}
	m.account = "reviewer"
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "sha"}}
	m.inThread = true
	m.threads = []github.Thread{{ID: "thread", IsResolved: false}}
	app := AppModel{state: stateGitHub, github: m}
	if m.actionAvailable("github.thread.resolve") {
		t.Fatal("thread falsely advertises resolution permission")
	}
	for _, item := range app.paletteItems() {
		if item.actionID == "github.thread.resolve" {
			t.Fatal("command palette exposes forbidden resolution action")
		}
	}
	if strings.Contains(m.footerHelp(app.actionHint), "Resolve") {
		t.Fatal("footer advertises forbidden resolution")
	}
	m.threads[0].ViewerCanResolve = true
	if !m.actionAvailable("github.thread.resolve") {
		t.Fatal("allowed resolution action hidden")
	}
	if !strings.Contains(m.footerHelp(app.actionHint), "Resolve") {
		t.Fatal("allowed resolution missing from footer")
	}
	m.threads[0].IsResolved = true
	m.threads[0].ViewerCanUnresolve = true
	if !strings.Contains(m.footerHelp(app.actionHint), "Reopen") {
		t.Fatal("resolved thread should offer Reopen, not Resolve")
	}
}

func TestGitHubCommandPaletteHelpOwnsEscapeAndClosesOnRemap(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewAppModel("https://github.com/fixture/repo/pull/3")
	m.width, m.height = 80, 24
	m.cfg.Keybindings = map[string][]string{"global.help": {"ctrl+y"}}
	m.github.pull = &github.Pull{State: "open", Head: github.Head{SHA: "ref"}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = next.(AppModel)
	if !m.paletteShow {
		t.Fatal("GitHub command palette did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = next.(AppModel)
	if !m.helpShow || !m.paletteShow || !strings.Contains(stripAnsi(m.View()), "Keyboard shortcuts") {
		t.Fatal("GitHub palette did not display foreground Help overlay")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(AppModel)
	if m.helpShow || !m.paletteShow {
		t.Fatal("Help Escape leaked into GitHub palette")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if next.(AppModel).paletteShow {
		t.Fatal("GitHub palette could not close after Help")
	}
}
