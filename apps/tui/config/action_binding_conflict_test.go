package config

import (
	"strings"
	"testing"
)

func TestQuickActionShortcutsAndActiveMenuBindingsCannotConflict(t *testing.T) {
	actions := ActionsMap{"EX": {{
		Name:     "Assign",
		Shortcut: "x",
		Commands: []ActionCommand{{Type: ActionComment, Value: "example"}},
	}}}
	for _, tc := range []struct {
		name     string
		keys     map[string][]string
		conflict string
	}{
		{"defaults", nil, ""},
		{"different menu binding", map[string][]string{"dashboard-actions.open": {"ctrl+e"}}, ""},
		{"run selected", map[string][]string{"dashboard-actions.open": {"x"}}, "dashboard-actions.open"},
		{"close", map[string][]string{"dashboard-actions.cancel": {"x"}}, "dashboard-actions.cancel"},
		{"move", map[string][]string{"dashboard-actions.next": {"x"}}, "dashboard-actions.next"},
		{"help", map[string][]string{"global.help": {"x"}}, "global.help"},
		{"removed menu binding", map[string][]string{"dashboard-actions.open": {}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateActionBindings(actions, tc.keys)
			if tc.conflict == "" && err != nil {
				t.Fatalf("valid combined mapping rejected: %v", err)
			}
			if tc.conflict != "" && (err == nil || !strings.Contains(err.Error(), tc.conflict)) {
				t.Fatalf("ambiguous mapping was not rejected for %s: %v", tc.conflict, err)
			}
		})
	}
}

func TestMergedManagedAndLocalShortcutConflictsAreRejected(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Actions = ActionsMap{"EX": {{
		Name:     "Assign",
		Shortcut: "x",
		Commands: []ActionCommand{{Type: ActionComment, Value: "example"}},
	}}}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	writeManaged(t, "{\"keybindings\":{\"dashboard-actions.open\":[\"x\"]}}")
	if _, err := LoadConfig(); err == nil || !strings.Contains(err.Error(), "dashboard-actions.open") {
		t.Fatalf("cross-file shortcut collision was accepted: %v", err)
	}
	writeManaged(t, "{\"keybindings\":{\"dashboard-actions.open\":[\"ctrl+e\"]}}")
	if _, err := LoadConfig(); err != nil {
		t.Fatalf("valid replacement shortcut was rejected: %v", err)
	}
}
