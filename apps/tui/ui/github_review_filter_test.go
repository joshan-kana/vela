package ui

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func TestGitHubFileFindSelectsOriginalIdentityAndAdjacentNavigation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/unrelated/another-project/pull/31")
	next, _ := app.Update(tea.WindowSizeMsg{Width: 45, Height: 16})
	app = next.(AppModel)
	app.github.pull = &github.Pull{State: "open", Head: github.Head{SHA: "current"}, Title: "Review sample"}
	app.github.account = "another-reviewer"
	app.github.loaded["files"] = true
	app.github.files = []github.File{
		{Filename: "scripts/initial.nix", Status: "modified", Patch: "@@ -1 +1 @@\n-old\n+new"},
		{Filename: "docs/product.md", Status: "modified", Patch: "@@ -1 +1 @@\n-previous\n+updated"},
		{Filename: "src/widgets/panel.go", Status: "modified", Patch: "@@ -8,1 +8,2 @@\n old\n+new-widget-line"},
	}
	next, _ = app.Update(typedKey("2"))
	app = next.(AppModel)
	next, _ = app.Update(typedKey("/"))
	app = next.(AppModel)
	if !app.github.findActive {
		t.Fatal("file fuzzy search not focused")
	}
	for _, r := range "widgets" {
		next, _ = app.Update(typedKey(string(r)))
		app = next.(AppModel)
	}
	if app.github.filterQuery != "widgets" || app.github.paneCount() != 1 {
		t.Fatalf("fuzzy search did not isolate the selected file: query=%q count=%d", app.github.filterQuery, app.github.paneCount())
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	if app.github.findActive {
		t.Fatal("Enter did not commit the filter")
	}
	filtered := strings.Join(app.github.lines(), "\n")
	if !strings.Contains(filtered, "panel.go") || strings.Contains(filtered, "docs/product.md") {
		t.Fatalf("filtered file list shows unrelated paths: %s", filtered)
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	if !app.github.inDiff || app.github.fileIndex != 2 {
		t.Fatalf("filtered selection lost stable original file identity: index=%d", app.github.fileIndex)
	}
	next, _ = app.Update(typedKey("]"))
	app = next.(AppModel)
	if app.github.fileIndex != 2 {
		t.Fatal("adjacent navigation escaped the active file filter")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = next.(AppModel)
	if app.github.inDiff || app.github.selected != 0 {
		t.Fatal("file list did not restore the filtered cursor after leaving the diff")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	app = next.(AppModel)
	if app.github.filterQuery != "" || app.github.paneCount() != 3 {
		t.Fatal("clear-filter shortcut did not restore original files")
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	if app.github.fileIndex != 0 {
		t.Fatal("unfiltered selection does not point at first original file")
	}
	next, _ = app.Update(typedKey("]"))
	app = next.(AppModel)
	if app.github.fileIndex != 1 {
		t.Fatal("next-file shortcut did not advance to the next changed file")
	}
}

func TestGitHubThreadFindPreservesSelectedThreadIdentity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := NewAppModel("https://github.com/another/client/pull/91")
	next, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	app = next.(AppModel)
	app.github.pull = &github.Pull{State: "open", Head: github.Head{SHA: "hash"}, Title: "Review threads"}
	app.github.account = "another-reviewer"
	app.github.loaded["threads"] = true
	app.github.threads = []github.Thread{
		{ID: "thread-one", Path: "src/first.go"},
		{ID: "thread-two", Path: "src/second.go"},
		{ID: "thread-three", Path: "docs/deep-review.md"},
	}
	next, _ = app.Update(typedKey("4"))
	app = next.(AppModel)
	next, _ = app.Update(typedKey("/"))
	app = next.(AppModel)
	for _, r := range "deep" {
		next, _ = app.Update(typedKey(string(r)))
		app = next.(AppModel)
	}
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	next, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = next.(AppModel)
	if !app.github.inThread || app.github.threadIndex != 2 {
		t.Fatalf("thread list selection mapped to the wrong source thread: %d", app.github.threadIndex)
	}
	if content := strings.Join(app.github.lines(), "\n"); !strings.Contains(content, "docs/deep-review.md") {
		t.Fatalf("review thread detail lost its source identity: %s", content)
	}
}

func TestNewFilePatchLineNumbersRemainCommentable(t *testing.T) {
	patch := "@@ -0,0 +1,3 @@\n+package sample\n+func Hello() {}\n+"
	entries := parsePatch(patch)
	if len(entries) < 3 || entries[1].number != 1 || entries[1].side != "RIGHT" || entries[2].number != 2 {
		t.Fatalf("new file hunk doesn't produce valid diff coordinates: %+v", entries)
	}
	patch = "@@ -1,2 +0,0 @@\n-old text\n-other text"
	entries = parsePatch(patch)
	if len(entries) < 3 || entries[1].number != 1 || entries[1].side != "LEFT" || entries[2].number != 2 {
		t.Fatalf("deleted file hunk doesn't produce valid diff coordinates: %+v", entries)
	}
}

func TestCompactGitHubFileListKeepsDistinguishingSuffixes(t *testing.T) {
	model := newGithubModel()
	model.width, model.height = 45, 16
	model.pane = reviewFiles
	model.files = []github.File{
		{Filename: "apps/tui/ui/github_review_actions.go", Status: "modified", Additions: 2},
		{Filename: "apps/tui/ui/github_review_view.go", Status: "modified", Additions: 2},
		{Filename: "apps/tui/ui/github_review_filter.go", Status: "modified", Additions: 2},
	}
	expected := []string{"actions.go", "view.go", "filter.go"}
	seen := map[string]bool{}
	for i, suffix := range expected {
		displayed := model.listRow(i)
		if !strings.Contains(displayed, suffix) {
			t.Errorf("file %d lost its identifying suffix %q: %q", i, suffix, displayed)
		}
		if seen[displayed] {
			t.Errorf("two different files have identical compact labels: %q", displayed)
		}
		seen[displayed] = true
		if width := ansi.StringWidth(displayed); width >= model.width-4 {
			t.Errorf("compact row too wide: %d cells: %q", width, displayed)
		}
	}
}

func TestGitHubExactFilenameOutranksOtherSharedPrefixPaths(t *testing.T) {
	model := newGithubModel()
	model.pane = reviewFiles
	model.files = []github.File{
		{Filename: "apps/tui/ui/github_review_actions.go", Status: "added"},
		{Filename: "apps/tui/ui/github_review_filter.go", Status: "added"},
		{Filename: "apps/tui/ui/github_review.go", Status: "added"},
		{Filename: "other/directory/github_review.go", Status: "added"},
	}
	model.filterQuery = "github_review.go"
	indices := model.visibleIndices()
	if len(indices) != 4 || !((indices[0] == 2 && indices[1] == 3) || (indices[0] == 3 && indices[1] == 2)) {
		t.Fatalf("searching for an exact filename must find its namesakes first: %v", indices)
	}
	model.filterQuery = "other/directory/github_review.go"
	indices = model.visibleIndices()
	if len(indices) != 1 || indices[0] != 3 {
		t.Fatalf("full path should identify one file: %v", indices)
	}
}

func TestGitHubEmptyReviewThreadsAreNotPresentedAsFailedFilter(t *testing.T) {
	model := newGithubModel()
	model.width, model.height = 80, 24
	model.ref = github.Ref{Owner: "independent", Repo: "library", Number: 21}
	model.pull = &github.Pull{Title: "Review conversation", State: "open", Head: github.Head{SHA: "commit"}}
	model.pane = reviewThreads
	model.loaded["threads"] = true
	view := ansi.Strip(model.view(func(string) string { return "4" }))
	if !strings.Contains(view, "No review threads yet.") || strings.Contains(view, "No matching records") {
		t.Fatalf("empty threads should be clearly distinguished from a filtered list: %s", view)
	}
	model.filterQuery = "some file"
	view = ansi.Strip(model.view(func(string) string { return "4" }))
	if !strings.Contains(view, "No results match this filter") {
		t.Fatalf("empty filtered threads should explain why no matches appear: %s", view)
	}
}

func TestGitHubOverviewDoesNotClaimUnloadedReviewCount(t *testing.T) {
	model := newGithubModel()
	model.ref = github.Ref{Owner: "unrelated", Repo: "project", Number: 77}
	model.pull = &github.Pull{Title: "Change", State: "open", Head: github.Head{SHA: "sha"}, ReviewComments: 7}
	model.pane = reviewOverview
	unloaded := strings.Join(model.lines(), "\n")
	if strings.Contains(unloaded, "Reviews: 0") || !strings.Contains(unloaded, "Open Conversation") {
		t.Fatalf("unloaded reviews should not be represented as no reviews: %q", unloaded)
	}
	model.loaded["reviews"] = true
	model.reviews = []github.Review{{ID: 4}, {ID: 9}}
	loaded := strings.Join(model.lines(), "\n")
	if !strings.Contains(loaded, "Reviews: 2") {
		t.Fatalf("loaded reviews count incorrect: %q", loaded)
	}
}
