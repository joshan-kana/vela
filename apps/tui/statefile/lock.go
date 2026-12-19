package statefile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrBusy = errors.New("another terminal is already updating this record")

var processLocks sync.Map

// WithLock coordinates independent terminal processes and goroutines. The
// permanent lock file is never unlinked: removing it would split ownership
// between processes locking different inodes.
func WithLock(path string, try bool, action func() error) error {
	value, _ := processLocks.LoadOrStore(path, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	if try {
		if !mu.TryLock() {
			return ErrBusy
		}
	} else {
		mu.Lock()
	}
	defer mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	lockPath := path + ".lock"
	if info, err := os.Lstat(lockPath); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular state lock %q", lockPath)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	file, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := lockFile(file, try); err != nil {
		return err
	}
	defer unlockFile(file)
	return action()
}
