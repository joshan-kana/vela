//go:build !windows
// +build !windows

package filepicker

import (
	"path/filepath"
	"strings"
)

// IsHidden reports whether a file is hidden or not.
func IsHidden(path string) (bool, error) {
	return strings.HasPrefix(filepath.Base(path), "."), nil
}
