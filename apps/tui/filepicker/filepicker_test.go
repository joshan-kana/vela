package filepicker

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type testFileInfo struct {
	name string
	size int64
	mode fs.FileMode
}

func (i testFileInfo) Name() string       { return i.name }
func (i testFileInfo) Size() int64        { return i.size }
func (i testFileInfo) Mode() fs.FileMode  { return i.mode }
func (i testFileInfo) ModTime() time.Time { return time.Time{} }
func (i testFileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i testFileInfo) Sys() any           { return nil }

type testDirEntry struct {
	name string
	info fs.FileInfo
	err  error
}

func (e testDirEntry) Name() string               { return e.name }
func (e testDirEntry) IsDir() bool                { return e.info != nil && e.info.IsDir() }
func (e testDirEntry) Type() fs.FileMode          { return 0 }
func (e testDirEntry) Info() (fs.FileInfo, error) { return e.info, e.err }

func TestSortEntriesDirsFirstAndNameOrder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.txt", "a.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "z-dir"), 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	sortEntries(entries, SortByName, SortAscending)
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	want := []string{"z-dir", "a.txt", "b.txt"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ascending order = %v, want %v", got, want)
		}
	}

	sortEntries(entries, SortByName, SortDescending)
	got = got[:0]
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	want = []string{"z-dir", "b.txt", "a.txt"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("descending order = %v, want %v", got, want)
		}
	}
}

func TestSortEntriesByDatetime(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.txt")
	newPath := filepath.Join(dir, "new.txt")
	for _, path := range []string{oldPath, newPath} {
		if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := time.Unix(1_000, 0)
	newTime := time.Unix(2_000, 0)
	if err := os.Chtimes(oldPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newPath, newTime, newTime); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	sortEntries(entries, SortByDatetime, SortAscending)
	if entries[0].Name() != "old.txt" || entries[1].Name() != "new.txt" {
		t.Fatalf("datetime ascending = %q, %q", entries[0].Name(), entries[1].Name())
	}
	sortEntries(entries, SortByDatetime, SortDescending)
	if entries[0].Name() != "new.txt" || entries[1].Name() != "old.txt" {
		t.Fatalf("datetime descending = %q, %q", entries[0].Name(), entries[1].Name())
	}
}

func TestReadDirFiltersHiddenDotFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("dot-prefix hidden semantics are Unix-specific")
	}
	dir := t.TempDir()
	for _, name := range []string{"visible.txt", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	model := New()
	model.CurrentDirectory = dir
	msg := model.readDir(dir, false)()
	result, ok := msg.(readDirMsg)
	if !ok {
		t.Fatalf("readDir returned %T", msg)
	}
	if len(result.entries) != 1 || result.entries[0].Name() != "visible.txt" {
		t.Fatalf("entries = %v, want only visible.txt", result.entries)
	}

	shown := model.readDir(dir, true)()
	shownResult, ok := shown.(readDirMsg)
	if !ok {
		t.Fatalf("readDir(showHidden) returned %T", shown)
	}
	if len(shownResult.entries) != 2 {
		t.Fatalf("showHidden entries = %d, want 2", len(shownResult.entries))
	}
}

func TestIsHiddenUsesFullPathOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows hidden detection uses file attributes")
	}
	dir := t.TempDir()
	hidden, err := IsHidden(filepath.Join(dir, ".hidden"))
	if err != nil || !hidden {
		t.Fatalf("IsHidden(.hidden full path) = %t, %v; want true, nil", hidden, err)
	}
	visible, err := IsHidden(filepath.Join(dir, "visible"))
	if err != nil || visible {
		t.Fatalf("IsHidden(visible full path) = %t, %v; want false, nil", visible, err)
	}
}

func TestUpdateIgnoresReadDirResultForAnotherDirectory(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	entriesA := []os.DirEntry{testDirEntry{name: "from-a.txt", info: testFileInfo{name: "from-a.txt", mode: 0600}}}
	model := New()
	model.CurrentDirectory = dirB

	model, _ = model.Update(readDirMsg{id: model.id, dir: dirA, entries: entriesA})
	if len(model.files) != 0 {
		t.Fatalf("stale directory result was accepted: %v", model.files)
	}

	model, _ = model.Update(readDirMsg{id: model.id, dir: dirB, entries: nil})
	if len(model.files) != 0 || model.selected != 0 || model.min != 0 || model.max != 0 {
		t.Fatalf("current directory result was not applied cleanly: %+v", model)
	}
}

func TestUpdateClampsSelectionToShorterDirectory(t *testing.T) {
	dir := t.TempDir()
	model := New()
	model.CurrentDirectory = dir
	model.height = 5
	model.files = make([]os.DirEntry, 6)
	for i := range model.files {
		model.files[i] = testDirEntry{name: "file", info: testFileInfo{name: "file", mode: 0600}}
	}
	model.selected, model.min, model.max = 5, 2, 5

	shorter := []os.DirEntry{testDirEntry{name: "one.txt", info: testFileInfo{name: "one.txt", mode: 0600}}}
	model, _ = model.Update(readDirMsg{id: model.id, dir: dir, entries: shorter})
	if model.selected != 0 || model.min > model.selected || model.max < model.selected || model.max >= len(model.files) {
		t.Fatalf("selection window was not clamped: selected=%d min=%d max=%d files=%d", model.selected, model.min, model.max, len(model.files))
	}
}

func TestViewSkipsEntriesWhoseInfoFails(t *testing.T) {
	model := New()
	model.height = 5
	model.ShowPermissions = true
	model.ShowSize = true
	model.files = []os.DirEntry{testDirEntry{name: "gone.txt", err: errors.New("entry removed")}}

	view := model.View()
	if strings.Contains(view, "gone.txt") {
		t.Fatalf("unavailable entry was rendered: %q", view)
	}
}

func TestViewSanitizesEntryNames(t *testing.T) {
	payload := "evil\x1b]52;c;YWJj\a\u202e.txt"
	model := New()
	model.height = 5
	model.files = []os.DirEntry{testDirEntry{name: payload, info: testFileInfo{name: payload, mode: 0600}}}

	view := model.View()
	if strings.Contains(view, "\x1b]52;") || strings.Contains(view, "YWJj\a") || strings.Contains(view, "\u202e") {
		t.Fatalf("file name emitted terminal control sequence: %q", view)
	}
	if !strings.Contains(view, "evil") || !strings.Contains(view, "�") {
		t.Fatalf("sanitized file name lost visible content: %q", view)
	}
}
