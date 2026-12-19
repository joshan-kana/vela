package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestAttachmentCacheSeparatesAccountsIssuesAndMatchingFilenames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := ytcli.Attachment{ID: "file-one", Name: "../image.png", URL: "https://example.test/files/one"}
	b := ytcli.Attachment{ID: "file-two", Name: "image.png", URL: "https://example.test/files/two"}
	first, err := attachmentCachePath("https://one.test", "DEMO-5", a)
	if err != nil {
		t.Fatal(err)
	}
	otherAttachment, err := attachmentCachePath("https://one.test", "DEMO-5", b)
	if err != nil {
		t.Fatal(err)
	}
	otherServer, err := attachmentCachePath("https://two.test", "DEMO-5", a)
	if err != nil {
		t.Fatal(err)
	}
	otherIssue, err := attachmentCachePath("https://one.test", "DEMO-6", a)
	if err != nil {
		t.Fatal(err)
	}
	if first == otherAttachment || first == otherServer || first == otherIssue {
		t.Fatal("distinct attachments share a cache path")
	}
	if !strings.HasSuffix(first, "-image.png") || strings.Contains(first, "..") {
		t.Fatalf("attachment filename was not safely isolated: %q", first)
	}
	if info, err := os.Stat(filepath.Dir(first)); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("attachment cache directory is not private: %v, %v", info, err)
	}
	if firstAgain, err := attachmentCachePath("https://one.test", "DEMO-5", a); err != nil || firstAgain != first {
		t.Fatalf("same attachment did not keep its cache identity: %s, %v", firstAgain, err)
	}
}

func TestAttachmentCachePrunesOnlyExpiredOwnedEntries(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first, err := attachmentCachePath("https://one.test", "DEMO-1",
		ytcli.Attachment{ID: "one", Name: "a.png", URL: "https://one.test/a"})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(first)
	other := filepath.Join(dir, "keep-me")
	if err := os.WriteFile(first, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("retain"), 0600); err != nil {
		t.Fatal(err)
	}
	older := time.Now().Add(-40 * 24 * time.Hour)
	for _, file := range []string{first, other} {
		if err := os.Chtimes(file, older, older); err != nil {
			t.Fatal(err)
		}
	}
	pruneAttachmentCache(dir)
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("expired generated cache entry was retained")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("unrelated data was removed from the cache directory")
	}
}
