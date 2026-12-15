package ui

import (
	"os"
	"strings"

	"github.com/charmbracelet/glamour"
)

// markdownStyle selects a stable renderer without querying the terminal's
// background while Bubble Tea owns its input stream. Terminal color queries
// can otherwise arrive as keyboard input during a redraw or resize.
func markdownStyle() glamour.TermRendererOption {
	style := strings.ToLower(strings.TrimSpace(os.Getenv("GLAMOUR_STYLE")))
	switch style {
	case "light":
		return glamour.WithStandardStyle("light")
	case "notty", "ascii":
		return glamour.WithStandardStyle(style)
	default:
		return glamour.WithStandardStyle("dark")
	}
}
