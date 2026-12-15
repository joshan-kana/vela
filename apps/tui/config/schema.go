package config

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/joshan-kana/vela/apps/tui/actionkeys"
)

// SettingsSchema describes the declarative preferences directly from the Go
// configuration fields. Credentials and mutable session choices have no
// nix:"setting" tag and cannot enter a generated Nix store file.
func SettingsSchema() ([]byte, error) {
	properties := make(map[string]any)
	configType := reflect.TypeFor[Config]()
	for i := range configType.NumField() {
		field := configType.Field(i)
		if field.Tag.Get("nix") != "setting" {
			continue
		}
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "" || name == "-" {
			return nil, fmt.Errorf("managed setting %s needs a JSON name", field.Name)
		}
		definition, err := typeSchema(field.Type)
		if err != nil {
			return nil, fmt.Errorf("setting %s: %w", name, err)
		}
		if field.Name == "FieldsMode" {
			definition["enum"] = []string{"auto", "manual"}
		}
		if field.Name == "Actions" {
			definition["x-unique-shortcuts"] = true
		}
		if field.Name == "Keybindings" {
			actions := make(map[string]any, len(actionkeys.Bindings))
			for _, action := range actionkeys.Bindings {
				if _, exists := actions[action.ID]; exists {
					return nil, fmt.Errorf("duplicate action identifier %q", action.ID)
				}
				actions[action.ID] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
			}
			definition = map[string]any{"type": "object", "properties": actions, "additionalProperties": false,
				"x-keybinding-rules": actionkeys.ValidationRules()}
		}
		if minimum := field.Tag.Get("minimum"); minimum != "" {
			value, err := strconv.Atoi(minimum)
			if err != nil || field.Type.Kind() != reflect.Int {
				return nil, fmt.Errorf("invalid minimum for setting %s", name)
			}
			definition["minimum"] = value
		}
		properties[name] = definition
	}
	return json.MarshalIndent(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "additionalProperties": false,
		"properties": properties,
	}, "", "  ")
}

func typeSchema(t reflect.Type) (map[string]any, error) {
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}, nil
	case reflect.Bool:
		return map[string]any{"type": "boolean"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}, nil
	case reflect.Slice:
		item, err := typeSchema(t.Elem())
		result := map[string]any{"type": "array", "items": item}
		if t == reflect.TypeFor[[]ActionCommand]() {
			result["minItems"] = 1
		}
		return result, err
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("map keys must be strings: %s", t)
		}
		item, err := typeSchema(t.Elem())
		return map[string]any{"type": "object", "additionalProperties": item}, err
	case reflect.Struct:
		properties := make(map[string]any)
		var required []string
		for i := range t.NumField() {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			tag := strings.Split(field.Tag.Get("json"), ",")
			if tag[0] == "-" {
				continue
			}
			if tag[0] == "" {
				return nil, fmt.Errorf("nested field %s needs a JSON tag", field.Name)
			}
			item, err := typeSchema(field.Type)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", field.Name, err)
			}
			if t == reflect.TypeFor[ActionCommand]() && field.Name == "Type" {
				item["enum"] = ActionCommandTypes()
			}
			if t == reflect.TypeFor[ActionConfig]() && field.Name == "Shortcut" {
				item["enum"] = QuickActionShortcutKeys()
			}
			properties[tag[0]] = item
			if !strings.Contains(field.Tag.Get("json"), ",omitempty") {
				required = append(required, tag[0])
			}
		}
		result := map[string]any{"type": "object", "additionalProperties": false, "properties": properties}
		if t == reflect.TypeFor[ActionCommand]() {
			result["x-required-nonempty"] = ActionCommandRequirements()
		}
		if len(required) > 0 {
			result["required"] = required
		}
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported setting type %s", t)
	}
}

// settingsSchemaNode is the subset of JSON Schema emitted by SettingsSchema.
// Both the runtime validator and Nix option generator consume this same data.
type settingsSchemaNode struct {
	Type                 string                        `json:"type"`
	Properties           map[string]settingsSchemaNode `json:"properties"`
	Required             []string                      `json:"required"`
	Items                *settingsSchemaNode           `json:"items"`
	AdditionalProperties json.RawMessage               `json:"additionalProperties"`
	Minimum              *int64                        `json:"minimum"`
	Enum                 []string                      `json:"enum"`
	MinItems             *int                          `json:"minItems"`
	RequiredNonempty     map[string][]string           `json:"x-required-nonempty"`
}

func validateSettingsNode(node settingsSchemaNode, value any, path string) error {
	if value == nil {
		return fmt.Errorf("%s cannot be null", path)
	}
	switch node.Type {
	case "string":
		str, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", path)
		}
		if len(node.Enum) > 0 {
			for _, allowed := range node.Enum {
				if str == allowed {
					return nil
				}
			}
			return fmt.Errorf("%s has unsupported value %q", path, str)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return fmt.Errorf("%s must be an integer", path)
		}
		n, err := number.Int64()
		if err != nil {
			return fmt.Errorf("%s must be an integer: %w", path, err)
		}
		if node.Minimum != nil && n < *node.Minimum {
			return fmt.Errorf("%s must be at least %d", path, *node.Minimum)
		}
	case "array":
		values, ok := value.([]any)
		if !ok || node.Items == nil {
			return fmt.Errorf("%s must be an array", path)
		}
		if node.MinItems != nil && len(values) < *node.MinItems {
			return fmt.Errorf("%s must have at least %d items", path, *node.MinItems)
		}
		for i, item := range values {
			if err := validateSettingsNode(*node.Items, item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case "object":
		values, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", path)
		}
		for _, required := range node.Required {
			if _, exists := values[required]; !exists {
				return fmt.Errorf("%s.%s is required", path, required)
			}
		}
		if len(node.RequiredNonempty) > 0 {
			kind, _ := values["type"].(string)
			for _, required := range node.RequiredNonempty[kind] {
				if str, ok := values[required].(string); !ok || str == "" {
					return fmt.Errorf("%s.%s is required for %s", path, required, kind)
				}
			}
		}
		for name, item := range values {
			definition, known := node.Properties[name]
			if !known {
				if len(node.AdditionalProperties) == 0 || string(node.AdditionalProperties) == "false" {
					return fmt.Errorf("%s.%s is not configurable", path, name)
				}
				if err := json.Unmarshal(node.AdditionalProperties, &definition); err != nil {
					return fmt.Errorf("%s: invalid schema: %w", path, err)
				}
			}
			if err := validateSettingsNode(definition, item, path+"."+name); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported schema type %q at %s", node.Type, path)
	}
	return nil
}
