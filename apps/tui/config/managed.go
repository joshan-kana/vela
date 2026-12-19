package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joshan-kana/vela/apps/tui/actionkeys"
)

// ManagedPath identifies the optional declarative preferences file. It is
// separate from writable config.json and must never hold credentials.
func ManagedPath() (string, error) {
	path, err := ConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "managed.json"), nil
}

func readManagedSettings() (map[string]json.RawMessage, error) {
	path, err := ManagedPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseManagedSettings(data)
}

func parseManagedSettings(data []byte) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("invalid managed configuration: %w", err)
	}
	if fields == nil {
		return nil, fmt.Errorf("managed configuration must be a JSON object")
	}
	schemaJSON, err := SettingsSchema()
	if err != nil {
		return nil, err
	}
	var schema settingsSchemaNode
	if err := json.Unmarshal(schemaJSON, &schema); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var values any
	if err := decoder.Decode(&values); err != nil {
		return nil, err
	}
	if err := validateSettingsNode(schema, values, "settings"); err != nil {
		return nil, err
	}
	if raw, ok := fields["keybindings"]; ok {
		var bindings map[string][]string
		if err := json.Unmarshal(raw, &bindings); err != nil {
			return nil, err
		}
		if err := actionkeys.Validate(bindings); err != nil {
			return nil, fmt.Errorf("invalid managed keybindings: %w", err)
		}
	}
	if raw, exists := fields["actions"]; exists {
		var actions ActionsMap
		if err := json.Unmarshal(raw, &actions); err != nil {
			return nil, err
		}
		if err := ValidateActions(actions); err != nil {
			return nil, fmt.Errorf("invalid managed actions: %w", err)
		}
	}
	return fields, nil
}

func applyManagedSettings(cfg *Config) error {
	managed, err := readManagedSettings()
	if err != nil || len(managed) == 0 {
		return err
	}
	local, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(local, &fields); err != nil {
		return err
	}
	for name, value := range managed {
		fields[name] = value
	}
	merged, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	// Decode with strict nested fields: the same Go model owns the JSON
	// formats accepted by both the application and the generated Nix options.
	decoder := json.NewDecoder(bytes.NewReader(merged))
	decoder.DisallowUnknownFields()
	var effective Config
	if err := decoder.Decode(&effective); err != nil {
		return fmt.Errorf("invalid managed preferences: %w", err)
	}
	var effectiveFields map[string]json.RawMessage
	if err := json.Unmarshal(merged, &effectiveFields); err != nil {
		return err
	}
	effective.fileBaseline = cfg.fileBaseline
	effective.managedFields = make(map[string]json.RawMessage, len(managed))
	for name := range managed {
		effective.managedFields[name] = effectiveFields[name]
	}
	*cfg = effective
	return nil
}

// ParseEffectiveKeybindings resolves the same file precedence as LoadConfig,
// without mutating user preferences or any application state.
func ParseEffectiveKeybindings(userData, managedData []byte) (map[string][]string, error) {
	keys, err := ParseKeybindings(userData)
	if err != nil || managedData == nil {
		return keys, err
	}
	managed, err := parseManagedSettings(managedData)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(managedData))
	decoder.DisallowUnknownFields()
	var typed Config
	if err := decoder.Decode(&typed); err != nil {
		return nil, fmt.Errorf("invalid managed preferences: %w", err)
	}
	if raw, exists := managed["keybindings"]; exists {
		var declarative map[string][]string
		if err := json.Unmarshal(raw, &declarative); err != nil {
			return nil, fmt.Errorf("invalid managed keybindings: %w", err)
		}
		keys = declarative
	}
	return keys, nil
}

// AdoptReloadedKeybindings also updates the declarative ownership snapshot.
// Preference saves remain possible after Nix replaces or removes managed.json.
func (cfg *Config) AdoptReloadedKeybindings(keys map[string][]string) error {
	managed, err := readManagedSettings()
	if err != nil {
		return err
	}
	if _, exists := managed["keybindings"]; exists {
		encoded, err := json.Marshal(keys)
		if err != nil {
			return err
		}
		if cfg.managedFields == nil {
			cfg.managedFields = make(map[string]json.RawMessage)
		}
		cfg.managedFields["keybindings"] = encoded
	} else {
		delete(cfg.managedFields, "keybindings")
	}
	cfg.Keybindings = keys
	return nil
}
