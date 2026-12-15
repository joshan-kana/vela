package config

import (
	"strings"
	"testing"
)

func TestDeclarativeActionSettingsShareRuntimeContract(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, test := range []struct {
		name     string
		document string
		valid    bool
	}{
		{name: "board update with values", document: `{"actions":{"EX":[{"name":"Move to sprint","shortcut":"b","commands":[{"type":"update_board","values":["Sprint A"]}]}]}}`, valid: true},
		{name: "clear board using omitted value", document: `{"actions":{"EX":[{"name":"Clear sprint","shortcut":"b","commands":[{"type":"update_board"}]}]}}`, valid: true},
		{name: "state update", document: `{"actions":{"EX":[{"name":"Resolve","shortcut":"r","commands":[{"type":"update_field","field":"State","value":"Done"}]}]}}`, valid: true},
		{name: "unknown command type", document: `{"actions":{"EX":[{"name":"Resolve","shortcut":"r","commands":[{"type":"field","field":"State","value":"Done"}]}]}}`},
		{name: "noncanonical command type", document: `{"actions":{"EX":[{"name":"Resolve","shortcut":"r","commands":[{"type":"UPDATE_FIELD","field":"State","value":"Done"}]}]}}`},
		{name: "empty comment", document: `{"actions":{"EX":[{"name":"Blank comment","shortcut":"b","commands":[{"type":"comment"}]}]}}`},
		{name: "missing custom field", document: `{"actions":{"EX":[{"name":"Broken field","shortcut":"b","commands":[{"type":"update_field","value":"Done"}]}]}}`},
		{name: "empty commands", document: `{"actions":{"EX":[{"name":"Empty","shortcut":"b","commands":[]}]}}`},
		{name: "reserved shortcut", document: `{"actions":{"EX":[{"name":"Unreachable","shortcut":"esc","commands":[{"type":"comment","value":"Hello"}]}]}}`},
		{name: "full view shortcut conflict", document: `{"actions":{"EX":[{"name":"Unreachable","shortcut":"f","commands":[{"type":"comment","value":"Hello"}]}]}}`},
		{name: "navigation shortcut conflict", document: `{"actions":{"EX":[{"name":"Unreachable","shortcut":"j","commands":[{"type":"comment","value":"Hello"}]}]}}`},
		{name: "duplicate shortcuts", document: `{"actions":{"EX":[{"name":"First","shortcut":"x","commands":[{"type":"comment","value":"A"}]},{"name":"Second","shortcut":"x","commands":[{"type":"comment","value":"B"}]}]}}`},
		{name: "clear assignment and board", document: `{"actions":{"EX":[{"name":"Clear","shortcut":"x","commands":[{"type":"assign"},{"type":"update_board"}]}]}}`, valid: true},
		{name: "clear field value", document: `{"actions":{"EX":[{"name":"Clear field","shortcut":"x","commands":[{"type":"update_field","field":"Tag"}]}]}}`, valid: true},
		{name: "unknown action binding", document: `{"keybindings":{"not.a.real.action":["ctrl+z"]}}`},
		{name: "invalid shortcut", document: `{"keybindings":{"detail.comment":["ctrl+c"]}}`},
		{name: "shortcut collision", document: `{"keybindings":{"detail.comment":["e"]}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			writeManaged(t, test.document)
			cfg, err := LoadConfig()
			if test.valid {
				if err != nil || cfg == nil {
					t.Fatalf("valid managed config was rejected: %v", err)
				}
				if len(cfg.Actions["EX"]) != 1 {
					t.Fatal("valid managed action was not loaded")
				}
			} else if err == nil {
				t.Fatal("invalid managed config was accepted")
			}
		})
	}
}

func TestReadKeybindingsRejectsSameInvalidManagedBindingsAsStartup(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := LoadConfig(); err != nil {
		t.Fatal(err)
	}
	writeManaged(t, `{"keybindings":{"detail.comment":["e"]}}`)
	if _, err := ReadKeybindings(); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("reload did not reject shortcut collision: %v", err)
	}
}

func TestMutableQuickActionsUseTheSameValidation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Actions = ActionsMap{"default": {{Name: "Blank", Shortcut: "b", Commands: []ActionCommand{{Type: "comment"}}}}}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(); err == nil || !strings.Contains(err.Error(), "nonempty value") {
		t.Fatalf("mutable action bypassed shared validation: %v", err)
	}
}
