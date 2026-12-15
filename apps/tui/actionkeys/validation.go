package actionkeys

import (
	"fmt"
	"strings"
)

var reservedKeys = []string{"ctrl+c", "ctrl+h", "ctrl+i", "ctrl+j", "ctrl+m"}
var specialKeys = []string{
	"enter", "esc", "backspace", "delete", "up", "down", "left", "right",
	"home", "end", "pgup", "pgdown", "tab", "shift+tab", "ctrl+enter",
}

var singleKeys = func() []string {
	var keys []string
	for key := ' '; key <= '~'; key++ {
		keys = append(keys, string(key))
	}
	return keys
}()

func contains(items []string, item string) bool {
	for _, candidate := range items {
		if item == candidate {
			return true
		}
	}
	return false
}

// ValidKey accepts only terminal keys the application can distinguish.
func ValidKey(key string) bool {
	if contains(reservedKeys, key) {
		return false
	}
	if contains(specialKeys, key) || contains(singleKeys, key) {
		return true
	}
	if strings.HasPrefix(key, "ctrl+") || strings.HasPrefix(key, "alt+") {
		suffix := strings.SplitN(key, "+", 2)[1]
		return len(suffix) == 1 && suffix[0] >= 'a' && suffix[0] <= 'z'
	}
	return false
}

func isModal(scope string) bool {
	switch scope {
	case "dashboard-actions", "comment", "work-type", "link-type", "link-target", "work-entry", "field-picker", "saved", "picker", "calendar":
		return true
	}
	return false
}

func blocksSearchText(action Binding) bool {
	switch action.Scope {
	case "comment", "work-type", "link-type", "link-target", "form", "field-picker", "saved", "picker":
		return true
	}
	return false
}

func allowsSpace(action Binding) bool {
	return action.ID == "field-picker.toggle" || action.ID == "picker.toggle"
}

func conflicts(action, other Binding, modified bool) bool {
	if (isModal(action.Scope) || isModal(other.Scope)) && action.Scope != other.Scope {
		if action.ID != "global.help" && other.ID != "global.help" {
			return false
		}
		if !modified {
			return false
		}
	}
	return action.Scope == other.Scope || action.Scope == "global" || other.Scope == "global" ||
		action.Scope == "navigation" || other.Scope == "navigation"
}

// ValidationRules supplies action metadata to Home Manager's type checker.
// The TUI and schema are always derived from this same action registry.
func ValidationRules() map[string]any {
	definitions := make(map[string]any, len(Bindings))
	for _, action := range Bindings {
		definitions[action.ID] = map[string]any{
			"scope": action.Scope, "defaults": action.Keys,
			"modal": isModal(action.Scope), "blocksSearchText": blocksSearchText(action),
			"allowsSpace": allowsSpace(action),
		}
	}
	return map[string]any{"reserved": reservedKeys, "special": specialKeys, "singleKeys": singleKeys, "actions": definitions}
}

// Validate enforces the same action and focus constraints for runtime edits and
// declarative configuration, using one registry of scopes and default keys.
func Validate(bindings map[string][]string) error {
	known := make(map[string]Binding, len(Bindings))
	for _, item := range Bindings {
		if _, duplicate := known[item.ID]; duplicate {
			return fmt.Errorf("duplicate action %q", item.ID)
		}
		known[item.ID] = item
	}
	for id, keys := range bindings {
		action, ok := known[id]
		if !ok {
			return fmt.Errorf("unknown action %q", id)
		}
		for _, key := range keys {
			if blocksSearchText(action) && len([]rune(key)) == 1 && !(allowsSpace(action) && key == " ") {
				return fmt.Errorf("modal shortcuts must not steal ordinary search text: %q", key)
			}
			if !ValidKey(key) {
				return fmt.Errorf("invalid key %q for %s", key, id)
			}
			for _, other := range Bindings {
				if other.ID == id || !conflicts(action, other, strings.HasPrefix(key, "ctrl+") || strings.HasPrefix(key, "alt+")) {
					continue
				}
				chosen, customized := bindings[other.ID]
				if !customized {
					chosen = other.Keys
				}
				if contains(chosen, key) {
					return fmt.Errorf("%s key %q conflicts with %s", id, key, other.ID)
				}
			}
		}
	}
	return nil
}
