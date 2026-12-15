package ui

import (
	"os"
	"testing"
)

func TestDraftStorageIsPrivateAtomicAndIsolatedByServer(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a, b := "https://one.example.test", "https://two.example.test"
	input := map[string]string{"text": "Unfinished task content"}
	var revision string
	if err := saveDraftVersion(a, "comment", "EX-1", input, &revision); err != nil {
		t.Fatal(err)
	}
	path, err := draftPath(a, "comment", "EX-1")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("draft permissions are %o, expected 0600", info.Mode().Perm())
	}
	dir, err := os.Stat(path[:len(path)-len(info.Name())-1])
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0700 {
		t.Fatalf("draft directory permissions are %o", dir.Mode().Perm())
	}
	var result map[string]string
	exists, err := loadDraft(a, "comment", "EX-1", &result)
	if err != nil || !exists || result["text"] != input["text"] {
		t.Fatalf("draft not recovered: %+v %v", result, err)
	}
	exists, err = loadDraft(b, "comment", "EX-1", &result)
	if err != nil || exists {
		t.Fatal("draft leaked into other YouTrack server")
	}
	if err := deleteDraftVersion(a, "comment", "EX-1", &revision); err != nil {
		t.Fatal(err)
	}
	exists, err = loadDraft(a, "comment", "EX-1", &result)
	if err != nil || exists {
		t.Fatal("discarded draft remained on disk")
	}
}
