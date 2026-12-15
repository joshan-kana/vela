package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

const attachmentCacheLifetime = 30 * 24 * time.Hour

// attachmentCachePath isolates downloads by account, issue, attachment ID
// and source URL. Duplicate filenames and changed attachment content cannot
// accidentally reuse another attachment's cached file.
func attachmentCachePath(server, issue string, attachment ytcli.Attachment) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	parent := filepath.Join(cache, "vela-tui")
	root := filepath.Join(parent, "attachments")
	for _, dir := range []string{parent, root} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		stat, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if stat.Mode()&os.ModeSymlink != 0 || !stat.IsDir() {
			return "", fmt.Errorf("unsafe attachment cache directory %q", dir)
		}
		if err := os.Chmod(dir, 0700); err != nil {
			return "", err
		}
	}

	key := strings.Join([]string{server, issue, attachment.ID, attachment.URL, attachment.Name}, "\x00")
	sum := sha256.Sum256([]byte(key))
	name := "attachment-" + hex.EncodeToString(sum[:16]) + "-" + safeAttachmentFilename(attachment.Name)
	return filepath.Join(root, name), nil
}

// Remove only old files created by this cache, never other files belonging
// to the user or another application.
func pruneAttachmentCache(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-attachmentCacheLifetime)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "attachment-") ||
			entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(root, entry.Name()))
		}
	}
}
