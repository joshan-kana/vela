package ytcli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAttachmentRefreshReplacesSymlinkNotItsTarget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("missing same-origin authorization")
		}
		_, _ = w.Write([]byte("new attachment"))
	}))
	defer server.Close()

	dir := t.TempDir()
	victim := filepath.Join(dir, "untouched")
	if err := os.WriteFile(victim, []byte("old private content"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "attachment.png")
	if err := os.Symlink(victim, out); err != nil {
		t.Fatal(err)
	}
	c := &Client{baseURL: server.URL, token: "token"}
	if err := c.DownloadAttachment(server.URL+"/attachment", out); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "old private content" {
		t.Fatal("download followed destination symlink and modified existing data")
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "new attachment" {
		t.Fatalf("download did not install new content: %q, %v", data, err)
	}
	if info, err := os.Lstat(out); err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatal("downloaded attachment permissions or type are unsafe")
	}
}

func TestPartialAttachmentDownloadPreservesPriorContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "128")
		_, _ = w.Write([]byte("broken"))
	}))
	defer server.Close()
	dir := t.TempDir()
	out := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(out, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	c := &Client{baseURL: server.URL, token: "token"}
	if err := c.DownloadAttachment(server.URL+"/file", out); err == nil {
		t.Fatal("partial download was treated as success")
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "existing" {
		t.Fatalf("previous content lost on network failure: %q, %v", data, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("incomplete download file remained after failure: %+v %v", entries, err)
	}
}
