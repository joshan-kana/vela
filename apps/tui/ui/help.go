package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"

	"github.com/charmbracelet/lipgloss"
)

type shortcutHelp struct {
	key     string
	meaning string
}

func (m AppModel) helpEntries() []shortcutHelp {
	if m.state == stateWelcome {
		var entries []shortcutHelp
		if hint := m.modifiedHelpHint(); hint != "" {
			entries = append(entries, shortcutHelp{key: hint, meaning: "Contextual help"})
		}
		if m.welcome.selectingServer {
			return append(entries,
				shortcutHelp{key: "↑ / ↓", meaning: "Choose a saved connection"},
				shortcutHelp{key: "Enter", meaning: "Connect or add a server"},
				shortcutHelp{key: "Ctrl+C", meaning: "Quit"},
			)
		}
		entries = append(entries,
			shortcutHelp{key: "Tab / Shift+Tab", meaning: "Switch connection fields"},
			shortcutHelp{key: "Enter", meaning: "Connect to YouTrack"},
		)
		if len(m.welcome.servers) > 0 {
			entries = append(entries, shortcutHelp{key: "Esc", meaning: "Return to saved connections"})
		}
		return append(entries, shortcutHelp{key: "Ctrl+C", meaning: "Quit"})
	}
	entries := make([]shortcutHelp, 0, 26)
	scopes := m.helpScopes()
	for _, scope := range scopes {
		for _, action := range actionBindings {
			if !m.actionAvailable(action.id) {
				continue
			}
			if action.scope == scope {
				if m.state == stateGitHub && action.id == "global.help" && !m.helpNeedsModifier() {
					for _, key := range m.assignedKeys(action) {
						entries = append(entries, shortcutHelp{key: displayKey(key), meaning: action.description})
					}
					continue
				}
				hint := m.actionHints(action.id)
				if action.id == "global.help" && m.helpNeedsModifier() {
					hint = m.modifiedHelpHint()
				}
				if hint != "" && hint != "Unbound" {
					entries = append(entries, shortcutHelp{key: hint, meaning: action.description})
				}
			}
		}
	}
	if m.state == stateGitHub && m.github.composer == reviewNoComposer && m.github.confirm == "" && !m.github.findActive && !m.github.busy {
		entries = append(entries, shortcutHelp{key: "Esc", meaning: "Back"})
	}
	if m.state == stateForm && !m.form.loading && !m.form.projectPickerOpen &&
		!m.form.choiceOpen && !m.form.dateOpen && !m.form.filepickerActive &&
		!m.form.confirmRetry && !m.form.discardPrompt && !m.form.errPopupShow {
		entries = append(entries,
			shortcutHelp{key: "Tab / Shift+Tab", meaning: "Next or previous form field"},
			shortcutHelp{key: "Esc", meaning: "Cancel and preserve or confirm draft"},
		)
	}
	return entries
}

func (m *AppModel) openHelp() {
	m.helpShow = true
	m.helpScroll = 0
	m.helpSearching = false
	m.helpFilter = textinput.New()
	m.helpFilter.Prompt = "/ "
	m.helpFilter.Placeholder = "Filter shortcuts..."
}

func (m AppModel) filteredHelpEntries() []shortcutHelp {
	entries := m.helpEntries()
	query := strings.ToLower(strings.TrimSpace(m.helpFilter.Value()))
	if query == "" {
		return entries
	}
	filtered := make([]shortcutHelp, 0, len(entries))
	for _, entry := range entries {
		if strings.Contains(strings.ToLower(entry.key+" "+entry.meaning), query) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

type helpLine struct {
	text  string
	entry int
}

// Never truncate an assigned binding. Split long binding groups across
// physical rows, and shorten only the explanatory description.
func helpBindingLines(entry shortcutHelp, width int) []string {
	aliases := strings.Split(entry.key, " / ")
	rows := []string{}
	current := ""
	for _, alias := range aliases {
		candidate := alias
		if current != "" {
			candidate = current + " / " + alias
		}
		if current != "" && lipgloss.Width(candidate) > width {
			rows = append(rows, current)
			current = alias
		} else {
			current = candidate
		}
	}
	if current != "" {
		rows = append(rows, current)
	}
	if len(rows) == 0 {
		return []string{truncateCells(entry.meaning, width)}
	}
	last := len(rows) - 1
	free := width - lipgloss.Width(rows[last]) - 2
	if free >= 10 {
		rows[last] += "  " + truncateCells(entry.meaning, free)
	} else {
		rows = append(rows, truncateCells("  "+entry.meaning, width))
	}
	return rows
}

func (m AppModel) helpRows() []helpLine {
	width := max(8, min(74, max(22, m.width-10))-5)
	entries := m.filteredHelpEntries()
	var rows []helpLine
	for index, entry := range entries {
		for _, line := range helpBindingLines(entry, width) {
			rows = append(rows, helpLine{text: line, entry: index})
		}
	}
	return rows
}

func (m AppModel) helpVisibleRows() int {
	if min(74, max(22, m.width-10)) < 54 {
		return max(1, m.height-11)
	}
	return max(1, m.height-12)
}

func (m AppModel) helpScrollMax() int {
	return max(0, len(m.helpRows())-m.helpVisibleRows())
}

func (m AppModel) renderHelpPopup() string {
	width := min(74, max(22, m.width-10))
	entries := m.filteredHelpEntries()
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorViolet)).Render("Keyboard shortcuts · " + string(m.state)),
		"",
	}
	if m.helpSearching {
		m.helpFilter.Width = max(8, width-6)
		lines = append(lines, m.helpFilter.View(), "")
	} else if m.helpFilter.Value() != "" {
		lines = append(lines, "Filter: "+m.helpFilter.Value()+" · / Edit", "")
	} else {
		lines = append(lines, StyleSubtext.Render("/ Filter shortcuts"), "")
	}

	rows := m.helpRows()
	first := min(max(0, m.helpScroll), m.helpScrollMax())
	end := min(len(rows), first+m.helpVisibleRows())
	for _, line := range rows[first:end] {
		lines = append(lines, line.text)
	}
	if len(entries) == 0 {
		lines = append(lines, StyleSubtext.Render("No matching shortcuts"))
	} else if len(rows) > end || first > 0 {
		lines = append(lines, StyleSubtext.Render(fmt.Sprintf("%d–%d of %d shortcuts",
			rows[first].entry+1, rows[end-1].entry+1, len(entries))))
	}

	closeKey := m.contextualHelpHint()
	footer := "↑↓ Scroll · / Filter · Esc Close"
	if closeKey != "" {
		footer += " · " + closeKey + " Close"
	}
	if m.helpSearching {
		footer = "↑↓ / Ctrl+P,N Scroll · Esc Return to list"
		if key := m.modifiedHelpHint(); key != "" {
			footer += " · " + key + " Close"
		}
	}
	if width < 54 {
		footer = "Esc Back"
		if closeKey != "" {
			footer += " · " + closeKey + " Close"
		}
		if m.helpSearching {
			footer = "Esc List"
			if key := m.modifiedHelpHint(); key != "" {
				footer += " · " + key + " Close"
			}
		}
	}
	lines = append(lines, "", StyleHelp.Render(footer))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(ColorViolet)).Background(lipgloss.Color(ColorSurface)).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}
