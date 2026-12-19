package ui

import "os/exec"

// Browser requests run as asynchronous Bubble Tea commands. Check the
// opener's exit status rather than reporting success as soon as it starts.
func runBrowserCommand(binary string, args ...string) error {
	return exec.Command(binary, args...).Run()
}
