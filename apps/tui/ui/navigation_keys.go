package ui

import tea "github.com/charmbracelet/bubbletea"

// navigationKey adapts only primitive list navigation to child key handlers.
// Modal and text input ownership is checked before applying any remapping.
func (m AppModel) navigationKey(key tea.KeyMsg) tea.KeyMsg {
	if m.state == stateWelcome || m.state == stateForm ||
		m.paletteShow || m.savedShow || m.helpShow || m.searchShow {
		// Forms resolve semantic actions directly, while their editors own
		// ordinary typed characters and per-field navigation.
		return key
	}
	if (m.childOwnsKeyboard() && m.state != stateForm &&
		!(m.state == stateIssues && m.issues.sortMode)) ||
		(m.state == stateDetail && m.detail.mode != modeNormal) ||
		(m.state == stateIssues && m.issues.searchMode) {
		return key
	}
	if m.isAnyInputFocused() && !(m.state == stateIssues && m.issues.sortMode) {
		return key
	}

	context := string(m.state)
	raw := key.String()
	for _, action := range actionBindings {
		if action.scope != "navigation" {
			continue
		}
		for _, assigned := range m.assignedKeys(action) {
			if raw == assigned {
				mapped, _ := canonicalKey(action.keys[0])
				return mapped
			}
		}
	}

	// A remap replaces, rather than merely supplements, a binding. A released
	// default key must not keep triggering the previous action.
	for _, action := range actionBindings {
		if action.scope != context && action.scope != "global" && action.scope != "navigation" {
			continue
		}
		for _, old := range action.keys {
			if old == raw {
				for _, assigned := range m.assignedKeys(action) {
					if assigned == raw {
						return key
					}
				}
				return tea.KeyMsg{Type: tea.KeyNull}
			}
		}
	}
	return key
}

// Full-screen help has no text field. Use the same navigation action registry
// here as in ordinary lists; replaced defaults must not remain active.
func (m AppModel) helpNavigationKey(key tea.KeyMsg) tea.KeyMsg {
	raw := key.String()
	for _, action := range actionBindings {
		if action.scope != "navigation" {
			continue
		}
		for _, assigned := range m.assignedKeys(action) {
			if assigned == raw {
				canonical, ok := canonicalKey(action.keys[0])
				if ok {
					return canonical
				}
			}
		}
	}
	for _, action := range actionBindings {
		if action.scope != "navigation" {
			continue
		}
		for _, former := range action.keys {
			if former == raw {
				return tea.KeyMsg{Type: tea.KeyNull}
			}
		}
	}
	return key
}
