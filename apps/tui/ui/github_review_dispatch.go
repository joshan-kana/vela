package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m AppModel) githubActionForKey(raw string) string {
	scopes := []string{m.github.actionScope()}
	if scopes[0] != "github" {
		scopes = append(scopes, "github")
	}
	return m.actionForKey(scopes, raw)
}

func (m *AppModel) updateGitHubKey(msg tea.KeyMsg) tea.Cmd {
	raw := msg.String()
	if raw == "ctrl+c" {
		if err := m.github.saveDraft(); err != nil {
			m.github.err = err
			return nil
		}
		return tea.Quit
	}
	if m.paletteShow && !m.helpShow &&
		m.modifiedHelpHint() != "" && m.actionKeyMatches("global.help", raw) {
		m.helpShow = true
		m.helpScroll = 0
		return nil
	}
	if m.paletteShow && !m.helpShow {
		return m.updatePalette(msg)
	}
	// The outcome acknowledgement must remain reachable from a failed reply
	// composer, without discarding its text. While the outcome is unknown,
	// writing is blocked until the user explicitly inspects GitHub.
	if m.github.uncertain != "" && m.actionKeyMatches("github.verifyOutcome", raw) &&
		m.github.confirm == "" && !m.github.busy {
		next, cmd := m.github.performAction("github.verifyOutcome")
		m.github = next
		return cmd
	}

	if m.helpShow {
		if raw == "esc" || raw == "enter" || m.actionKeyMatches("global.help", raw) {
			m.helpShow = false
			return nil
		}
		msg = m.helpNavigationKey(msg)
		switch msg.String() {
		case "up", "k":
			m.helpScroll = max(0, m.helpScroll-1)
		case "down", "j":
			m.helpScroll = min(max(0, len(m.helpEntries())-1), m.helpScroll+1)
		case "pgup":
			m.helpScroll = max(0, m.helpScroll-max(1, m.height/2))
		case "pgdown":
			m.helpScroll = min(max(0, len(m.helpEntries())-1), m.helpScroll+max(1, m.height/2))
		}
		return nil
	}
	if m.github.composer == reviewNoComposer && m.github.confirm == "" && !m.github.busy && !m.github.findActive {
		if m.github.ref.Number != 0 && m.actionKeyMatches("global.commands", raw) {
			return m.openPalette(paletteCommands)
		}
		if m.actionKeyMatches("global.help", raw) {
			m.helpShow = true
			m.helpScroll = 0
			return nil
		}
		if id := m.githubActionForKey(raw); id != "" &&
			(m.github.ref.Number != 0 || (id == "github.signIn" &&
				(strings.HasPrefix(raw, "ctrl+") || strings.HasPrefix(raw, "alt+")))) {
			next, cmd := m.github.performAction(id)
			m.github = next
			return cmd
		}
		if m.github.ref.Number != 0 {
			// Only navigation remapping is delegated to the existing key
			// translator. Review actions execute directly by semantic ID.
			msg = m.navigationKey(msg)
		}
	} else if strings.HasPrefix(raw, "ctrl+") || strings.HasPrefix(raw, "alt+") {
		// A modified Help binding is available in editors, without stealing
		// ordinary text from the active field.
		if m.actionKeyMatches("global.help", raw) {
			m.helpShow = true
			m.helpScroll = 0
			return nil
		}
	}
	next, cmd := m.github.update(msg)
	m.github = next
	return cmd
}
