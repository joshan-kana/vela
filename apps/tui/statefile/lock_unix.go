//go:build darwin || linux || freebsd || netbsd || openbsd

package statefile

import (
	"errors"
	"os"
	"syscall"
)

func lockFile(file *os.File, try bool) error {
	flags := syscall.LOCK_EX
	if try {
		flags |= syscall.LOCK_NB
	}
	err := syscall.Flock(int(file.Fd()), flags)
	if try && (errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)) {
		return ErrBusy
	}
	return err
}
func unlockFile(file *os.File) { _ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN) }
