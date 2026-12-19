package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/actionkeys"
	"github.com/joshan-kana/vela/apps/tui/config"
)

// Actions define both input routing and visible shortcut descriptions.
type actionBinding struct {
	id          string
	scope       string
	description string
	keys        []string
}

var actionBindings = func() []actionBinding {
	result := make([]actionBinding, 0, len(actionkeys.Bindings))
	for _, binding := range actionkeys.Bindings {
		result = append(result, actionBinding{binding.ID, binding.Scope, binding.Description, binding.Keys})
	}
	return result
}()

func actionDefinition(id string) (actionBinding, bool) {
	for _, item := range actionBindings {
		if item.id == id {
			return item, true
		}
	}
	return actionBinding{}, false
}

func configuredActionKeys(cfg *config.Config, action actionBinding) []string {
	if cfg != nil {
		if keys, ok := cfg.Keybindings[action.id]; ok {
			return keys
		}
	}
	return action.keys
}

func matchesConfiguredAction(cfg *config.Config, id, key string) bool {
	action, ok := actionDefinition(id)
	if !ok {
		return false
	}
	for _, assigned := range configuredActionKeys(cfg, action) {
		if assigned == key {
			return true
		}
	}
	return false
}

func (m AppModel) assignedKeys(action actionBinding) []string {
	return configuredActionKeys(m.cfg, action)
}

func (m AppModel) actionKeyMatches(id, key string) bool {
	action, ok := actionDefinition(id)
	if !ok {
		return false
	}
	for _, assigned := range m.assignedKeys(action) {
		if assigned == key {
			return true
		}
	}
	return false
}

func configuredActionHint(cfg *config.Config, id string) string {
	action, ok := actionDefinition(id)
	if !ok {
		return ""
	}
	keys := configuredActionKeys(cfg, action)
	if len(keys) == 0 {
		return "Unbound"
	}
	return displayKey(keys[0])
}

func (m AppModel) actionHint(id string) string {
	return configuredActionHint(m.cfg, id)
}

// A paired shortcut is displayed only while it is actually assigned.
func (m AppModel) actionHintForKey(id, key string) string {
	action, ok := actionDefinition(id)
	if !ok {
		return ""
	}
	for _, assigned := range m.assignedKeys(action) {
		if assigned == key {
			return displayKey(assigned)
		}
	}
	return ""
}

func (m AppModel) actionHints(id string) string {
	action, ok := actionDefinition(id)
	if !ok {
		return ""
	}
	keys := m.assignedKeys(action)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, displayKey(key))
	}
	return strings.Join(parts, " / ")
}

// Printable Help remains available outside editors. When a text field owns
// the keyboard, advertise and accept only an explicitly modified binding.
func configuredModifiedHelpHint(cfg *config.Config) string {
	action, _ := actionDefinition("global.help")
	for _, key := range configuredActionKeys(cfg, action) {
		if strings.HasPrefix(key, "ctrl+") || strings.HasPrefix(key, "alt+") {
			return displayKey(key)
		}
	}
	return ""
}

func (m AppModel) modifiedHelpHint() string { return configuredModifiedHelpHint(m.cfg) }

func (m AppModel) helpNeedsModifier() bool {
	if m.state == stateGitHub {
		return m.github.composer != reviewNoComposer || m.github.confirm != "" ||
			m.github.findActive || m.github.busy || m.paletteShow
	}
	return m.childOwnsKeyboard() || m.isAnyInputFocused() ||
		m.paletteShow || m.savedShow || m.searchShow
}

func (m AppModel) contextualHelpHint() string {
	if m.helpNeedsModifier() {
		return m.modifiedHelpHint()
	}
	return m.actionHint("global.help")
}

func displayKey(key string) string {
	switch key {
	case " ", "space":
		return "Space"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case "esc":
		return "Esc"
	case "enter":
		return "Enter"
	case "tab":
		return "Tab"
	case "shift+tab":
		return "Shift+Tab"
	}
	if strings.HasPrefix(key, "ctrl+") {
		return "Ctrl+" + strings.ToUpper(strings.TrimPrefix(key, "ctrl+"))
	}
	if strings.HasPrefix(key, "alt+") {
		return "Alt+" + strings.ToUpper(strings.TrimPrefix(key, "alt+"))
	}
	return key
}

func canonicalKey(key string) (tea.KeyMsg, bool) {
	keyTypes := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "esc": tea.KeyEsc, "backspace": tea.KeyBackspace, "delete": tea.KeyDelete,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
		"tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab,
		"ctrl+p": tea.KeyCtrlP, "ctrl+k": tea.KeyCtrlK, "ctrl+b": tea.KeyCtrlB, "ctrl+r": tea.KeyCtrlR,
		"ctrl+f": tea.KeyCtrlF, "ctrl+g": tea.KeyCtrlG, "ctrl+s": tea.KeyCtrlS,
		"ctrl+u": tea.KeyCtrlU, "ctrl+d": tea.KeyCtrlD,
	}
	if kind, ok := keyTypes[key]; ok {
		return tea.KeyMsg{Type: kind}, true
	}
	if len([]rune(key)) == 1 {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}, true
	}
	return tea.KeyMsg{}, false
}

func validateActionBindings(bindings map[string][]string) error {
	return actionkeys.Validate(bindings)
}
