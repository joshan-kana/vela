package ui

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joshan-kana/vela/apps/tui/statefile"
)

const maxDraftSize = 128 << 20

func draftPath(server, kind, target string) (string, error) {
	if normalizeURL(server) == "" || kind == "" || target == "" {
		return "", errors.New("incomplete draft identity")
	}
	base, err := stateDirectory()
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(normalizeURL(server) + "\x00" + kind + "\x00" + target))
	return filepath.Join(base, "drafts", fmt.Sprintf("%x.json", key)), nil
}

func fileDigest(content []byte) [32]byte { return sha256.Sum256(content) }

// Each successful save changes the byte-level revision even when the user
// content is identical. This defeats the stale-read A->B->A (ABA) case.
func marshalDraft(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(data) < 2 || data[0] != '{' || data[len(data)-1] != '}' {
		return nil, errors.New("draft record must be a JSON object")
	}
	id, err := newWriteID()
	if err != nil {
		return nil, err
	}
	marker, err := json.Marshal(id)
	if err != nil {
		return nil, err
	}
	if len(data) == 2 {
		return append(append([]byte("{\"_state_nonce\":"), marker...), '}'), nil
	}
	result := append([]byte(nil), data[:len(data)-1]...)
	result = append(result, []byte(",\"_state_nonce\":")...)
	result = append(result, marker...)
	return append(result, '}'), nil
}

// A missing file is a real observed version. Never treat a file created
// later by another process as a safe first write.
func readDraftData(path string) ([]byte, bool, error) {
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(content) > maxDraftSize {
		return nil, true, errors.New("saved draft exceeds maximum supported size")
	}
	return content, true, nil
}

func loadDraft(server, kind, target string, destination any) (bool, error) {
	exists, _, err := loadDraftVersion(server, kind, target, destination)
	return exists, err
}

func loadDraftVersion(server, kind, target string, destination any) (bool, string, error) {
	path, err := draftPath(server, kind, target)
	if err != nil {
		return false, "", err
	}
	var exists bool
	var revision string
	err = statefile.WithLock(path, false, func() error {
		data, found, err := readDraftData(path)
		if err != nil {
			return err
		}
		if found {
			if err := json.Unmarshal(data, destination); err != nil {
				return fmt.Errorf("cannot recover existing draft: %w", err)
			}
		}
		exists = found
		if found {
			revision = fmt.Sprintf("%x", fileDigest(data))
		}
		return nil
	})
	return exists, revision, err
}

func writeDraftData(path string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".draft-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err = file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = os.Rename(file.Name(), path); err != nil {
		return err
	}
	// Durability of the directory entry is supported on Unix. Windows
	// persists the file data but does not permit syncing directory handles.
	return syncDraftDirectory(filepath.Dir(path))
}

func saveDraftVersion(server, kind, target string, value any, revision *string) error {
	path, err := draftPath(server, kind, target)
	if err != nil {
		return err
	}
	data, err := marshalDraft(value)
	if err != nil {
		return err
	}
	if len(data) > maxDraftSize {
		return errors.New("draft exceeds maximum supported size")
	}
	return statefile.WithLock(path, false, func() error {
		current, _, err := readDraftData(path)
		if err != nil {
			return err
		}
		if revision == nil {
			return errors.New("saving a draft requires the caller's observed revision")
		}
		expected := *revision
		if expected != "" && expected != fmt.Sprintf("%x", fileDigest(current)) ||
			expected == "" && current != nil {
			return errors.New("saved state changed in another terminal; reopen it before saving")
		}
		if err := writeDraftData(path, data); err != nil {
			return err
		}
		*revision = fmt.Sprintf("%x", fileDigest(data))
		return nil
	})
}

func saveDraftOnlyIfAbsent(server, kind, target string, value any) error {
	path, err := draftPath(server, kind, target)
	if err != nil {
		return err
	}
	data, err := marshalDraft(value)
	if err != nil {
		return err
	}
	if len(data) > maxDraftSize {
		return errors.New("draft exceeds maximum supported size")
	}
	return statefile.WithLock(path, false, func() error {
		_, exists, err := readDraftData(path)
		if err != nil {
			return err
		}
		if exists {
			return errors.New("another unconfirmed operation already exists for this account and issue")
		}
		if err := writeDraftData(path, data); err != nil {
			return err
		}
		return nil
	})
}

func deleteDraftVersion(server, kind, target string, revision *string) error {
	path, err := draftPath(server, kind, target)
	if err != nil {
		return err
	}
	return statefile.WithLock(path, false, func() error {
		current, exists, err := readDraftData(path)
		if err != nil {
			return err
		}
		if revision == nil {
			return errors.New("clearing a draft requires the caller's observed revision")
		}
		expected := *revision
		if expected != "" && expected != fmt.Sprintf("%x", fileDigest(current)) ||
			expected == "" && exists {
			return errors.New("saved state changed in another terminal; reopen it before clearing")
		}
		if exists {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		*revision = ""
		return nil
	})
}

// A write identity distinguishes two executions with exactly the same user
// input. Recovery must never accept a decision for a different execution.
func newWriteID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("cannot create write identity: %w", err)
	}
	return hex.EncodeToString(id[:]), nil
}

// deleteDraftMatchingAttempt only clears the execution the caller inspected
// or sent. The identity comparison and deletion share the filesystem lock.
func deleteDraftMatchingAttempt(server, kind, target, expected string) error {
	path, err := draftPath(server, kind, target)
	if err != nil {
		return err
	}
	return statefile.WithLock(path, false, func() error {
		data, exists, err := readDraftData(path)
		if err != nil {
			return err
		}
		if !exists {
			return nil
		}
		var marker struct {
			AttemptID string `json:"attempt_id"`
		}
		if err := json.Unmarshal(data, &marker); err != nil {
			return err
		}
		if marker.AttemptID != expected {
			return errors.New("operation changed in another terminal; inspect the current recovery marker")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		return nil
	})
}
