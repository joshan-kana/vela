//go:build windows

package ui

// Windows has no portable directory fsync equivalent for Go's directory
// handles; individual draft files are synced before atomic replacement.
func syncDraftDirectory(string) error { return nil }
