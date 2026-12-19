package statefile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWithLockRejectsConcurrentTryAndWaits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "record")
	entered := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- WithLock(path, true, func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered

	if err := WithLock(path, true, func() error { return nil }); !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent try lock error = %v, want ErrBusy", err)
	}

	waited := make(chan error, 1)
	go func() {
		waited <- WithLock(path, false, func() error { return nil })
	}()
	select {
	case err := <-waited:
		t.Fatalf("blocking lock completed while lock held: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first lock error: %v", err)
	}
	select {
	case err := <-waited:
		if err != nil {
			t.Fatalf("blocking lock error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocking lock did not acquire after release")
	}
}

func TestWithLockRefusesNonRegularLockFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record")
	if err := os.Mkdir(path+".lock", 0700); err != nil {
		t.Fatal(err)
	}
	err := WithLock(path, false, func() error { return nil })
	if err == nil || !strings.Contains(err.Error(), "non-regular state lock") {
		t.Fatalf("WithLock error = %v, want non-regular state lock refusal", err)
	}
}

func TestWithLockReleasesAfterActionError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record")
	want := errors.New("action failed")
	if err := WithLock(path, true, func() error { return want }); !errors.Is(err, want) {
		t.Fatalf("WithLock error = %v, want %v", err, want)
	}
	if err := WithLock(path, true, func() error { return nil }); err != nil {
		t.Fatalf("lock remained held after action error: %v", err)
	}
	info, err := os.Stat(path + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("lock file mode = %v, want regular file", info.Mode())
	}
}
