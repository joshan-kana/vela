package ui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"regexp"
	"strings"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripAnsi(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

// Overlay by terminal display cells, not Unicode runes. Terminal glyphs can
// occupy multiple cells, and ANSI colors must not leak into uncovered text.
func overlayLines(base, overlay string, x, y int) string {
	lines := strings.Split(base, "\n")
	overlayRows := strings.Split(overlay, "\n")
	maxWidth := 0
	for _, line := range lines {
		if width := ansi.StringWidth(line); width > maxWidth {
			maxWidth = width
		}
	}
	if maxWidth == 0 {
		return base
	}
	for row, content := range overlayRows {
		target := y + row
		if target < 0 || target >= len(lines) || x >= maxWidth {
			continue
		}
		left := max(0, x)
		original := lines[target]
		prefix := ansi.Cut(original, 0, left)
		if missing := left - ansi.StringWidth(prefix); missing > 0 {
			prefix += strings.Repeat(" ", missing)
		}
		clipped := ansi.Cut(content, 0, maxWidth-left)
		after := left + ansi.StringWidth(clipped)
		suffix := ansi.Cut(original, after, maxWidth)
		lines[target] = prefix + "\x1b[0m" + clipped + "\x1b[0m" + suffix
	}
	return strings.Join(lines, "\n")
}

// Center a bounded popup over a complete terminal region, including unused
// rows beneath short content. Overlays must not depend on the text height of
// the underlying issue or list.
func centeredOverlay(base, popup string, width, height int) string {
	if width <= 0 || height <= 0 {
		return base
	}
	// A compact terminal has no useful space behind a dialog. Rendering an
	// opaque full-region modal also avoids interleaving its SGR sequences with
	// the issue viewport border and creating broken cells on redraw.
	if width <= 72 && height <= 25 {
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, popup)
	}
	background := lipgloss.NewStyle().Width(width).Height(height).MaxWidth(width).MaxHeight(height).Render(base)
	return overlayLines(background, popup,
		max(0, (width-lipgloss.Width(popup))/2),
		max(0, (height-lipgloss.Height(popup))/2))
}

func truncateCells(text string, width int) string {
	return ansi.Truncate(text, width, "…")
}
