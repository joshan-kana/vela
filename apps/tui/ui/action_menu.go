package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
)

// quickActionMenu owns the visible viewport and the corresponding click rows.
// All issue surfaces use the same layout and selection geometry.
type quickActionMenu struct {
	popup string
	first int
	count int
}

func quickActionPageSize(height int) int {
	// Heading, separators, footer and rounded border with vertical padding.
	return max(1, height-8)
}

func quickActionStart(cursor, scroll, count, height int) int {
	if count == 0 {
		return 0
	}
	visible := min(count, quickActionPageSize(height))
	start := max(0, min(scroll, count-visible))
	if cursor < start {
		return max(0, cursor)
	}
	if cursor >= start+visible {
		return max(0, cursor-visible+1)
	}
	return start
}

func quickActionMove(cursor, delta, count int) int {
	if count == 0 {
		return 0
	}
	return (cursor + delta%count + count) % count
}

func renderQuickActionMenu(actions []config.ActionConfig, cursor, scroll, width, height int, cfg *config.Config, fullView bool) quickActionMenu {
	count := len(actions)
	if fullView {
		count++
	}
	first := quickActionStart(cursor, scroll, count, height)
	end := min(count, first+quickActionPageSize(height))
	boxWidth := min(60, max(24, width-9))
	innerWidth := max(8, boxWidth-4)
	title := "Available actions"
	if count > end-first {
		title += fmt.Sprintf(" · %d–%d of %d", first+1, end, count)
		if ansi.StringWidth(title) > innerWidth {
			title = fmt.Sprintf("Available actions %d–%d/%d", first+1, end, count)
			if ansi.StringWidth(title) > innerWidth {
				title = "Available actions"
			}
		}
	}
	entries := []string{truncateString(title, innerWidth), ""}
	if count == 0 {
		entries = append(entries, "  No configured actions")
	}
	for i := first; i < end; i++ {
		var label string
		if i < len(actions) {
			label = "[" + actions[i].Shortcut + "] " + terminalLine(actions[i].Name)
		} else {
			label = "[" + configuredActionHint(cfg, "detail-actions.fullView") + "] Toggle Full View"
		}
		prefix := "  "
		if i == cursor {
			prefix = "▸ "
		}
		line := truncateString(prefix+label, innerWidth)
		if i == cursor {
			entries = append(entries, StyleSelected.Render(line))
		} else {
			entries = append(entries, line)
		}
	}
	hint := configuredActionHint(cfg, "dashboard-actions.cancel") + " Close"
	for _, extra := range []string{
		configuredActionHint(cfg, "dashboard-actions.open") + " Run",
		configuredActionHint(cfg, "dashboard-actions.previous") + "/" +
			configuredActionHint(cfg, "dashboard-actions.next") + " Move",
	} {
		if ansi.StringWidth(extra+" · "+hint) <= innerWidth {
			hint = extra + " · " + hint
		}
	}
	popup := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Background(lipgloss.Color(ColorSurface)).Padding(1, 2).
		Width(boxWidth).Render(strings.Join(entries, "\n") + "\n\n" + StyleHelp.Render(hint))
	return quickActionMenu{popup: popup, first: first, count: end - first}
}
