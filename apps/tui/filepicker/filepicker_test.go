package filepicker

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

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
