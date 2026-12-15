package config

import (
	"fmt"

	"github.com/joshan-kana/vela/apps/tui/actionkeys"
)

const (
	ActionComment     = "comment"
	ActionAssign      = "assign"
	ActionUpdateField = "update_field"
	ActionUpdateBoard = "update_board"
)

func ActionCommandTypes() []string {
	return []string{ActionComment, ActionAssign, ActionUpdateField, ActionUpdateBoard}
}

// ActionCommandRequirements also feeds the generated Nix schema.
// Empty assignment and board values are deliberate clearing operations.
func ActionCommandRequirements() map[string][]string {
	return map[string][]string{
		ActionComment:     {"value"},
		ActionUpdateField: {"field"},
	}
}

func ValidActionCommandType(t string) bool {
	for _, valid := range ActionCommandTypes() {
		if t == valid {
			return true
		}
	}
	return false
}

func ValidateActionCommand(command ActionCommand) error {
	if !ValidActionCommandType(command.Type) {
		return fmt.Errorf("unsupported command type %q", command.Type)
	}
	for _, required := range ActionCommandRequirements()[command.Type] {
		var value string
		switch required {
		case "field":
			value = command.Field
		case "value":
			value = command.Value
		}
		if value == "" {
			return fmt.Errorf("%s command requires a nonempty %s", command.Type, required)
		}
	}
	return nil
}

func ValidateActionCommands(action ActionConfig) error {
	if len(action.Commands) == 0 {
		return fmt.Errorf("quick action %q has no commands", action.Name)
	}
	for i, command := range action.Commands {
		if err := ValidateActionCommand(command); err != nil {
			return fmt.Errorf("quick action %q has invalid command %d: %w", action.Name, i+1, err)
		}
	}
	return nil
}

// A shortcut must be directly typeable in all three quick-action menus.
// Navigation, closing, Help and Full View own their reserved keys.
func QuickActionShortcutKeys() []string {
	var result []string
	for key := '!'; key <= '~'; key++ {
		switch key {
		case 'f', 'F', 'j', 'k', '?':
			continue
		}
		result = append(result, string(key))
	}
	return result
}

func ValidQuickActionShortcut(key string) bool {
	for _, allowed := range QuickActionShortcutKeys() {
		if key == allowed {
			return true
		}
	}
	return false
}

func ValidateActions(actions ActionsMap) error {
	for project, configured := range actions {
		seen := make(map[string]bool, len(configured))
		for _, action := range configured {
			if !ValidQuickActionShortcut(action.Shortcut) {
				return fmt.Errorf("quick action %q in %s has unusable shortcut %q", action.Name, project, action.Shortcut)
			}
			if seen[action.Shortcut] {
				return fmt.Errorf("duplicate quick action shortcut %q in %s", action.Shortcut, project)
			}
			seen[action.Shortcut] = true
			if err := ValidateActionCommands(action); err != nil {
				return fmt.Errorf("%s: %w", project, err)
			}
		}
	}
	return nil
}

// ValidateActionBindings checks the effective input map, including custom
// action shortcuts that execute writes inside the quick-action menu.
func ValidateActionBindings(actions ActionsMap, bindings map[string][]string) error {
	if err := actionkeys.Validate(bindings); err != nil {
		return err
	}
	if err := ValidateActions(actions); err != nil {
		return err
	}
	return ValidateActionShortcutConflicts(actions, bindings)
}

// ValidateActionShortcutConflicts independently guards write dispatch even
// when the caller has not loaded a validated configuration.
func ValidateActionShortcutConflicts(actions ActionsMap, bindings map[string][]string) error {
	for project, configured := range actions {
		for _, action := range configured {
			for _, binding := range actionkeys.Bindings {
				if binding.Scope != "dashboard-actions" && binding.ID != "global.help" {
					continue
				}
				keys, overridden := bindings[binding.ID]
				if !overridden {
					keys = binding.Keys
				}
				for _, key := range keys {
					if key == action.Shortcut {
						return fmt.Errorf("quick action %q in %s shortcut %q conflicts with %s",
							action.Name, project, key, binding.ID)
					}
				}
			}
		}
	}
	return nil
}
